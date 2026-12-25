package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/mark3labs/mcp-go/mcp"
)

func mustConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load(): %v", err)
	}
	return cfg
}

func TestHandleVerifyPINFailsClosedWithoutDriver(t *testing.T) {
	h := handleVerifyPIN(nil)
	res, err := h(map[string]interface{}{
		"kra_pin": "P051234567X",
	})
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
	res, err := h(map[string]interface{}{
		"kra_pin": "BADPIN",
	})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result for bad PIN")
	}
}

func TestHandleVerifyPINMissingPin(t *testing.T) {
	h := handleVerifyPIN(nil)
	res, err := h(map[string]interface{}{})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result for missing PIN")
	}
}

func TestHandleGenerateInvoiceDryRunNotImplemented(t *testing.T) {
	h := handleGenerateInvoice(nil)
	payload := map[string]any{
		"idempotency_key": "ord-1",
		"payment_type":    "01",
		"items":           []any{},
	}
	raw, _ := json.Marshal(payload)
	res, err := h(map[string]interface{}{
		"payload_json": string(raw),
		"dry_run":      true,
	})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if res.IsError {
		t.Fatalf("expected success preview, got error: %s", res.Content[0].(mcp.TextContent).Text)
	}
	text := res.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, "DRY_RUN_NOT_IMPLEMENTED") {
		t.Errorf("expected DRY_RUN_NOT_IMPLEMENTED, got: %s", text)
	}
}

func TestHandleGenerateInvoiceSubmitFailsClosedWithoutDriver(t *testing.T) {
	h := handleGenerateInvoice(nil)
	payload := map[string]any{
		"idempotency_key": "ord-1",
		"payment_type":    "01",
	}
	raw, _ := json.Marshal(payload)
	res, err := h(map[string]interface{}{
		"payload_json": string(raw),
		"dry_run":      false,
	})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result for submit without driver")
	}
	if !strings.Contains(res.Content[0].(mcp.TextContent).Text, "not implemented") {
		t.Errorf("expected not-implemented message, got: %s", res.Content[0].(mcp.TextContent).Text)
	}
}

func TestServerBuildsWithoutDriver(t *testing.T) {
	s := Server(mustConfig(t), nil)
	if s == nil {
		t.Fatal("expected non-nil server")
	}
}
