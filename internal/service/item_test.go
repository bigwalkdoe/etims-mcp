package service

import (
	"context"
	"testing"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver/simulated"
)

func TestItemPreviewAndSubmit(t *testing.T) {
	cfg := &config.Config{Environment: "sandbox", Driver: "simulated", KRAPIN: "P051234567X", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901"), Simulated: true}
	svc := NewItem(cfg, simulated.New())
	raw := []byte(`{"item_code":"I1","item_name":"Widget","tax_type":"B"}`)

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
	_ = res
}

func TestItemSubmitTamperedTokenFails(t *testing.T) {
	cfg := &config.Config{Environment: "sandbox", Driver: "simulated", KRAPIN: "P051234567X", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901"), Simulated: true}
	svc := NewItem(cfg, simulated.New())
	raw := []byte(`{"item_code":"I1","item_name":"Widget","tax_type":"B"}`)
	prev, _ := svc.Preview(context.Background(), raw)
	_, err := svc.Submit(context.Background(), raw, prev.ConfirmationToken+"X")
	if err == nil {
		t.Fatal("expected tamper error")
	}
}
