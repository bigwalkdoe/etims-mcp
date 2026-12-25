package oscu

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

// Config holds OSCU driver configuration.
type Config struct {
	TIN          string
	BranchID     string
	DeviceSerial string
	CMCKey       string
	Environment  string // sandbox | production
}

// Driver implements the KRA OSCU v2.0 device protocol.
type Driver struct {
	cfg             Config
	client          *http.Client
	cmcKey          string
	baseURLOverride string
}

// New creates an OSCU driver. The cmcKey is taken from cfg.CMCKey or, if empty,
// obtained via /selectInitOsdcInfo on first use.
func New(cfg Config) *Driver {
	base := "https://etims-api.kra.go.ke/etims-api"
	if cfg.Environment == "sandbox" {
		base = "https://etims-api-sbx.kra.go.ke/etims-api"
	}
	return &Driver{
		cfg:             cfg,
		client:          &http.Client{Timeout: 30 * time.Second},
		cmcKey:          cfg.CMCKey,
		baseURLOverride: base,
	}
}

// NewWithBaseURL creates a driver pointed at a custom base URL (for tests).
func NewWithBaseURL(cfg Config, base string) *Driver {
	d := New(cfg)
	d.baseURLOverride = base
	return d
}

func (d *Driver) baseURL() string {
	if d.baseURLOverride != "" {
		return d.baseURLOverride
	}
	if d.cfg.Environment == "sandbox" {
		return "https://etims-api-sbx.kra.go.ke/etims-api"
	}
	return "https://etims-api.kra.go.ke/etims-api"
}

// ensureCMCKey obtains a communication key if none is configured.
func (d *Driver) ensureCMCKey(ctx context.Context) (string, error) {
	if d.cmcKey != "" {
		return d.cmcKey, nil
	}
	body := map[string]any{
		"tin":      d.cfg.TIN,
		"bhfId":    d.cfg.BranchID,
		"dvcSrlNo": d.cfg.DeviceSerial,
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		Data      struct {
			Info struct {
				CMCKey string `json:"cmcKey"`
			} `json:"info"`
		} `json:"data"`
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL()+"/selectInitOsdcInfo", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	httpResp, err := d.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request: %w", err)
	}
	defer httpResp.Body.Close()
	rb, _ := io.ReadAll(httpResp.Body)
	if err := json.Unmarshal(rb, &resp); err != nil {
		return "", fmt.Errorf("decode: %w: %s", err, string(rb))
	}
	if resp.ResultCd != "000" {
		return "", fmt.Errorf("device init failed: %s %s", resp.ResultCd, resp.ResultMsg)
	}
	if resp.Data.Info.CMCKey == "" {
		return "", fmt.Errorf("device init returned empty cmcKey")
	}
	d.cmcKey = resp.Data.Info.CMCKey
	return d.cmcKey, nil
}

// post performs an authenticated OSCU POST and decodes the JSON response.
func (d *Driver) post(ctx context.Context, path string, body any, out any) error {
	cmcKey, err := d.ensureCMCKey(ctx)
	if err != nil {
		return err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL()+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("tin", d.cfg.TIN)
	req.Header.Set("bhfId", d.cfg.BranchID)
	req.Header.Set("cmcKey", cmcKey)
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("http %d: %s", resp.StatusCode, string(respBody))
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decode response: %w: %s", err, string(respBody))
	}
	return nil
}

// --- Driver interface implementation ---

func (d *Driver) VerifyPIN(ctx context.Context, kraPIN string) (driver.VerifyPINResult, error) {
	body := map[string]any{
		"tin":     d.cfg.TIN,
		"bhfId":   d.cfg.BranchID,
		"custTin": kraPIN,
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		Data      struct {
			Customer struct {
				CustNm string `json:"custNm"`
			} `json:"customer"`
		} `json:"data"`
	}
	if err := d.post(ctx, "/selectCustomer", body, &resp); err != nil {
		return driver.VerifyPINResult{}, err
	}
	if resp.ResultCd == "001" {
		return driver.VerifyPINResult{Valid: false, KRAPIN: kraPIN, Source: "oscu"}, nil
	}
	if resp.ResultCd != "000" {
		return driver.VerifyPINResult{}, fmt.Errorf("verify pin failed: %s %s", resp.ResultCd, resp.ResultMsg)
	}
	return driver.VerifyPINResult{
		Valid:               true,
		KRAPIN:              kraPIN,
		TaxpayerName:        resp.Data.Customer.CustNm,
		TaxObligationStatus: "ACTIVE",
		Source:              "oscu",
	}, nil
}

