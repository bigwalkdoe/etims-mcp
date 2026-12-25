package oscu

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/driver"
)

func TestVerifyPIN(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/selectCustomer" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"resultCd":  "000",
			"resultMsg": "OK",
			"data": map[string]any{
				"customer": map[string]any{"custNm": "ACME LTD"},
			},
		})
	}))
	defer srv.Close()

	d := NewWithBaseURL(Config{TIN: "P051234567X", BranchID: "00", Environment: "sandbox"}, srv.URL)
	// preset cmcKey so ensureCMCKey isn't triggered
	d.cmcKey = "test-cmc"
	res, err := d.VerifyPIN(t.Context(), "P051234567X")
	if err != nil {
		t.Fatalf("VerifyPIN: %v", err)
	}
	if !res.Valid || res.TaxpayerName != "ACME LTD" || res.Source != "oscu" {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestVerifyPINNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"resultCd":  "001",
			"resultMsg": "not found",
		})
	}))
	defer srv.Close()

	d := NewWithBaseURL(Config{TIN: "P051234567X", BranchID: "00", Environment: "sandbox"}, srv.URL)
	d.cmcKey = "test-cmc"
	res, err := d.VerifyPIN(t.Context(), "P999999999Z")
	if err != nil {
		t.Fatalf("VerifyPIN: %v", err)
	}
	if res.Valid {
		t.Error("expected invalid")
	}
}

func TestSubmitInvoiceSigned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/selectInitOsdcInfo" {
			json.NewEncoder(w).Encode(map[string]any{
				"resultCd": "000",
				"data":     map[string]any{"info": map[string]any{"cmcKey": "cmc-1"}},
			})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"resultCd":  "000",
			"resultMsg": "OK",
			"data": map[string]any{
				"curRcptNo": 1,
				"totRcptNo": 100,
				"intrlData": "INT",
				"rcptSign":  "SIG",
			},
		})
	}))
	defer srv.Close()

	d := NewWithBaseURL(Config{TIN: "P051234567X", BranchID: "00", Environment: "sandbox", DeviceSerial: "S1"}, srv.URL)
	payload := []byte(`{"idempotency_key":"ord-1","invoice_no":1,"payment_type":"01","items":[{"item_code":"I1","item_name":"W","quantity":"1","unit_price_inclusive":"11600","discount_rate":"0","tax_type":"B"}],"totals":{"total_taxable_base":"10000","total_vat":"1600","total_payable":"11600","taxable_by_type":{"B":"10000"},"vat_by_type":{"B":"1600"}}}`)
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
	_ = driver.ErrNotImplemented
}
