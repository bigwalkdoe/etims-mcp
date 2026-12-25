package digitax

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmitInvoiceSigned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sales" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"serial_number":     "SN1",
			"receipt_number":    5,
			"invoice_number":    9,
			"receipt_signature": "SIG",
			"internal_data":     "INT",
			"etims_url":         "https://etims.kra.go.ke/r/1",
			"status":            "COMPLETED",
		})
	}))
	defer srv.Close()

	d := New(Config{APIKey: "key", Environment: "sandbox"})
	// override base URL
	d.baseURLOverride = srv.URL
	payload := []byte(`{"idempotency_key":"ord-1","payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":"1","unit_price_inclusive":"11600","discount_rate":"0","tax_type":"B"}],"totals":{"total_payable":"11600"}}`)
	res, err := d.SubmitInvoice(t.Context(), payload)
	if err != nil {
		t.Fatalf("SubmitInvoice: %v", err)
	}
	if res.Status != "SIGNED" || res.Simulated {
		t.Errorf("unexpected: %+v", res)
	}
	if res.ReceiptSignature != "SIG" {
		t.Errorf("missing signature")
	}
}

func TestSubmitInvoicePending(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"status": "PENDING"})
	}))
	defer srv.Close()
	d := New(Config{APIKey: "key", Environment: "sandbox"})
	d.baseURLOverride = srv.URL
	payload := []byte(`{"idempotency_key":"ord-2","payment_type":"01","items":[],"totals":{"total_payable":"0"}}`)
	res, err := d.SubmitInvoice(t.Context(), payload)
	if err != nil {
		t.Fatalf("SubmitInvoice: %v", err)
	}
	if res.Status != "PENDING" {
		t.Errorf("expected PENDING, got %s", res.Status)
	}
}

func TestSubmitInvoiceFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"status": "FAILED"})
	}))
	defer srv.Close()
	d := New(Config{APIKey: "key", Environment: "sandbox"})
	d.baseURLOverride = srv.URL
	payload := []byte(`{"idempotency_key":"ord-3","payment_type":"01","items":[],"totals":{"total_payable":"0"}}`)
	res, err := d.SubmitInvoice(t.Context(), payload)
	if err != nil {
		t.Fatalf("SubmitInvoice: %v", err)
	}
	if res.Status != "REJECTED" {
		t.Errorf("expected REJECTED, got %s", res.Status)
	}
}
