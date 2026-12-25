package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver/simulated"
	"github.com/bigwalkdoe/etims-mcp/internal/store"
)

func newCreditSvc(t *testing.T) *CreditNoteService {
	t.Helper()
	cfg := &config.Config{
		Environment: "sandbox",
		Driver:      "simulated",
		KRAPIN:      "P051234567X",
		BranchID:    "00",
		HMACSecret:  []byte("01234567890123456789012345678901"),
		Simulated:   true,
		DBPath:      filepath.Join(t.TempDir(), "t.db"),
	}
	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return NewCreditNote(cfg, simulated.New(), st)
}

func TestCreditNotePreviewAndSubmit(t *testing.T) {
	svc := newCreditSvc(t)
	raw := []byte(`{"idempotency_key":"cn-1","original_kra_invoice_no":123,"refund_reason_code":"06","items":[{"item_code":"I1","item_name":"W","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`)

	prev, err := svc.Preview(context.Background(), raw)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if prev.Status != "DRY_RUN_PREVIEW" || prev.ConfirmationToken == "" {
		t.Fatalf("bad preview: %+v", prev)
	}

	res, err := svc.Submit(context.Background(), raw, prev.ConfirmationToken)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if res.Status != "SIGNED" || !res.Simulated {
		t.Fatalf("bad submit: %+v", res)
	}
}

func TestCreditNoteBadReason(t *testing.T) {
	svc := newCreditSvc(t)
	raw := []byte(`{"idempotency_key":"cn-2","original_kra_invoice_no":123,"refund_reason_code":"99","items":[{"item_code":"I1","item_name":"W","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`)
	_, err := svc.Preview(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for bad refund reason")
	}
}

func TestCreditNoteNoGuard(t *testing.T) {
	cfg := &config.Config{Environment: "sandbox", Driver: "simulated", BranchID: "00", DBPath: filepath.Join(t.TempDir(), "x.db")}
	st, _ := store.Open(context.Background(), cfg.DBPath)
	defer st.Close()
	svc := NewCreditNote(cfg, simulated.New(), st)
	raw := []byte(`{"idempotency_key":"cn-3","original_kra_invoice_no":1,"refund_reason_code":"06","items":[{"item_code":"I","item_name":"W","quantity":1,"unit_price_inclusive":100,"tax_type":"B"}]}`)
	_, err := svc.Preview(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error without HMAC secret")
	}
}
