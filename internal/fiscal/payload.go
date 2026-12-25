package fiscal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"github.com/shopspring/decimal"
)

// InvoicePayload is the full billable invoice request. It is the canonical
// object bound by the confirmation guard, so every field that affects the
// issued receipt must live here.
type InvoicePayload struct {
	IdempotencyKey string          `json:"idempotency_key"`
	CustomerPIN    string          `json:"customer_pin,omitempty"`
	CustomerName   string          `json:"customer_name,omitempty"`
	PaymentType    string          `json:"payment_type"`
	Currency       string          `json:"currency,omitempty"`
	ExchangeRate   json.Number     `json:"exchange_rate,omitempty"`
	Items          []LineInput     `json:"items"`
}

var kraPinPattern = regexp.MustCompile(`^[AP][0-9]{9}[A-Z]$`)

// ParseInvoicePayload strictly decodes raw JSON into InvoicePayload. It rejects
// unknown fields and trailing data, applies documented defaults, and validates
// top-level required fields. Per-line math validation is performed by Calculate.
func ParseInvoicePayload(raw []byte) (*InvoicePayload, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p InvoicePayload
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("invalid payload_json: %w", err)
	}
	if err := ensureEOF(dec); err != nil {
		return nil, err
	}
	if err := NormalizeInvoicePayload(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func ensureEOF(dec *json.Decoder) error {
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("invalid payload_json: trailing data after JSON object")
	}
	return nil
}

// NormalizeInvoicePayload applies documented defaults and checks top-level
// required fields. It is idempotent, so omitted and explicit defaults produce
// identical canonical JSON.
func NormalizeInvoicePayload(p *InvoicePayload) error {
	if p.IdempotencyKey == "" {
		return fmt.Errorf("idempotency_key is required")
	}
	if p.PaymentType == "" {
		return fmt.Errorf("payment_type is required")
	}
	if p.Currency == "" {
		p.Currency = "KES"
	}
	if p.ExchangeRate == "" {
		p.ExchangeRate = json.Number("1")
	}
	if p.CustomerPIN != "" && !kraPinPattern.MatchString(p.CustomerPIN) {
		return fmt.Errorf("invalid customer_pin format: expected ^[AP][0-9]{9}[A-Z]$")
	}
	if p.Items == nil || len(p.Items) == 0 {
		return fmt.Errorf("items must contain at least one line")
	}
	for i := range p.Items {
		if p.Items[i].DiscountRate == "" {
			p.Items[i].DiscountRate = json.Number("0")
		}
	}
	if err := validateExchangeRate(p.ExchangeRate); err != nil {
		return fmt.Errorf("exchange_rate: %w", err)
	}
	return nil
}

func validateExchangeRate(n json.Number) error {
	if n == "" {
		return nil
	}
	d, err := decimal.NewFromString(n.String())
	if err != nil {
		return fmt.Errorf("invalid number %q", n.String())
	}
	if d.IsZero() || d.IsNegative() {
		return fmt.Errorf("must be > 0")
	}
	return nil
}

// CanonicalJSON returns deterministic JSON for a normalized InvoicePayload.
// Struct field order is fixed by the type, and defaults are already applied,
// so re-serializing semantically identical payloads yields identical bytes.
func CanonicalJSON(p *InvoicePayload) ([]byte, error) {
	if p == nil {
		return nil, fmt.Errorf("nil payload")
	}
	return json.Marshal(p)
}
