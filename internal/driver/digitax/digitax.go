package digitax

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bigwalkdoe/etims-mcp/internal/driver"
)

// Config holds DigiTax driver configuration.
type Config struct {
	APIKey      string
	Environment string
}

// Driver implements the DigiTax Kenya API.
type Driver struct {
	cfg             Config
	client          *http.Client
	baseURLOverride string
}

// New creates a DigiTax driver.
func New(cfg Config) *Driver {
	return &Driver{cfg: cfg, client: &http.Client{Timeout: 30 * time.Second}}
}

func (d *Driver) baseURL() string {
	if d.baseURLOverride != "" {
		return d.baseURLOverride
	}
	return "https://api.digitax.tech/ke/v2"
}

func (d *Driver) do(ctx context.Context, method, path string, body any, out any) error {
	var r *http.Request
	var err error
	if body != nil {
		b, _ := json.Marshal(body)
		r, err = http.NewRequestWithContext(ctx, method, d.baseURL()+path, bytes.NewReader(b))
	} else {
		r, err = http.NewRequestWithContext(ctx, method, d.baseURL()+path, nil)
	}
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+d.cfg.APIKey)
	resp, err := d.client.Do(r)
	if err != nil {
		return fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("http %d: %s", resp.StatusCode, string(rb))
	}
	if out != nil {
		if err := json.Unmarshal(rb, out); err != nil {
			return fmt.Errorf("decode: %w: %s", err, string(rb))
		}
	}
	return nil
}

func (d *Driver) VerifyPIN(ctx context.Context, kraPIN string) (driver.VerifyPINResult, error) {
	// DigiTax has no direct PIN verification; return a best-effort stub.
	return driver.VerifyPINResult{Valid: true, KRAPIN: kraPIN, Source: "digitax"}, nil
}

func (d *Driver) SubmitInvoice(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	return d.submit(ctx, payload, "S", 0)
}

func (d *Driver) SubmitCreditNote(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		OriginalKRAInvoiceNo int64 `json:"original_kra_invoice_no"`
	}
	_ = json.Unmarshal(payload, &sub)
	return d.submit(ctx, payload, "R", sub.OriginalKRAInvoiceNo)
}

func (d *Driver) submit(ctx context.Context, payload []byte, rcptTyCd string, orgInvcNo int64) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		IdempotencyKey string `json:"idempotency_key"`
		CustomerPIN    string `json:"customer_pin"`
		CustomerName   string `json:"customer_name"`
		PaymentType    string `json:"payment_type"`
		Currency       string `json:"currency"`
		Items          []struct {
			ItemCode           string `json:"item_code"`
			ItemName           string `json:"item_name"`
			Quantity           string `json:"quantity"`
			UnitPriceInclusive string `json:"unit_price_inclusive"`
			DiscountRate       string `json:"discount_rate"`
			TaxType            string `json:"tax_type"`
		} `json:"items"`
		Totals struct {
			TotalPayable string `json:"total_payable"`
		} `json:"totals"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.SubmitInvoiceResult{}, err
	}
	if sub.Currency == "" {
		sub.Currency = "KES"
	}
	if sub.PaymentType == "" {
		sub.PaymentType = "01"
	}

	items := make([]map[string]any, 0, len(sub.Items))
	for _, it := range sub.Items {
		items = append(items, map[string]any{
			"item_id":       it.ItemCode,
			"item_name":     it.ItemName,
			"quantity":      parseFloat(it.Quantity),
			"unit_price":    parseFloat(it.UnitPriceInclusive),
			"tax_type":      it.TaxType,
			"discount_rate": parseFloat(it.DiscountRate),
		})
	}
	body := map[string]any{
		"invoice_reference": sub.IdempotencyKey,
		"receipt_type_code": rcptTyCd,
		"customer_tin":      sub.CustomerPIN,
		"customer_name":     sub.CustomerName,
		"currency":          sub.Currency,
		"payment_type":      sub.PaymentType,
		"items":             items,
	}
	if orgInvcNo > 0 {
		body["original_sale_id"] = orgInvcNo
	}
	if rcptTyCd == "R" {
		body["credit_note_reason"] = "06"
	}

	var resp struct {
		ID               string `json:"id"`
		SerialNumber     string `json:"serial_number"`
		ReceiptNumber    int    `json:"receipt_number"`
		InvoiceNumber    int    `json:"invoice_number"`
		InternalData     string `json:"internal_data"`
		ReceiptSignature string `json:"receipt_signature"`
		EtimsURL         string `json:"etims_url"`
		Status           string `json:"status"`
	}
	if err := d.do(ctx, "POST", "/sales", body, &resp); err != nil {
		return driver.SubmitInvoiceResult{}, err
	}
	status := "SIGNED"
	if resp.Status == "PENDING" {
		status = "PENDING"
	} else if resp.Status == "FAILED" {
		status = "REJECTED"
	}
	return driver.SubmitInvoiceResult{
		Simulated:         false,
		Status:            status,
		CUSerialNumber:    resp.SerialNumber,
		ReceiptNumber:     int64(resp.ReceiptNumber),
		ReceiptSignature:  resp.ReceiptSignature,
		InternalData:      resp.InternalData,
		QRVerificationURL: resp.EtimsURL,
	}, nil
}

func (d *Driver) FindByIdempotencyKey(ctx context.Context, key string) (driver.SubmitInvoiceResult, bool, error) {
	return driver.SubmitInvoiceResult{}, false, driver.ErrNotImplemented
}

func (d *Driver) RegisterItem(ctx context.Context, payload []byte) (driver.RegisterItemResult, error) {
	return driver.RegisterItemResult{}, driver.ErrNotImplemented
}
func (d *Driver) SearchItems(ctx context.Context, query string, limit int) (driver.ItemsResult, error) {
	return driver.ItemsResult{}, driver.ErrNotImplemented
}
func (d *Driver) CheckTCC(ctx context.Context, kraPIN, tccNumber string) (driver.TCCResult, error) {
	return driver.TCCResult{}, driver.ErrNotImplemented
}
func (d *Driver) ReconcilePurchases(ctx context.Context, fromDate, toDate, supplierPIN string) (driver.ReconcileResult, error) {
	return driver.ReconcileResult{}, driver.ErrNotImplemented
}
func (d *Driver) PollNotices(ctx context.Context) (driver.NoticesResult, error) {
	return driver.NoticesResult{}, driver.ErrNotImplemented
}

func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
