package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver"
	"github.com/bigwalkdoe/etims-mcp/internal/fiscal"
	"github.com/bigwalkdoe/etims-mcp/internal/store"
)

const invoiceTool = "generate_etims_invoice"

// InvoiceService orchestrates the two-phase invoice flow.
type InvoiceService struct {
	drv        driver.Driver
	st         store.Store
	guard      *fiscal.Guard
	driverName string
	env        string
	simulated  bool
	branchID   string
}

// New creates an invoice service bound to the given dependencies.
func New(cfg *config.Config, drv driver.Driver, st store.Store) *InvoiceService {
	var g *fiscal.Guard
	if len(cfg.HMACSecret) >= 32 {
		g = fiscal.NewGuard(string(cfg.HMACSecret))
	}
	return &InvoiceService{
		drv:        drv,
		st:         st,
		guard:      g,
		driverName: cfg.Driver,
		env:        cfg.Environment,
		simulated:  cfg.Simulated || cfg.Driver == "simulated",
		branchID:   cfg.BranchID,
	}
}

// PreviewResult is the dry-run preview returned to the caller.
type PreviewResult struct {
	Status            string         `json:"status"`
	ConfirmationToken string         `json:"confirmation_token"`
	Summary           fiscal.Summary `json:"summary"`
	Simulated         bool           `json:"simulated"`
	NextStep          string         `json:"next_step"`
}

// SubmitResult is the outcome of an invoice submission.
type SubmitResult struct {
	Status       string                     `json:"status"`
	Simulated    bool                       `json:"simulated"`
	InvoiceNo    int64                      `json:"invoice_no,omitempty"`
	Receipt      driver.SubmitInvoiceResult `json:"receipt"`
	Summary      fiscal.Summary             `json:"summary"`
	Replayed     bool                       `json:"replayed,omitempty"`
	ErrorCode    string                     `json:"error_code,omitempty"`
	ErrorMessage string                     `json:"error_message,omitempty"`
}

// Preview validates the payload, computes the KRA tax breakdown, and issues a
// confirmation token. It performs no fiscal writes.
func (s *InvoiceService) Preview(ctx context.Context, raw []byte) (*PreviewResult, error) {
	if s.guard == nil {
		return nil, fmt.Errorf("HMAC secret required: set ETIMS_HMAC_SECRET to 32+ bytes")
	}
	p, err := fiscal.ParseInvoicePayload(raw)
	if err != nil {
		return nil, err
	}
	summary, err := fiscal.Calculate(p.Items)
	if err != nil {
		return nil, err
	}
	canonical, err := fiscal.CanonicalJSON(p)
	if err != nil {
		return nil, err
	}
	token, err := s.guard.IssueToken(invoiceTool, s.driverName, s.env, canonical)
	if err != nil {
		return nil, err
	}
	return &PreviewResult{
		Status:            "DRY_RUN_PREVIEW",
		ConfirmationToken: token,
		Summary:           summary,
		Simulated:         s.simulated,
		NextStep:          "Review totals, then call generate_etims_invoice with dry_run=false and this confirmation_token.",
	}, nil
}

