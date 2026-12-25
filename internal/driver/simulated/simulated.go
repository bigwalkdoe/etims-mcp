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

// SubmitCreditNote returns a simulated credit note receipt.
func (d *Driver) SubmitCreditNote(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		IdempotencyKey       string `json:"idempotency_key"`
		OriginalKRAInvoiceNo int64  `json:"original_kra_invoice_no"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.SubmitInvoiceResult{}, fmt.Errorf("simulated driver: decode credit note: %w", err)
	}
	sum := sha256.Sum256(payload)
	ref := hex.EncodeToString(sum[:])[:12]
	return driver.SubmitInvoiceResult{
		Simulated:         true,
		Status:            "SIGNED",
		KRAInvoiceNo:      sub.OriginalKRAInvoiceNo,
		CUSerialNumber:    "SIM-CN-" + ref,
		ReceiptNumber:     1,
		ReceiptSignature:  "SIM-CN-" + ref,
		InternalData:      "SIMULATED",
		QRVerificationURL: "https://simulated.invalid/etims/" + ref,
	}, nil
}

// RegisterItem returns a simulated registration result.
func (d *Driver) RegisterItem(ctx context.Context, payload []byte) (driver.RegisterItemResult, error) {
	var sub struct {
		ItemCode string `json:"item_code"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.RegisterItemResult{}, fmt.Errorf("simulated driver: decode register item: %w", err)
	}
	return driver.RegisterItemResult{
		Simulated: true,
		Status:    "REGISTERED",
		ItemCode:  sub.ItemCode,
	}, nil
}

// SearchItems returns simulated items.
func (d *Driver) SearchItems(ctx context.Context, query string, limit int) (driver.ItemsResult, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	items := []driver.Item{
		{ItemCode: "ITEM1", ItemName: "SIMULATED ITEM", ItemClassCode: "00000000", ItemType: "2", TaxType: "B", OriginNation: "KE", PackagingUnit: "NT", QuantityUnit: "U", UnitPrice: "0.00"},
	}
	return driver.ItemsResult{Simulated: true, Items: items, Total: len(items)}, nil
}

// CheckTCC returns a simulated TCC result.
func (d *Driver) CheckTCC(ctx context.Context, kraPIN, tccNumber string) (driver.TCCResult, error) {
	return driver.TCCResult{
		Valid:      true,
		KRAPIN:     kraPIN,
		TCCNumber:  tccNumber,
		Status:     "ACTIVE",
		ExpiryDate: "2027-06-30",
		Source:     "simulated",
	}, nil
}

// ReconcilePurchases returns simulated purchase invoices.
func (d *Driver) ReconcilePurchases(ctx context.Context, fromDate, toDate, supplierPIN string) (driver.ReconcileResult, error) {
	invoices := []driver.PurchaseInvoice{
		{
			InvoiceNo:    1001,
			SupplierPIN:  "P051234567X",
			SupplierName: "SIMULATED SUPPLIER",
			InvoiceDate:  fromDate,
			TotalAmount:  "11600.00",
			VATAmount:    "1600.00",
		},
	}
	return driver.ReconcileResult{Simulated: true, Invoices: invoices, Total: len(invoices)}, nil
}

// PollNotices returns simulated KRA notices.
func (d *Driver) PollNotices(ctx context.Context) (driver.NoticesResult, error) {
	notices := []driver.Notice{
		{
			NoticeID:   "NOTICE-SIM-001",
			Title:      "SIMULATED NOTICE",
			Content:    "This is a simulated KRA notice.",
			NoticeDate: "2026-12-25",
		},
	}
	return driver.NoticesResult{Simulated: true, Notices: notices, Total: len(notices)}, nil
}
