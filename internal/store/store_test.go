package store

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func openTestStore(t *testing.T) *SQLStore {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestReserveDistinctNumbersUnderConcurrency(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	const n = 50

	type result struct {
		no  int64
		id  string
		err error
	}
	results := make(chan result, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			inv, err := s.Reserve(ctx, "00", fmt.Sprintf("ord-%d", i), fmt.Sprintf("hash-%d", i))
			if err != nil {
				results <- result{err: err}
				return
			}
			results <- result{no: inv.InvoiceNo, id: inv.ID}
		}(i)
	}
	wg.Wait()
	close(results)

	seen := map[int64]string{}
	for r := range results {
		if r.err != nil {
			t.Fatalf("Reserve error: %v", r.err)
		}
		if dup, ok := seen[r.no]; ok {
			t.Fatalf("duplicate invoice_no %d for %s and %s", r.no, dup, r.id)
		}
		seen[r.no] = r.id
	}
	if len(seen) != n {
		t.Fatalf("got %d distinct invoices, want %d", len(seen), n)
	}
	// Numbers should form a contiguous 1..n allocation.
	for no := range seen {
		if no < 1 || no > n {
			t.Fatalf("invoice_no %d out of expected range 1..%d", no, n)
		}
	}
}

func TestReserveDuplicateIdempotencyReturnsExisting(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	first, err := s.Reserve(ctx, "00", "ord-1", "hash-A")
	if err != nil {
		t.Fatalf("first Reserve: %v", err)
	}
	second, err := s.Reserve(ctx, "00", "ord-1", "hash-A")
	if err != nil {
		t.Fatalf("duplicate Reserve: %v", err)
	}
	if first.ID != second.ID || first.InvoiceNo != second.InvoiceNo {
		t.Errorf("duplicate returned different invoice: %d/%s vs %d/%s",
			first.InvoiceNo, first.ID, second.InvoiceNo, second.ID)
	}

	// A new key must get the next number without consuming an extra one.
	third, err := s.Reserve(ctx, "00", "ord-2", "hash-B")
	if err != nil {
		t.Fatalf("third Reserve: %v", err)
	}
	if third.InvoiceNo != first.InvoiceNo+1 {
		t.Errorf("new key got invoice_no %d, want %d (no gap from duplicate)", third.InvoiceNo, first.InvoiceNo+1)
	}
}

func TestReserveDuplicateKeyDifferentHash(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if _, err := s.Reserve(ctx, "00", "ord-x", "hash-1"); err != nil {
		t.Fatalf("first Reserve: %v", err)
	}
	if _, err := s.Reserve(ctx, "00", "ord-x", "hash-2"); err != ErrIdempotencyKeyReused {
		t.Errorf("expected ErrIdempotencyKeyReused, got %v", err)
	}
}

func TestPendingNumberNotReused(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	first, err := s.Reserve(ctx, "00", "ord-pend", "hash-p")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := s.MarkPending(ctx, first.ID, "timeout"); err != nil {
		t.Fatalf("MarkPending: %v", err)
	}
	second, err := s.Reserve(ctx, "00", "ord-next", "hash-n")
	if err != nil {
		t.Fatalf("next Reserve: %v", err)
	}
	if second.InvoiceNo == first.InvoiceNo {
		t.Errorf("reused pending invoice_no %d", first.InvoiceNo)
	}

	pending, err := s.ListPending(ctx)
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != first.ID || pending[0].Note != "timeout" {
		t.Errorf("pending list = %+v, want the timed-out invoice", pending)
	}
}

func TestFinalizeAndIdempotentReplay(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	inv, err := s.Reserve(ctx, "00", "ord-signed", "hash-s")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	receipt := `{"simulated":true,"status":"SIGNED"}`
	if err := s.Finalize(ctx, inv.ID, receipt); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	got, err := s.GetByIdempotencyKey(ctx, "ord-signed")
	if err != nil {
		t.Fatalf("GetByIdempotencyKey: %v", err)
	}
	if got.Status != StatusSigned || got.ReceiptJSON != receipt {
		t.Errorf("got status=%s receipt=%s, want signed/%s", got.Status, got.ReceiptJSON, receipt)
	}
	// Re-reserving the same key returns the signed record and allocates no new number.
	again, err := s.Reserve(ctx, "00", "ord-signed", "hash-s")
	if err != nil {
		t.Fatalf("re-Reserve: %v", err)
	}
	if again.ID != inv.ID || again.InvoiceNo != inv.InvoiceNo {
		t.Errorf("replay returned new invoice %d/%s, want %d/%s", again.InvoiceNo, again.ID, inv.InvoiceNo, inv.ID)
	}
}

func TestMarkFailedKeepsNumberConsumed(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	inv, err := s.Reserve(ctx, "00", "ord-fail", "hash-f")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := s.MarkFailed(ctx, inv.ID, "validation"); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	got, err := s.GetByIdempotencyKey(ctx, "ord-fail")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != StatusFailed {
		t.Errorf("status = %s, want failed", got.Status)
	}
	next, err := s.Reserve(ctx, "00", "ord-after", "hash-a")
	if err != nil {
		t.Fatalf("next Reserve: %v", err)
	}
	if next.InvoiceNo == inv.InvoiceNo {
		t.Errorf("reused failed invoice_no %d", inv.InvoiceNo)
	}
}

func TestReserveNewCreatedSemantics(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	inv1, created, err := s.ReserveNew(ctx, "00", "k1", "h1")
	if err != nil || !created {
		t.Fatalf("first ReserveNew created=%v err=%v", created, err)
	}
	inv2, created2, err := s.ReserveNew(ctx, "00", "k1", "h1")
	if err != nil {
		t.Fatalf("second ReserveNew: %v", err)
	}
	if created2 {
		t.Error("second ReserveNew reported created=true, want false")
	}
	if inv1.ID != inv2.ID || inv1.InvoiceNo != inv2.InvoiceNo {
		t.Errorf("duplicate returned different invoice %d/%s vs %d/%s", inv1.InvoiceNo, inv1.ID, inv2.InvoiceNo, inv2.ID)
	}
}

func TestRestartPersistsCounterAndRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()

	s1, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open1: %v", err)
	}
	inv, err := s1.Reserve(ctx, "00", "ord-restart", "hash-r")
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("close1: %v", err)
	}

	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open2: %v", err)
	}
	defer func() { _ = s2.Close() }()

	got, err := s2.GetByIdempotencyKey(ctx, "ord-restart")
	if err != nil {
		t.Fatalf("get after restart: %v", err)
	}
	if got.InvoiceNo != inv.InvoiceNo || got.ID != inv.ID {
		t.Errorf("after restart got %d/%s, want %d/%s", got.InvoiceNo, got.ID, inv.InvoiceNo, inv.ID)
	}
	next, err := s2.Reserve(ctx, "00", "ord-after-restart", "hash-a")
	if err != nil {
		t.Fatalf("reserve after restart: %v", err)
	}
	if next.InvoiceNo != inv.InvoiceNo+1 {
		t.Errorf("next invoice_no = %d, want %d (counter not persisted)", next.InvoiceNo, inv.InvoiceNo+1)
	}
}