// Submit verifies the token, reserves an invoice number, submits to the driver,
// and finalizes or marks pending/failed based on the outcome.
func (s *InvoiceService) Submit(ctx context.Context, raw []byte, token string) (*SubmitResult, error) {
	if s.guard == nil {
		return nil, fmt.Errorf("HMAC secret required: set ETIMS_HMAC_SECRET to 32+ bytes")
	}
	p, err := fiscal.ParseInvoicePayload(raw)
	if err != nil {
		return nil, err
	}
	canonical, err := fiscal.CanonicalJSON(p)
	if err != nil {
		return nil, err
	}
	if err := s.guard.VerifyToken(token, invoiceTool, s.driverName, s.env, canonical); err != nil {
		return nil, err
	}
	summary, err := fiscal.Calculate(p.Items)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(canonical)
	payloadHash := hex.EncodeToString(sum[:])

	inv, created, err := s.st.ReserveNew(ctx, s.branchID, p.IdempotencyKey, payloadHash)
	if err != nil {
		return nil, err
	}
	if !created {
		if inv.Status == store.StatusSigned {
			receipt := parseReceipt(inv.ReceiptJSON)
			return &SubmitResult{
				Status:    "SIGNED",
				Simulated: receipt.Simulated || s.simulated,
				InvoiceNo: inv.InvoiceNo,
				Receipt:   receipt,
				Summary:   summary,
				Replayed:  true,
			}, nil
		}
		return nil, fmt.Errorf("invoice %s already exists with status %s; not resubmitted", p.IdempotencyKey, inv.Status)
	}

	subJSON, err := json.Marshal(buildSubmission(s.branchID, p, summary, inv.InvoiceNo))
	if err != nil {
		_ = s.st.MarkFailed(ctx, inv.ID, "marshal submission")
		return nil, fmt.Errorf("build submission: %w", err)
	}
	res, err := s.drv.SubmitInvoice(ctx, subJSON)
	if err != nil {
		_ = s.st.MarkPending(ctx, inv.ID, err.Error())
		return nil, fmt.Errorf("submission outcome unknown (marked pending): %w", err)
	}
	switch res.Status {
	case "SIGNED":
		receiptJSON, _ := json.Marshal(res)
		if err := s.st.Finalize(ctx, inv.ID, string(receiptJSON)); err != nil {
			return nil, fmt.Errorf("finalize invoice: %w", err)
		}
		return &SubmitResult{
			Status:    "SIGNED",
			Simulated: res.Simulated || s.simulated,
			InvoiceNo: inv.InvoiceNo,
			Receipt:   res,
			Summary:   summary,
		}, nil
	case "PENDING":
		_ = s.st.MarkPending(ctx, inv.ID, res.ErrorMessage)
		return &SubmitResult{
			Status:       "PENDING",
			Simulated:    res.Simulated || s.simulated,
			InvoiceNo:    inv.InvoiceNo,
			Receipt:      res,
			Summary:      summary,
			ErrorMessage: res.ErrorMessage,
		}, nil
	case "REJECTED":
		_ = s.st.MarkFailed(ctx, inv.ID, res.ErrorMessage)
		return &SubmitResult{
			Status:       "REJECTED",
			Simulated:    res.Simulated || s.simulated,
			InvoiceNo:    inv.InvoiceNo,
			Receipt:      res,
			Summary:      summary,
			ErrorCode:    res.ErrorCode,
			ErrorMessage: res.ErrorMessage,
		}, nil
	default:
		_ = s.st.MarkPending(ctx, inv.ID, "unknown driver status: "+res.Status)
		return nil, fmt.Errorf("unknown driver status %q (marked pending)", res.Status)
	}
}

// buildSubmission constructs the driver-facing invoice document.
func buildSubmission(branchID string, p *fiscal.InvoicePayload, summary fiscal.Summary, invoiceNo int64) map[string]any {
	items := make([]map[string]any, len(p.Items))
	for i, l := range p.Items {
		items[i] = map[string]any{
			"item_code":            l.ItemCode,
			"item_name":            l.ItemName,
			"quantity":             l.Quantity.String(),
			"unit_price_inclusive": l.UnitPriceInclusive.String(),
			"discount_rate":        l.DiscountRate.String(),
			"tax_type":             l.TaxType,
		}
	}
	return map[string]any{
		"idempotency_key": p.IdempotencyKey,
		"invoice_no":      invoiceNo,
		"branch_id":       branchID,
		"payment_type":    p.PaymentType,
		"customer_pin":    p.CustomerPIN,
		"customer_name":   p.CustomerName,
		"currency":        p.Currency,
		"exchange_rate":   p.ExchangeRate.String(),
		"items":           items,
		"totals": map[string]any{
			"total_gross_amount":    summary.TotalGrossAmount.String(),
			"total_discount_amount": summary.TotalDiscountAmount.String(),
			"total_supply_amount":   summary.TotalSupplyAmount.String(),
			"total_taxable_base":    summary.TotalTaxableBase.String(),
			"total_vat":             summary.TotalVAT.String(),
			"total_payable":         summary.TotalPayable.String(),
			"taxable_by_type": map[string]any{
				"A": summary.TaxableByType["A"].String(),
				"B": summary.TaxableByType["B"].String(),
				"C": summary.TaxableByType["C"].String(),
				"D": summary.TaxableByType["D"].String(),
				"E": summary.TaxableByType["E"].String(),
			},
			"vat_by_type": map[string]any{
				"A": summary.VATByType["A"].String(),
				"B": summary.VATByType["B"].String(),
				"C": summary.VATByType["C"].String(),
				"D": summary.VATByType["D"].String(),
				"E": summary.VATByType["E"].String(),
			},
		},
	}
}

func parseReceipt(raw string) driver.SubmitInvoiceResult {
	if raw == "" {
		return driver.SubmitInvoiceResult{}
	}
	var r driver.SubmitInvoiceResult
	_ = json.Unmarshal([]byte(raw), &r)
	return r
}
