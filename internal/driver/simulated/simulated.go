package simulated

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/bigwalkdoe/etims-mcp/internal/driver"
)

// Driver is a simulated KRA eTIMS driver used for local development and tests.
// Every receipt it returns is explicitly labeled simulated and never mimics a
// real KRA signature, CU serial, or verification URL.
type Driver struct{}

// New returns a simulated driver.
func New() *Driver { return &Driver{} }

// VerifyPIN returns a simulated, clearly-labeled taxpayer result.
func (d *Driver) VerifyPIN(ctx context.Context, kraPIN string) (driver.VerifyPINResult, error) {
	return driver.VerifyPINResult{
		Valid:               true,
		KRAPIN:              kraPIN,
		TaxpayerName:        "SIMULATED TAXPAYER",
		TaxObligationStatus: "ACTIVE",
		Source:              "simulated",
	}, nil
}

// SubmitInvoice returns a deterministic, explicitly-simulated receipt.
func (d *Driver) SubmitInvoice(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		IdempotencyKey string `json:"idempotency_key"`
		InvoiceNo      int64  `json:"invoice_no"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.SubmitInvoiceResult{}, fmt.Errorf("simulated driver: decode submission: %w", err)
	}
	sum := sha256.Sum256(payload)
	ref := hex.EncodeToString(sum[:])[:12]
	return driver.SubmitInvoiceResult{
		Simulated:         true,
		Status:            "SIGNED",
		KRAInvoiceNo:      sub.InvoiceNo,
		CUSerialNumber:    "SIM-" + ref,
		ReceiptNumber:     1,
		ReceiptSignature:  "SIM-" + ref,
		InternalData:      "SIMULATED",
		QRVerificationURL: "https://simulated.invalid/etims/" + ref,
	}, nil
}

// FindByIdempotencyKey is not implemented for the simulator; the store owns
// idempotency persistence.
func (d *Driver) FindByIdempotencyKey(ctx context.Context, key string) (driver.SubmitInvoiceResult, bool, error) {
	return driver.SubmitInvoiceResult{}, false, nil
}
