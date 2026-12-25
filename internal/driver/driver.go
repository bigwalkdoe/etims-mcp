package driver

import (
	"context"
	"errors"
)

// ErrNotImplemented is returned by drivers that have not yet been wired up.
var ErrNotImplemented = errors.New("driver not implemented")

type VerifyPINResult struct {
	Valid               bool   `json:"valid"`
	KRAPIN              string `json:"kra_pin"`
	TaxpayerName        string `json:"taxpayer_name,omitempty"`
	TaxObligationStatus string `json:"tax_obligation_status,omitempty"`
	Source              string `json:"source"` // "gavaconnect" | "oscu" | "simulated"
}

// SubmitInvoiceResult is the response from submitting a fiscal invoice or credit
// note. A Simulated flag must be set true when the receipt was not issued by KRA.
type SubmitInvoiceResult struct {
	Simulated         bool   `json:"simulated"`
	Status            string `json:"status"` // "SIGNED" | "REJECTED" | "PENDING"
	KRAInvoiceNo      int64  `json:"kra_invoice_no,omitempty"`
	CUSerialNumber    string `json:"cu_serial_number,omitempty"`
	ReceiptNumber     int64  `json:"receipt_number,omitempty"`
	ReceiptSignature  string `json:"receipt_signature,omitempty"`
	InternalData      string `json:"internal_data,omitempty"`
	QRVerificationURL string `json:"qr_verification_url,omitempty"`
	ErrorCode         string `json:"error_code,omitempty"`
	ErrorMessage      string `json:"error_message,omitempty"`
}

// RegisterItemResult is the response from registering a product/service with KRA.
type RegisterItemResult struct {
	Simulated    bool   `json:"simulated"`
	Status       string `json:"status"` // "REGISTERED" | "REJECTED"
	ItemCode     string `json:"item_code,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// Item represents a registered product/service.
type Item struct {
	ItemCode      string `json:"item_code"`
	ItemName      string `json:"item_name"`
	ItemClassCode string `json:"item_class_code,omitempty"`
	ItemType      string `json:"item_type,omitempty"`
	TaxType       string `json:"tax_type,omitempty"`
	OriginNation  string `json:"origin_nation_code,omitempty"`
	PackagingUnit string `json:"packaging_unit,omitempty"`
	QuantityUnit  string `json:"quantity_unit,omitempty"`
	UnitPrice     string `json:"default_unit_price,omitempty"`
	StockQuantity string `json:"stock_quantity,omitempty"`
}

// ItemsResult is the response from listing registered items.
type ItemsResult struct {
	Simulated bool   `json:"simulated"`
	Items     []Item `json:"items"`
	Total     int    `json:"total"`
}

// TCCResult is the response from checking a Tax Compliance Certificate.
type TCCResult struct {
	Valid      bool   `json:"valid"`
	KRAPIN     string `json:"kra_pin"`
	TCCNumber  string `json:"tcc_number"`
	Status     string `json:"status,omitempty"`
	ExpiryDate string `json:"expiry_date,omitempty"`
	Source     string `json:"source"`
}

// PurchaseInvoice represents a supplier invoice filed against the business.
type PurchaseInvoice struct {
	InvoiceNo    int64  `json:"kra_invoice_no"`
	SupplierPIN  string `json:"supplier_pin"`
	SupplierName string `json:"supplier_name"`
	InvoiceDate  string `json:"invoice_date"`
	TotalAmount  string `json:"total_amount"`
	VATAmount    string `json:"vat_amount"`
}

// ReconcileResult is the response from reconciling purchase invoices.
type ReconcileResult struct {
	Simulated bool              `json:"simulated"`
	Invoices  []PurchaseInvoice `json:"invoices"`
	Total     int               `json:"total"`
}

// Notice represents a KRA eTIMS system notice.
type Notice struct {
	NoticeID   string `json:"notice_id"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	NoticeDate string `json:"notice_date"`
}

// NoticesResult is the response from polling KRA notices.
type NoticesResult struct {
	Simulated bool     `json:"simulated"`
	Notices   []Notice `json:"notices"`
	Total     int      `json:"total"`
}

// Driver is the abstraction over KRA OSCU, DigiTax, or a test simulator.
type Driver interface {
	VerifyPIN(ctx context.Context, kraPIN string) (VerifyPINResult, error)
	SubmitInvoice(ctx context.Context, payload []byte) (SubmitInvoiceResult, error)
	FindByIdempotencyKey(ctx context.Context, key string) (SubmitInvoiceResult, bool, error)
	SubmitCreditNote(ctx context.Context, payload []byte) (SubmitInvoiceResult, error)
	RegisterItem(ctx context.Context, payload []byte) (RegisterItemResult, error)
	SearchItems(ctx context.Context, query string, limit int) (ItemsResult, error)
	CheckTCC(ctx context.Context, kraPIN, tccNumber string) (TCCResult, error)
	ReconcilePurchases(ctx context.Context, fromDate, toDate, supplierPIN string) (ReconcileResult, error)
	PollNotices(ctx context.Context) (NoticesResult, error)
}
