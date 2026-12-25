package fiscal

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// CreditNotePayload is a credit note (rcptTyCd "R") referencing a previously
// signed invoice. It is the canonical object bound by the confirmation guard.
type CreditNotePayload struct {
	IdempotencyKey       string      `json:"idempotency_key"`
	OriginalKRAInvoiceNo int64       `json:"original_kra_invoice_no"`
	RefundReasonCode     string      `json:"refund_reason_code"`
	PaymentType          string      `json:"payment_type,omitempty"`
	Currency             string      `json:"currency,omitempty"`
	ExchangeRate         json.Number `json:"exchange_rate,omitempty"`
	Items                []LineInput `json:"items"`
}

var refundReasonCodes = map[string]struct{}{
	"01": {}, "02": {}, "03": {}, "04": {}, "05": {}, "06": {},
}

// ParseCreditNotePayload strictly decodes and validates a credit note payload.
func ParseCreditNotePayload(raw []byte) (*CreditNotePayload, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p CreditNotePayload
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("invalid payload_json: %w", err)
	}
	if err := ensureEOF(dec); err != nil {
		return nil, err
	}
	if err := NormalizeCreditNotePayload(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

// NormalizeCreditNotePayload applies defaults and validates required fields.
func NormalizeCreditNotePayload(p *CreditNotePayload) error {
	if p.IdempotencyKey == "" {
		return fmt.Errorf("idempotency_key is required")
	}
	if p.OriginalKRAInvoiceNo <= 0 {
		return fmt.Errorf("original_kra_invoice_no must be >= 1")
	}
	if _, ok := refundReasonCodes[p.RefundReasonCode]; !ok {
		return fmt.Errorf("refund_reason_code must be one of 01..06")
	}
	if p.PaymentType == "" {
		p.PaymentType = "01"
	}
	if p.Currency == "" {
		p.Currency = "KES"
	}
	if p.ExchangeRate == "" {
		p.ExchangeRate = json.Number("1")
	}
	if len(p.Items) == 0 {
		return fmt.Errorf("items must contain at least one line")
	}
	for i := range p.Items {
		if p.Items[i].DiscountRate == "" {
			p.Items[i].DiscountRate = json.Number("0")
		}
	}
	return nil
}

// CanonicalJSON returns deterministic JSON for a normalized credit note payload.
func CreditNoteCanonicalJSON(p *CreditNotePayload) ([]byte, error) {
	if p == nil {
		return nil, fmt.Errorf("nil payload")
	}
	return json.Marshal(p)
}
