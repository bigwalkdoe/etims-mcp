package fiscal

import (
	"encoding/json"
	"fmt"

	"github.com/shopspring/decimal"
)

// LineInput is a single invoice line. Money and quantity are decoded as json.Number
// to preserve the exact decimal representation from the client payload.
type LineInput struct {
	ItemCode             string      `json:"item_code"`
	ItemName             string      `json:"item_name"`
	Quantity             json.Number `json:"quantity"`
	UnitPriceInclusive   json.Number `json:"unit_price_inclusive"`
	DiscountRate         json.Number `json:"discount_rate"`
	TaxType              string      `json:"tax_type"`
}

// LineBreakdown is the exact per-line calculation.
type LineBreakdown struct {
	ItemCode           string  `json:"item_code"`
	ItemName           string  `json:"item_name"`
	TaxType            string  `json:"tax_type"`
	GrossAmount        Amount  `json:"gross_amount"`
	DiscountAmount     Amount  `json:"discount_amount"`
	SupplyAmount       Amount  `json:"supply_amount"`
	TaxableBase        Amount  `json:"taxable_base"`
	VAT                Amount  `json:"vat_amount"`
}

// Summary aggregates per-type and overall totals.
type Summary struct {
	Lines                []LineBreakdown        `json:"lines"`
	TaxableByType        map[string]Amount      `json:"taxable_by_type"`
	VATByType            map[string]Amount      `json:"vat_by_type"`
	TotalGrossAmount     Amount                 `json:"total_gross_amount"`
	TotalDiscountAmount  Amount                 `json:"total_discount_amount"`
	TotalSupplyAmount    Amount                 `json:"total_supply_amount"`
	TotalTaxableBase     Amount                 `json:"total_taxable_base"`
	TotalVAT             Amount                 `json:"total_vat"`
	TotalPayable         Amount                 `json:"total_payable"`
}

var validTaxTypes = map[string]struct{}{
	"A": {}, "B": {}, "C": {}, "D": {}, "E": {},
}

var taxRates = map[string]decimal.Decimal{
	"A": decimal.NewFromInt(0),
	"B": decimal.RequireFromString("0.16"),
	"C": decimal.NewFromInt(0),
	"D": decimal.NewFromInt(0),
	"E": decimal.RequireFromString("0.08"),
}

// Calculate computes KRA TIS v2.0 tax-inclusive line math for the given items.
// All money is held and returned as integer cents; no float64 is used for money.
func Calculate(items []LineInput) (Summary, error) {
	summary := Summary{
		Lines:               make([]LineBreakdown, 0, len(items)),
		TaxableByType:       make(map[string]Amount, len(validTaxTypes)),
		VATByType:           make(map[string]Amount, len(validTaxTypes)),
		TotalGrossAmount:    0,
		TotalDiscountAmount: 0,
		TotalSupplyAmount:   0,
		TotalTaxableBase:    0,
		TotalVAT:            0,
		TotalPayable:        0,
	}
	for t := range validTaxTypes {
		summary.TaxableByType[t] = 0
		summary.VATByType[t] = 0
	}

	if len(items) == 0 {
		return summary, fmt.Errorf("items must contain at least one line")
	}

	for _, in := range items {
		line, err := calculateLine(in)
		if err != nil {
			return summary, err
		}
		summary.Lines = append(summary.Lines, line)
		summary.TaxableByType[line.TaxType] += line.TaxableBase
		summary.VATByType[line.TaxType] += line.VAT
		summary.TotalGrossAmount += line.GrossAmount
		summary.TotalDiscountAmount += line.DiscountAmount
		summary.TotalSupplyAmount += line.SupplyAmount
		summary.TotalTaxableBase += line.TaxableBase
		summary.TotalVAT += line.VAT
	}
	summary.TotalPayable = summary.TotalSupplyAmount
	return summary, nil
}

func calculateLine(in LineInput) (LineBreakdown, error) {
	qty, err := parseDecimal(in.Quantity)
	if err != nil {
		return LineBreakdown{}, fmt.Errorf("item %q quantity: %w", in.ItemCode, err)
	}
	price, err := parseDecimal(in.UnitPriceInclusive)
	if err != nil {
		return LineBreakdown{}, fmt.Errorf("item %q unit price: %w", in.ItemCode, err)
	}
	discRate, err := parseDecimal(in.DiscountRate)
	if err != nil {
		return LineBreakdown{}, fmt.Errorf("item %q discount rate: %w", in.ItemCode, err)
	}
	rate, ok := taxRates[in.TaxType]
	if !ok {
		return LineBreakdown{}, fmt.Errorf("item %q invalid KRA tax_type %q (expected A, B, C, D or E)", in.ItemCode, in.TaxType)
	}

	if in.ItemCode == "" {
		return LineBreakdown{}, fmt.Errorf("item code must not be empty")
	}
	if qty.IsZero() || qty.IsNegative() {
		return LineBreakdown{}, fmt.Errorf("item %q quantity must be > 0", in.ItemCode)
	}
	if price.IsNegative() {
		return LineBreakdown{}, fmt.Errorf("item %q unit_price_inclusive must be >= 0", in.ItemCode)
	}
	if discRate.LessThan(decimal.NewFromInt(0)) || discRate.GreaterThan(decimal.NewFromInt(100)) {
		return LineBreakdown{}, fmt.Errorf("item %q discount_rate must be between 0 and 100", in.ItemCode)
	}

	grossDec := qty.Mul(price)
	gross, err := toCents(grossDec)
	if err != nil {
		return LineBreakdown{}, fmt.Errorf("item %q gross: %w", in.ItemCode, err)
	}

	discountDec := grossDec.Mul(discRate.Div(decimal.NewFromInt(100)))
	discount, err := toCents(discountDec)
	if err != nil {
		return LineBreakdown{}, fmt.Errorf("item %q discount: %w", in.ItemCode, err)
	}

	supply := gross - discount

	base, vat := supply, Amount(0)
	if rate.IsPositive() {
		supplyDec := decimal.NewFromInt(int64(supply)).Div(decimal.NewFromInt(centsPerUnit))
		baseDec := supplyDec.Div(decimal.NewFromInt(1).Add(rate))
		base, err = toCents(baseDec)
		if err != nil {
			return LineBreakdown{}, fmt.Errorf("item %q taxable base: %w", in.ItemCode, err)
		}
		vat = supply - base
	}

	return LineBreakdown{
		ItemCode:       in.ItemCode,
		ItemName:       in.ItemName,
		TaxType:        in.TaxType,
		GrossAmount:    gross,
		DiscountAmount: discount,
		SupplyAmount:   supply,
		TaxableBase:    base,
		VAT:            vat,
	}, nil
}
