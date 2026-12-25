package store

// schema creates the counter and invoices tables. Invoice numbers are per
// branch and strictly increasing; the counter is advanced in the same short
// write transaction that inserts the invoice, so allocation is atomic.
const schema = `
CREATE TABLE IF NOT EXISTS counter (
    branch_id        TEXT PRIMARY KEY,
    last_invoice_no  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS invoices (
    id               TEXT PRIMARY KEY,
    branch_id        TEXT NOT NULL,
    idempotency_key  TEXT NOT NULL,
    payload_hash     TEXT NOT NULL,
    invoice_no       INTEGER NOT NULL,
    status           TEXT NOT NULL CHECK (status IN ('reserved','signed','pending','failed')),
    receipt_json     TEXT,
    note             TEXT,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    UNIQUE(idempotency_key),
    UNIQUE(branch_id, invoice_no)
);

CREATE INDEX IF NOT EXISTS idx_invoices_status ON invoices(status);
`
