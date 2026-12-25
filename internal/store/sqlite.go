package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// Status values for an invoice record.
const (
	StatusReserved = "reserved"
	StatusSigned   = "signed"
	StatusPending  = "pending"
	StatusFailed   = "failed"
)

// ErrIdempotencyKeyReused is returned when an idempotency key is reused with a
// different payload hash.
var ErrIdempotencyKeyReused = errors.New("idempotency key reused with a different payload")

// Invoice is a persisted invoice attempt. InvoiceNo is the per-branch invcNo
// allocated before submission and is never reused while the row exists.
type Invoice struct {
	ID             string
	BranchID       string
	IdempotencyKey string
	PayloadHash    string
	InvoiceNo      int64
	Status         string
	ReceiptJSON    string
	Note           string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Store is the persistence contract used by the invoice service.
type Store interface {
	Reserve(ctx context.Context, branchID, idempotencyKey, payloadHash string) (*Invoice, error)
	ReserveNew(ctx context.Context, branchID, idempotencyKey, payloadHash string) (*Invoice, bool, error)
	GetByIdempotencyKey(ctx context.Context, key string) (*Invoice, error)
	Finalize(ctx context.Context, id, receiptJSON string) error
	MarkPending(ctx context.Context, id, reason string) error
	MarkFailed(ctx context.Context, id, reason string) error
	ListPending(ctx context.Context) ([]Invoice, error)
	Close() error
}

type SQLStore struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path, applies WAL and busy
// timeout pragmas, and ensures the schema exists.
func Open(ctx context.Context, path string) (*SQLStore, error) {
	dsn := fmt.Sprintf("file:%s?cache=shared&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite serializes writers; a single connection keeps allocation atomic
	// and avoids busy-handshake flakiness under parallel Reserve calls.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &SQLStore{db: db}, nil
}

func (s *SQLStore) Close() error { return s.db.Close() }

// Reserve atomically checks the idempotency key and, if new, allocates the next
// per-branch invoice number and inserts a reserved invoice in one transaction.
// If the key exists, the existing invoice is returned (and an error if the
// payload hash differs).
// Reserve returns the invoice for the idempotency key, allocating a new one if
// needed. It does not distinguish new from existing; use ReserveNew when the
// caller must know whether it is the leader for this key.
func (s *SQLStore) Reserve(ctx context.Context, branchID, idempotencyKey, payloadHash string) (*Invoice, error) {
	inv, _, err := s.reserve(ctx, branchID, idempotencyKey, payloadHash)
	return inv, err
}

// ReserveNew atomically reserves an invoice for the idempotency key. The bool
// is true only when this call created the reservation; when false, the returned
// invoice is the existing one and must not be resubmitted.
func (s *SQLStore) ReserveNew(ctx context.Context, branchID, idempotencyKey, payloadHash string) (*Invoice, bool, error) {
	return s.reserve(ctx, branchID, idempotencyKey, payloadHash)
}

func (s *SQLStore) reserve(ctx context.Context, branchID, idempotencyKey, payloadHash string) (*Invoice, bool, error) {
	now := time.Now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin reserve: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO counter(branch_id, last_invoice_no) VALUES(?, 0) ON CONFLICT(branch_id) DO NOTHING`,
		branchID); err != nil {
		return nil, false, fmt.Errorf("init counter: %w", err)
	}

	existing, err := scanInvoiceQuery(tx.QueryRowContext(ctx,
		`SELECT id, branch_id, idempotency_key, payload_hash, invoice_no, status, COALESCE(receipt_json,''), COALESCE(note,''), created_at, updated_at
		 FROM invoices WHERE idempotency_key = ?`, idempotencyKey))
	if err == nil {
		if existing.PayloadHash != payloadHash {
			return nil, false, ErrIdempotencyKeyReused
		}
		if err := tx.Commit(); err != nil {
			return nil, false, fmt.Errorf("commit existing: %w", err)
		}
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("lookup invoice: %w", err)
	}

	var lastNo int64
	if err := tx.QueryRowContext(ctx, `SELECT last_invoice_no FROM counter WHERE branch_id = ?`, branchID).Scan(&lastNo); err != nil {
		return nil, false, fmt.Errorf("read counter: %w", err)
	}
	newNo := lastNo + 1
	if _, err := tx.ExecContext(ctx, `UPDATE counter SET last_invoice_no = ? WHERE branch_id = ?`, newNo, branchID); err != nil {
		return nil, false, fmt.Errorf("allocate invoice no: %w", err)
	}

	inv := &Invoice{
		ID:             uuid.NewString(),
		BranchID:       branchID,
		IdempotencyKey: idempotencyKey,
		PayloadHash:    payloadHash,
		InvoiceNo:      newNo,
		Status:         StatusReserved,
		CreatedAt:      time.Unix(now, 0),
		UpdatedAt:      time.Unix(now, 0),
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO invoices(id, branch_id, idempotency_key, payload_hash, invoice_no, status, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, 'reserved', ?, ?)`,
		inv.ID, inv.BranchID, inv.IdempotencyKey, inv.PayloadHash, inv.InvoiceNo, inv.CreatedAt.Unix(), inv.UpdatedAt.Unix()); err != nil {
		return nil, false, fmt.Errorf("insert invoice: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit reserve: %w", err)
	}
	return inv, true, nil
}

func (s *SQLStore) GetByIdempotencyKey(ctx context.Context, key string) (*Invoice, error) {
	inv, err := scanInvoiceQuery(s.db.QueryRowContext(ctx,
		`SELECT id, branch_id, idempotency_key, payload_hash, invoice_no, status, COALESCE(receipt_json,''), COALESCE(note,''), created_at, updated_at
		 FROM invoices WHERE idempotency_key = ?`, key))
	if err != nil {
		return nil, err
	}
	return inv, nil
}

// Finalize records the driver receipt and marks the invoice signed.
func (s *SQLStore) Finalize(ctx context.Context, id, receiptJSON string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`UPDATE invoices SET status = 'signed', receipt_json = ?, note = '', updated_at = ?
		 WHERE id = ? AND status IN ('reserved','pending')`,
		receiptJSON, now, id)
	if err != nil {
		return fmt.Errorf("finalize invoice: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("invoice %s is not in a finalizable state", id)
	}
	return nil
}

// MarkPending records an unknown/timeout outcome. The reserved invoice number
// is kept and must never be reused until reconciliation resolves the row.
func (s *SQLStore) MarkPending(ctx context.Context, id, reason string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`UPDATE invoices SET status = 'pending', note = ?, updated_at = ? WHERE id = ? AND status = 'reserved'`,
		reason, now, id)
	if err != nil {
		return fmt.Errorf("mark pending: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("invoice %s is not reserved", id)
	}
	return nil
}

// MarkFailed records a definitive rejection. The invoice number remains
// consumed (not returned to the counter) because reuse is only safe once KRA
// confirms no filing was created; that policy is handled at reconciliation.
func (s *SQLStore) MarkFailed(ctx context.Context, id, reason string) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx,
		`UPDATE invoices SET status = 'failed', note = ?, updated_at = ? WHERE id = ? AND status IN ('reserved','pending')`,
		reason, now, id)
	if err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("invoice %s is not in a failed-able state", id)
	}
	return nil
}

// ListPending returns all invoices awaiting reconciliation.
func (s *SQLStore) ListPending(ctx context.Context) ([]Invoice, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, branch_id, idempotency_key, payload_hash, invoice_no, status, COALESCE(receipt_json,''), COALESCE(note,''), created_at, updated_at
		 FROM invoices WHERE status = 'pending' ORDER BY invoice_no`)
	if err != nil {
		return nil, fmt.Errorf("list pending: %w", err)
	}
	defer rows.Close()
	out := make([]Invoice, 0, 8)
	for rows.Next() {
		inv, err := scanInvoiceRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanInvoiceQuery(r rowScanner) (*Invoice, error) {
	inv, err := scanInvoiceRows(r)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func scanInvoiceRows(sc rowScanner) (*Invoice, error) {
	var inv Invoice
	var createdAt, updatedAt int64
	if err := sc.Scan(&inv.ID, &inv.BranchID, &inv.IdempotencyKey, &inv.PayloadHash, &inv.InvoiceNo,
		&inv.Status, &inv.ReceiptJSON, &inv.Note, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	inv.CreatedAt = time.Unix(createdAt, 0)
	inv.UpdatedAt = time.Unix(updatedAt, 0)
	return &inv, nil
}
