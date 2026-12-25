package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver/simulated"
	"github.com/bigwalkdoe/etims-mcp/internal/service"
	"github.com/bigwalkdoe/etims-mcp/internal/store"
	"github.com/mark3labs/mcp-go/mcp"
)

func mustConfigWithSecret(t *testing.T) *config.Config {
	t.Helper()
	setenv(t, "ETIMS_ENV", "sandbox")
	setenv(t, "ETIMS_DRIVER", "simulated")
	setenv(t, "ETIMS_SIMULATED", "1")
	setenv(t, "ETIMS_KRA_PIN", "P051234567X")
	setenv(t, "ETIMS_BRANCH_ID", "00")
	setenv(t, "ETIMS_HMAC_SECRET", "01234567890123456789012345678901")
	setenv(t, "ETIMS_DB_PATH", filepath.Join(t.TempDir(), "test.db"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load(): %v", err)
	}
	return cfg
}

func newTestService(t *testing.T) *service.InvoiceService {
	t.Helper()
	cfg := mustConfigWithSecret(t)
	st, err := store.Open(t.Context(), cfg.DBPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return service.New(cfg, simulated.New(), st)
}

func TestHandleVerifyPINFailsClosedWithoutDriver(t *testing.T) {
	h := handleVerifyPIN(nil)
	res, err := h(map[string]interface{}{"kra_pin": "P051234567X"})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result")
	}
	if !strings.Contains(res.Content[0].(mcp.TextContent).Text, "not implemented") {
		t.Errorf("expected not-implemented message, got: %s", res.Content[0].(mcp.TextContent).Text)
	}
}

func TestHandleVerifyPINRejectsBadPIN(t *testing.T) {
	h := handleVerifyPIN(nil)
	res, err := h(map[string]interface{}{"kra_pin": "BADPIN"})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result for bad PIN")
	}
}

func TestHandleGenerateInvoiceFailsClosedWithoutService(t *testing.T) {
	h := handleGenerateInvoice(nil)
	payload := map[string]any{"idempotency_key": "ord-1", "payment_type": "01", "items": []any{}}
	raw, _ := json.Marshal(payload)
	res, err := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result without service")
	}
}

func TestHandleGenerateInvoiceDryRunPreview(t *testing.T) {
	svc := newTestService(t)
	h := handleGenerateInvoice(svc)
	payload := map[string]any{
		"idempotency_key": "ord-1",
		"payment_type":    "01",
		"items": []map[string]any{
			{"item_code": "I1", "item_name": "Widget", "quantity": 1, "unit_price_inclusive": 11600, "tax_type": "B"},
		},
	}
	raw, _ := json.Marshal(payload)
	res, err := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if res.IsError {
		t.Fatalf("expected preview, got error: %s", res.Content[0].(mcp.TextContent).Text)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, "DRY_RUN_PREVIEW") {
		t.Errorf("expected DRY_RUN_PREVIEW, got: %s", text)
	}
	if !strings.Contains(text, "confirmation_token") {
		t.Errorf("expected confirmation_token, got: %s", text)
	}
}

func TestHandleGenerateInvoiceSubmitSigned(t *testing.T) {
	svc := newTestService(t)
	h := handleGenerateInvoice(svc)
	payload := map[string]any{
		"idempotency_key": "ord-submit",
		"payment_type":    "01",
		"items": []map[string]any{
			{"item_code": "I1", "item_name": "Widget", "quantity": 1, "unit_price_inclusive": 11600, "tax_type": "B"},
		},
	}
	raw, _ := json.Marshal(payload)
	// dry run
	res, err := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	var preview map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &preview); err != nil {
		t.Fatalf("parse preview: %v", err)
	}
	token := preview["confirmation_token"].(string)

	// submit
	res, err = h(map[string]interface{}{"payload_json": string(raw), "dry_run": false, "confirmation_token": token})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if res.IsError {
		t.Fatalf("expected signed, got error: %s", res.Content[0].(mcp.TextContent).Text)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, "\"status\": \"SIGNED\"") && !strings.Contains(text, "\"status\":\"SIGNED\"") {
		t.Errorf("expected SIGNED status, got: %s", text)
	}
	if !strings.Contains(text, "\"simulated\": true") && !strings.Contains(text, "\"simulated\":true") {
		t.Errorf("expected simulated true, got: %s", text)
	}
}

func TestHandleGenerateInvoiceSubmitTamperedTokenFails(t *testing.T) {
	svc := newTestService(t)
	h := handleGenerateInvoice(svc)
	payload := map[string]any{
		"idempotency_key": "ord-tamper",
		"payment_type":    "01",
		"items": []map[string]any{
			{"item_code": "I1", "item_name": "Widget", "quantity": 1, "unit_price_inclusive": 11600, "tax_type": "B"},
		},
	}
	raw, _ := json.Marshal(payload)
	res, err := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	var preview map[string]any
	_ = json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &preview)
	token := preview["confirmation_token"].(string)
	// tamper
	token = token + "A"

	res, err = h(map[string]interface{}{"payload_json": string(raw), "dry_run": false, "confirmation_token": token})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected error for tampered token")
	}
}

func TestHandleGenerateInvoiceIdempotentReplay(t *testing.T) {
	svc := newTestService(t)
	h := handleGenerateInvoice(svc)
	payload := map[string]any{
		"idempotency_key": "ord-replay",
		"payment_type":    "01",
		"items": []map[string]any{
			{"item_code": "I1", "item_name": "Widget", "quantity": 1, "unit_price_inclusive": 11600, "tax_type": "B"},
		},
	}
	raw, _ := json.Marshal(payload)
	res, _ := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	var preview map[string]any
	_ = json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &preview)
	token := preview["confirmation_token"].(string)
	res, _ = h(map[string]interface{}{"payload_json": string(raw), "dry_run": false, "confirmation_token": token})
	if res.IsError {
		t.Fatalf("first submit: %s", res.Content[0].(mcp.TextContent).Text)
	}
	// second submit with a fresh token for the same payload should replay the stored receipt
	res2, _ := h(map[string]interface{}{"payload_json": string(raw), "dry_run": true})
	var preview2 map[string]any
	_ = json.Unmarshal([]byte(res2.Content[0].(mcp.TextContent).Text), &preview2)
	token2 := preview2["confirmation_token"].(string)
	res2, err := h(map[string]interface{}{"payload_json": string(raw), "dry_run": false, "confirmation_token": token2})
	if err != nil {
		t.Fatalf("replay submit: %v", err)
	}
	if res2.IsError {
		t.Fatalf("replay expected success, got error: %s", res2.Content[0].(mcp.TextContent).Text)
	}
	text := res2.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, "\"replayed\": true") && !strings.Contains(text, "\"replayed\":true") {
		t.Errorf("expected replayed true, got: %s", text)
	}
}

func TestServerBuildsWithoutDriver(t *testing.T) {
	cfg := mustConfigWithSecret(t)
	s := Server(cfg, nil, nil, nil, nil)
	if s == nil {
		t.Fatal("expected non-nil server")
	}
}

func setenv(t *testing.T, k, v string) {
	t.Helper()
	os.Setenv(k, v)
	t.Cleanup(func() { os.Unsetenv(k) })
}