func (d *Driver) SubmitInvoice(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	return d.submitSales(ctx, payload, "S", 0)
}

func (d *Driver) SubmitCreditNote(ctx context.Context, payload []byte) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		OriginalKRAInvoiceNo int64 `json:"original_kra_invoice_no"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.SubmitInvoiceResult{}, err
	}
	return d.submitSales(ctx, payload, "R", sub.OriginalKRAInvoiceNo)
}

func (d *Driver) submitSales(ctx context.Context, payload []byte, rcptTyCd string, orgInvcNo int64) (driver.SubmitInvoiceResult, error) {
	var sub struct {
		IdempotencyKey string `json:"idempotency_key"`
		InvoiceNo      int64  `json:"invoice_no"`
		PaymentType    string `json:"payment_type"`
		CustomerPIN    string `json:"customer_pin"`
		CustomerName   string `json:"customer_name"`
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
			TaxableByType map[string]string `json:"taxable_by_type"`
			VATByType     map[string]string `json:"vat_by_type"`
			TotalGross    string            `json:"total_gross_amount"`
			TotalDiscount string            `json:"total_discount_amount"`
			TotalSupply   string            `json:"total_supply_amount"`
			TotalTaxable  string            `json:"total_taxable_base"`
			TotalVAT      string            `json:"total_vat"`
			TotalPayable  string            `json:"total_payable"`
		} `json:"totals"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.SubmitInvoiceResult{}, fmt.Errorf("decode submission: %w", err)
	}

	// Build itemList.
	itemList := make([]map[string]any, 0, len(sub.Items))
	for i, it := range sub.Items {
		qty := parseFloat(it.Quantity)
		prc := parseFloat(it.UnitPriceInclusive)
		dcRt := parseFloat(it.DiscountRate)
		splyAmt := qty * prc
		dcAmt := splyAmt * (dcRt / 100.0)
		splyAmt -= dcAmt
		taxTyCd := it.TaxType
		taxblAmt := splyAmt
		taxAmt := 0.0
		if taxTyCd == "B" {
			taxblAmt = splyAmt / 1.16
			taxAmt = splyAmt - taxblAmt
		} else if taxTyCd == "E" {
			taxblAmt = splyAmt / 1.08
			taxAmt = splyAmt - taxblAmt
		}
		itemList = append(itemList, map[string]any{
			"itemSeq":   i + 1,
			"itemCd":    it.ItemCode,
			"itemClsCd": "",
			"itemNm":    it.ItemName,
			"bcd":       nil,
			"pkgUnitCd": "NT",
			"pkg":       1,
			"qtyUnitCd": "U",
			"qty":       qty,
			"prc":       prc,
			"splyAmt":   round2(splyAmt),
			"dcRt":      dcRt,
			"dcAmt":     round2(dcAmt),
			"taxTyCd":   taxTyCd,
			"taxblAmt":  round2(taxblAmt),
			"taxAmt":    round2(taxAmt),
			"totAmt":    round2(splyAmt),
		})
	}

	// Per-type buckets from submission.
	tb := sub.Totals.TaxableByType
	vb := sub.Totals.VATByType
	getF := func(m map[string]string, k string) float64 {
		if m == nil {
			return 0
		}
		return parseFloat(m[k])
	}

	now := time.Now()
	salesDt := now.Format("20060102")
	cfmDt := now.Format("20060102150405")
	pmtTyCd := sub.PaymentType
	if pmtTyCd == "" {
		pmtTyCd = "01"
	}

	reqPayload := map[string]any{
		"tin":          d.cfg.TIN,
		"bhfId":        d.cfg.BranchID,
		"invcNo":       sub.InvoiceNo,
		"orgInvcNo":    orgInvcNo,
		"trdInvcNo":    sub.IdempotencyKey,
		"custTin":      sub.CustomerPIN,
		"custNm":       sub.CustomerName,
		"salesTyCd":    "N",
		"rcptTyCd":     rcptTyCd,
		"pmtTyCd":      pmtTyCd,
		"salesSttsCd":  "02",
		"cfmDt":        cfmDt,
		"salesDt":      salesDt,
		"totItemCnt":   len(itemList),
		"taxblAmtA":    getF(tb, "A"),
		"taxblAmtB":    getF(tb, "B"),
		"taxblAmtC":    getF(tb, "C"),
		"taxblAmtD":    getF(tb, "D"),
		"taxblAmtE":    getF(tb, "E"),
		"taxRtA":       0,
		"taxRtB":       16,
		"taxRtC":       0,
		"taxRtD":       0,
		"taxRtE":       8,
		"taxAmtA":      getF(vb, "A"),
		"taxAmtB":      getF(vb, "B"),
		"taxAmtC":      getF(vb, "C"),
		"taxAmtD":      getF(vb, "D"),
		"taxAmtE":      getF(vb, "E"),
		"totTaxblAmt":  parseFloat(sub.Totals.TotalTaxable),
		"totTaxAmt":    parseFloat(sub.Totals.TotalVAT),
		"totAmt":       parseFloat(sub.Totals.TotalPayable),
		"prchrAcptcYn": "N",
		"regrId":       "etims-mcp",
		"regrNm":       "etims-mcp",
		"modrId":       "etims-mcp",
		"modrNm":       "etims-mcp",
		"receipt": map[string]any{
			"custTin":      sub.CustomerPIN,
			"rcptPbctDt":   cfmDt,
			"trdeNm":       sub.CustomerName,
			"adrs":         "",
			"topMsg":       "Thank you",
			"btmMsg":       "",
			"prchrAcptcYn": "N",
		},
		"itemList": itemList,
	}

	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		ResultDt  string `json:"resultDt"`
		Data      struct {
			CurRcptNo int64  `json:"curRcptNo"`
			TotRcptNo int64  `json:"totRcptNo"`
			IntrlData string `json:"intrlData"`
			RcptSign  string `json:"rcptSign"`
			SDCDtTime string `json:"sdcDateTime"`
		} `json:"data"`
	}
	if err := d.post(ctx, "/saveTrnsSalesOsdc", reqPayload, &resp); err != nil {
		return driver.SubmitInvoiceResult{}, err
	}
	if resp.ResultCd != "000" {
		return driver.SubmitInvoiceResult{
			Simulated:    false,
			Status:       "REJECTED",
			ErrorCode:    resp.ResultCd,
			ErrorMessage: resp.ResultMsg,
		}, nil
	}
	return driver.SubmitInvoiceResult{
		Simulated:         false,
		Status:            "SIGNED",
		KRAInvoiceNo:      sub.InvoiceNo,
		CUSerialNumber:    fmt.Sprintf("%d", resp.Data.TotRcptNo),
		ReceiptNumber:     resp.Data.CurRcptNo,
		ReceiptSignature:  resp.Data.RcptSign,
		InternalData:      resp.Data.IntrlData,
		QRVerificationURL: "https://kra.go.ke",
	}, nil
}

