package driver

import (
	"context"
	"errors"
)

// ErrNotImplemented is returned by drivers that have not yet been wired up.
var ErrNotImplemented = errors.New("driver not implemented")

type VerifyPINResult struct {
	Valid                bool   `json:"valid"`
	KRAPIN               string `json:"kra_pin"`
	TaxpayerName         string `json:"taxpayer_name,omitempty"`
	TaxObligationStatus  string `json:"tax_obligation_status,omitempty"`
	Source               string `json:"source"` // "gavaconnect" | "oscu" | "simulated"
}

// SubmitInvoiceResult is the response from submitting a fiscal invoice. A
// Simulated flag must be set true when the receipt was not issued by KRA.
type SubmitInvoiceResult struct {
	Simulated           bool   `json:"simulated"`
	Status              string `json:"status"` // "SIGNED" | "REJECTED" | "PENDING"
	KRAInvoiceNo        int64  `json:"kra_invoice_no,omitempty"`
	CUSerialNumber      string `json:"cu_serial_number,omitempty"`
	ReceiptNumber       int64  `json:"receipt_number,omitempty"`
	ReceiptSignature    string `json:"receipt_signature,omitempty"`
	InternalData        string `json:"internal_data,omitempty"`
	QRVerificationURL   string `json:"qr_verification_url,omitempty"`
	ErrorCode           string `json:"error_code,omitempty"`
	ErrorMessage        string `json:"error_message,omitempty"`
}

// Driver is the abstraction over KRA OSCU, DigiTax, or a test simulator.
type Driver interface {
	VerifyPIN(ctx context.Context, kraPIN string) (VerifyPINResult, error)
	SubmitInvoice(ctx context.Context, payload []byte) (SubmitInvoiceResult, error)
	// FindByIdempotencyKey optionally looks up a previously submitted invoice
	// by client reference. May return ErrNotImplemented.
	FindByIdempotencyKey(ctx context.Context, key string) (SubmitInvoiceResult, bool, error)
}
