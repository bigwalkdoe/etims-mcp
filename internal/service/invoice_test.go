package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver/simulated"
	"github.com/bigwalkdoe/etims-mcp/internal/store"
)

func newSvc(t *testing.T) *InvoiceService {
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
	return New(cfg, simulated.New(), st)
}

func TestInvoicePreviewAndSubmit(t *testing.T) {
	svc := newSvc(t)
	raw := []byte(`{"idempotency_key":"ord-1","payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`)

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
	if res.InvoiceNo == 0 {
		t.Error("expected invoice_no")
	}

	// idempotent replay
	prev2, _ := svc.Preview(context.Background(), raw)
	res2, err := svc.Submit(context.Background(), raw, prev2.ConfirmationToken)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !res2.Replayed {
		t.Error("expected replayed")
	}
	if res2.InvoiceNo != res.InvoiceNo {
		t.Errorf("invoice_no mismatch: %d vs %d", res2.InvoiceNo, res.InvoiceNo)
	}
}

func TestInvoiceTamperedToken(t *testing.T) {
	svc := newSvc(t)
	raw := []byte(`{"idempotency_key":"ord-2","payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`)
	prev, _ := svc.Preview(context.Background(), raw)
	_, err := svc.Submit(context.Background(), raw, prev.ConfirmationToken+"X")
	if err == nil {
		t.Fatal("expected error for tampered token")
	}
}

func TestInvoicePayloadMismatch(t *testing.T) {
	svc := newSvc(t)
	raw := []byte(`{"idempotency_key":"ord-3","payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`)
	prev, _ := svc.Preview(context.Background(), raw)
	// different payload (quantity changed) with same token
	raw2 := []byte(`{"idempotency_key":"ord-3","payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":2,"unit_price_inclusive":11600,"tax_type":"B"}]}`)
	_, err := svc.Submit(context.Background(), raw2, prev.ConfirmationToken)
	if err == nil {
		t.Fatal("expected error for payload mismatch")
	}
}

func TestInvoiceNoServiceGuard(t *testing.T) {
	// ensure Preview fails closed without guard
	cfg := &config.Config{Environment: "sandbox", Driver: "simulated", BranchID: "00", DBPath: filepath.Join(t.TempDir(), "x.db")}
	st, _ := store.Open(context.Background(), cfg.DBPath)
	defer st.Close()
	svc := New(cfg, simulated.New(), st)
	raw := []byte(`{"idempotency_key":"k","payment_type":"01","items":[{"item_code":"I","item_name":"W","quantity":1,"unit_price_inclusive":100,"tax_type":"B"}]}`)
	_, err := svc.Preview(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error without HMAC secret")
	}
}