func (d *Driver) FindByIdempotencyKey(ctx context.Context, key string) (driver.SubmitInvoiceResult, bool, error) {
	return driver.SubmitInvoiceResult{}, false, driver.ErrNotImplemented
}

func (d *Driver) RegisterItem(ctx context.Context, payload []byte) (driver.RegisterItemResult, error) {
	var sub struct {
		ItemCode         string `json:"item_code"`
		ItemClassCode    string `json:"item_class_code"`
		ItemName         string `json:"item_name"`
		ItemType         string `json:"item_type"`
		OriginNation     string `json:"origin_nation_code"`
		PackagingUnit    string `json:"packaging_unit"`
		QuantityUnit     string `json:"quantity_unit"`
		TaxType          string `json:"tax_type"`
		DefaultUnitPrice string `json:"default_unit_price"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return driver.RegisterItemResult{}, err
	}
	if sub.PackagingUnit == "" {
		sub.PackagingUnit = "NT"
	}
	if sub.QuantityUnit == "" {
		sub.QuantityUnit = "U"
	}
	if sub.OriginNation == "" {
		sub.OriginNation = "KE"
	}
	body := map[string]any{
		"tin":         d.cfg.TIN,
		"bhfId":       d.cfg.BranchID,
		"itemCd":      sub.ItemCode,
		"itemClsCd":   sub.ItemClassCode,
		"itemNm":      sub.ItemName,
		"itemTyCd":    sub.ItemType,
		"originNatCd": sub.OriginNation,
		"pkgUnitCd":   sub.PackagingUnit,
		"qtyUnitCd":   sub.QuantityUnit,
		"taxTyCd":     sub.TaxType,
		"dcRt":        0,
		"regrId":      "etims-mcp",
		"regrNm":      "etims-mcp",
		"modrId":      "etims-mcp",
		"modrNm":      "etims-mcp",
	}
	// default unit price
	if p := parseFloat(sub.DefaultUnitPrice); p > 0 {
		body["prc"] = p
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
	}
	if err := d.post(ctx, "/saveItem", body, &resp); err != nil {
		return driver.RegisterItemResult{}, err
	}
	if resp.ResultCd != "000" {
		return driver.RegisterItemResult{Simulated: false, Status: "REJECTED", ErrorCode: resp.ResultCd, ErrorMessage: resp.ResultMsg}, nil
	}
	return driver.RegisterItemResult{Simulated: false, Status: "REGISTERED", ItemCode: sub.ItemCode}, nil
}

func (d *Driver) SearchItems(ctx context.Context, query string, limit int) (driver.ItemsResult, error) {
	body := map[string]any{
		"tin":       d.cfg.TIN,
		"bhfId":     d.cfg.BranchID,
		"lastReqDt": "0",
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		Data      struct {
			ItemList []struct {
				ItemCd      string  `json:"itemCd"`
				ItemNm      string  `json:"itemNm"`
				ItemClsCd   string  `json:"itemClsCd"`
				ItemTyCd    string  `json:"itemTyCd"`
				TaxTyCd     string  `json:"taxTyCd"`
				OriginNatCd string  `json:"originNatCd"`
				PkgUnitCd   string  `json:"pkgUnitCd"`
				QtyUnitCd   string  `json:"qtyUnitCd"`
				Prc         float64 `json:"prc"`
				StkQty      float64 `json:"stkQty"`
			} `json:"itemList"`
		} `json:"data"`
	}
	if err := d.post(ctx, "/selectItemList", body, &resp); err != nil {
		return driver.ItemsResult{}, err
	}
	if resp.ResultCd != "000" {
		return driver.ItemsResult{}, fmt.Errorf("search items failed: %s %s", resp.ResultCd, resp.ResultMsg)
	}
	items := make([]driver.Item, 0, len(resp.Data.ItemList))
	for _, it := range resp.Data.ItemList {
		if query != "" && !contains(it.ItemNm, query) && !contains(it.ItemCd, query) {
			continue
		}
		items = append(items, driver.Item{
			ItemCode:      it.ItemCd,
			ItemName:      it.ItemNm,
			ItemClassCode: it.ItemClsCd,
			ItemType:      it.ItemTyCd,
			TaxType:       it.TaxTyCd,
			OriginNation:  it.OriginNatCd,
			PackagingUnit: it.PkgUnitCd,
			QuantityUnit:  it.QtyUnitCd,
			UnitPrice:     fmt.Sprintf("%.2f", it.Prc),
			StockQuantity: fmt.Sprintf("%.2f", it.StkQty),
		})
		if len(items) >= limit && limit > 0 {
			break
		}
	}
	if limit <= 0 {
		limit = 25
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return driver.ItemsResult{Simulated: false, Items: items, Total: len(items)}, nil
}

func (d *Driver) CheckTCC(ctx context.Context, kraPIN, tccNumber string) (driver.TCCResult, error) {
	return driver.TCCResult{}, driver.ErrNotImplemented
}

func (d *Driver) ReconcilePurchases(ctx context.Context, fromDate, toDate, supplierPIN string) (driver.ReconcileResult, error) {
	body := map[string]any{
		"tin":       d.cfg.TIN,
		"bhfId":     d.cfg.BranchID,
		"lastReqDt": "0",
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		Data      struct {
			TrnsPurchaseList []struct {
				InvcNo   int64   `json:"invcNo"`
				SpplrTin string  `json:"spplrTin"`
				SpplrNm  string  `json:"spplrNm"`
				PchsDt   string  `json:"pchsDt"`
				TotAmt   float64 `json:"totAmt"`
				TaxAmt   float64 `json:"taxAmt"`
			} `json:"trnsPurchaseList"`
		} `json:"data"`
	}
	if err := d.post(ctx, "/selectTrnsPurchaseSalesList", body, &resp); err != nil {
		return driver.ReconcileResult{}, err
	}
	if resp.ResultCd != "000" {
		return driver.ReconcileResult{}, fmt.Errorf("reconcile failed: %s %s", resp.ResultCd, resp.ResultMsg)
	}
	invoices := make([]driver.PurchaseInvoice, 0, len(resp.Data.TrnsPurchaseList))
	for _, p := range resp.Data.TrnsPurchaseList {
		if supplierPIN != "" && p.SpplrTin != supplierPIN {
			continue
		}
		invoices = append(invoices, driver.PurchaseInvoice{
			InvoiceNo:    p.InvcNo,
			SupplierPIN:  p.SpplrTin,
			SupplierName: p.SpplrNm,
			InvoiceDate:  p.PchsDt,
			TotalAmount:  fmt.Sprintf("%.2f", p.TotAmt),
			VATAmount:    fmt.Sprintf("%.2f", p.TaxAmt),
		})
	}
	return driver.ReconcileResult{Simulated: false, Invoices: invoices, Total: len(invoices)}, nil
}

func (d *Driver) PollNotices(ctx context.Context) (driver.NoticesResult, error) {
	body := map[string]any{
		"tin":       d.cfg.TIN,
		"bhfId":     d.cfg.BranchID,
		"lastReqDt": "0",
	}
	var resp struct {
		ResultCd  string `json:"resultCd"`
		ResultMsg string `json:"resultMsg"`
		Data      struct {
			NoticeList []struct {
				NoticeNo    string `json:"noticeNo"`
				NoticeTitle string `json:"noticeTitle"`
				NoticeCont  string `json:"noticeCont"`
				NoticeDt    string `json:"noticeDt"`
			} `json:"noticeList"`
		} `json:"data"`
	}
	if err := d.post(ctx, "/selectNoticeList", body, &resp); err != nil {
		return driver.NoticesResult{}, err
	}
	if resp.ResultCd != "000" {
		return driver.NoticesResult{}, fmt.Errorf("poll notices failed: %s %s", resp.ResultCd, resp.ResultMsg)
	}
	notices := make([]driver.Notice, 0, len(resp.Data.NoticeList))
	for _, n := range resp.Data.NoticeList {
		notices = append(notices, driver.Notice{
			NoticeID:   n.NoticeNo,
			Title:      n.NoticeTitle,
			Content:    n.NoticeCont,
			NoticeDate: n.NoticeDt,
		})
	}
	return driver.NoticesResult{Simulated: false, Notices: notices, Total: len(notices)}, nil
}

// --- helpers ---

func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100.0
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
