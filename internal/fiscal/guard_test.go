package fiscal

import (
	"strings"
	"testing"
	"time"
)

const (
	toolName    = "generate_etims_invoice"
	driverName  = "simulated"
	envName     = "sandbox"
	hmacSecret  = "01234567890123456789012345678901"
)

const basePayloadJSON = `{
	"idempotency_key": "ord-1",
	"customer_pin": "P051234567X",
	"customer_name": "ACME",
	"payment_type": "01",
	"items": [
		{"item_code": "I1", "item_name": "Widget", "quantity": 1, "unit_price_inclusive": 11600, "discount_rate": 0, "tax_type": "B"}
	]
}`

func mustCanonical(t *testing.T, raw string) []byte {
	t.Helper()
	p, err := ParseInvoicePayload([]byte(raw))
	if err != nil {
		t.Fatalf("ParseInvoicePayload: %v", err)
	}
	b, err := CanonicalJSON(p)
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	return b
}

func newTestGuard() *Guard {
	return NewGuard(hmacSecret)
}

func TestGuardIssueAndVerify(t *testing.T) {
	g := newTestGuard()
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if err := g.VerifyToken(token, toolName, driverName, envName, canon); err != nil {
		t.Fatalf("VerifyToken should pass: %v", err)
	}
}

func TestGuardTamperedPayload(t *testing.T) {
	g := newTestGuard()
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	altered := mustCanonical(t, `{
		"idempotency_key": "ord-1",
		"customer_pin": "P051234567X",
		"customer_name": "ACME",
		"payment_type": "01",
		"items": [
			{"item_code": "I1", "item_name": "Widget", "quantity": 2, "unit_price_inclusive": 11600, "discount_rate": 0, "tax_type": "B"}
		]
	}`)
	if err := g.VerifyToken(token, toolName, driverName, envName, altered); err == nil {
		t.Fatal("expected error for altered payload")
	}
}

func TestGuardWrongContext(t *testing.T) {
	g := newTestGuard()
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	contexts := []struct{ tool, driver, env string }{
		{"submit_credit_note", driverName, envName},
		{toolName, "kra_oscu", envName},
		{toolName, driverName, "production"},
	}
	for _, c := range contexts {
		if err := g.VerifyToken(token, c.tool, c.driver, c.env, canon); err == nil {
			t.Errorf("expected error for context %+v", c)
		}
	}
}

func TestGuardExpired(t *testing.T) {
	g := NewGuardWithTTL(hmacSecret, -time.Second)
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	err = g.VerifyToken(token, toolName, driverName, envName, canon)
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Errorf("expected expired error, got %v", err)
	}
}

func TestGuardMalformed(t *testing.T) {
	g := newTestGuard()
	for _, tok := range []string{"", "not-a-token", "v1.onlyone", "v1.a.b.c"} {
		if err := g.VerifyToken(tok, toolName, driverName, envName, nil); err == nil {
			t.Errorf("expected error for malformed token %q", tok)
		}
	}
}

func TestGuardTamperedSignature(t *testing.T) {
	g := newTestGuard()
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	parts := strings.Split(token, ".")
	parts[2] = parts[2] + "A" // alter signature
	if err := g.VerifyToken(strings.Join(parts, "."), toolName, driverName, envName, canon); err == nil {
		t.Fatal("expected error for tampered signature")
	}
}

func TestGuardRequiresSecret(t *testing.T) {
	g := NewGuard("")
	canon := mustCanonical(t, basePayloadJSON)
	if _, err := g.IssueToken(toolName, driverName, envName, canon); err == nil {
		t.Fatal("expected IssueToken to error without secret")
	}
	if err := g.VerifyToken("v1.x.y", toolName, driverName, envName, canon); err == nil {
		t.Fatal("expected VerifyToken to error without secret")
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	raw := `{"idempotency_key":"ord-1","payment_type":"01","bogus":true,"items":[{"item_code":"I1","item_name":"x","quantity":1,"unit_price_inclusive":10,"tax_type":"B"}]}`
	if _, err := ParseInvoicePayload([]byte(raw)); err == nil {
		t.Fatal("expected error for unknown top-level field")
	}
	rawItem := `{"idempotency_key":"ord-1","payment_type":"01","items":[{"item_code":"I1","item_name":"x","quantity":1,"unit_price_inclusive":10,"tax_type":"B","bogus":1}]}`
	if _, err := ParseInvoicePayload([]byte(rawItem)); err == nil {
		t.Fatal("expected error for unknown item field")
	}
}

func TestParseRejectsTrailingData(t *testing.T) {
	raw := basePayloadJSON + ` {}`
	if _, err := ParseInvoicePayload([]byte(raw)); err == nil {
		t.Fatal("expected error for trailing data")
	}
}

func TestParseNormalizesDefaultsAndCanonicalIsStable(t *testing.T) {
	omitted := `{"idempotency_key":"ord-1","payment_type":"01","items":[{"item_code":"I1","item_name":"x","quantity":1,"unit_price_inclusive":11600,"tax_type":"B"}]}`
	explicit := `{"idempotency_key":"ord-1","payment_type":"01","currency":"KES","exchange_rate":1,"items":[{"item_code":"I1","item_name":"x","quantity":1,"unit_price_inclusive":11600,"discount_rate":0,"tax_type":"B"}]}`
	a := mustCanonical(t, omitted)
	b := mustCanonical(t, explicit)
	if string(a) != string(b) {
		t.Errorf("canonical differs after normalization:\n%s\n%s", a, b)
	}
	g := newTestGuard()
	token, err := g.IssueToken(toolName, driverName, envName, a)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if err := g.VerifyToken(token, toolName, driverName, envName, b); err != nil {
		t.Errorf("token should verify against equivalent explicit payload: %v", err)
	}
}

func TestGuardBindsIdempotencyKey(t *testing.T) {
	g := newTestGuard()
	canon := mustCanonical(t, basePayloadJSON)
	token, err := g.IssueToken(toolName, driverName, envName, canon)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	otherKey := strings.Replace(basePayloadJSON, "ord-1", "ord-2", 1)
	altered := mustCanonical(t, otherKey)
	if err := g.VerifyToken(token, toolName, driverName, envName, altered); err == nil {
		t.Fatal("expected error when idempotency key differs")
	}
}
