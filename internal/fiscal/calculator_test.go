package fiscal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func line(itemCode, itemName, qty, price, discount, taxType string) LineInput {
	return LineInput{
		ItemCode:           itemCode,
		ItemName:           itemName,
		Quantity:           json.Number(qty),
		UnitPriceInclusive: json.Number(price),
		DiscountRate:       json.Number(discount),
		TaxType:            taxType,
	}
}

func cents(t *testing.T, s string) Amount {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	c, err := toCents(d)
	if err != nil {
		t.Fatalf("toCents(%q): %v", s, err)
	}
	return c
}

func TestCalculateSpecExample(t *testing.T) {
	got, err := Calculate([]LineInput{line("ITEM1", "Widget", "1", "11600", "0", "B")})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	want := LineBreakdown{
		ItemCode:       "ITEM1",
		ItemName:       "Widget",
		TaxType:        "B",
		GrossAmount:    cents(t, "11600.00"),
		DiscountAmount: 0,
		SupplyAmount:   cents(t, "11600.00"),
		TaxableBase:    cents(t, "10000.00"),
		VAT:            cents(t, "1600.00"),
	}
	if got.Lines[0] != want {
		t.Errorf("line mismatch:\n got = %+v\nwant = %+v", got.Lines[0], want)
	}
	if got.TotalPayable != cents(t, "11600.00") {
		t.Errorf("total_payable = %s, want 11600.00", got.TotalPayable)
	}
	if got.TotalVAT != cents(t, "1600.00") {
		t.Errorf("total_vat = %s, want 1600.00", got.TotalVAT)
	}
}

func TestCalculateTaxTypes(t *testing.T) {
	cases := []struct {
		name      string
		taxType   string
		price     string
		wantBase  string
		wantVAT   string
	}{
		{"standard16", "B", "11600", "10000.00", "1600.00"},
		{"eight", "E", "1080", "1000.00", "80.00"},
		{"exempt", "A", "500", "500.00", "0.00"},
		{"zeroRated", "C", "300", "300.00", "0.00"},
		{"nonVat", "D", "75", "75.00", "0.00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Calculate([]LineInput{line("I", "x", "1", tc.price, "0", tc.taxType)})
			if err != nil {
				t.Fatalf("Calculate: %v", err)
			}
			if got.Lines[0].TaxableBase != cents(t, tc.wantBase) {
				t.Errorf("taxable_base = %s, want %s", got.Lines[0].TaxableBase, tc.wantBase)
			}
			if got.Lines[0].VAT != cents(t, tc.wantVAT) {
				t.Errorf("vat = %s, want %s", got.Lines[0].VAT, tc.wantVAT)
			}
			if got.Lines[0].TaxableBase+got.Lines[0].VAT != got.Lines[0].SupplyAmount {
				t.Errorf("base+vat != supply")
			}
		})
	}
}

func TestCalculateDiscount(t *testing.T) {
	got, err := Calculate([]LineInput{line("I", "x", "100", "0.03", "33.33", "B")})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	// gross = 100 * 0.03 = 3.00; discount = 3.00 * 0.3333 = 0.9999 -> 1.00 (half-up)
	if got.Lines[0].GrossAmount != cents(t, "3.00") {
		t.Errorf("gross = %s, want 3.00", got.Lines[0].GrossAmount)
	}
	if got.Lines[0].DiscountAmount != cents(t, "1.00") {
		t.Errorf("discount = %s, want 1.00", got.Lines[0].DiscountAmount)
	}
	if got.Lines[0].SupplyAmount != cents(t, "2.00") {
		t.Errorf("supply = %s, want 2.00", got.Lines[0].SupplyAmount)
	}
	// base = 2.00 / 1.16 = 1.724137... -> 1.72; vat = 0.28
	if got.Lines[0].TaxableBase != cents(t, "1.72") {
		t.Errorf("taxable_base = %s, want 1.72", got.Lines[0].TaxableBase)
	}
	if got.Lines[0].VAT != cents(t, "0.28") {
		t.Errorf("vat = %s, want 0.28", got.Lines[0].VAT)
	}
}

func TestCalculateDiscountHundredPercent(t *testing.T) {
	got, err := Calculate([]LineInput{line("I", "x", "1", "100", "100", "B")})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got.Lines[0].SupplyAmount != 0 || got.Lines[0].TaxableBase != 0 || got.Lines[0].VAT != 0 {
		t.Errorf("expected all zero, got %+v", got.Lines[0])
	}
}

func TestCalculateExactDecimalsNoFloatDrift(t *testing.T) {
	// 3 * 0.1 must be exactly 0.30, not 0.30000000000000004.
	got, err := Calculate([]LineInput{line("I", "x", "3", "0.1", "0", "B")})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got.Lines[0].GrossAmount != cents(t, "0.30") {
		t.Errorf("gross = %s, want 0.30", got.Lines[0].GrossAmount)
	}
}

func TestCalculateRoundingHalfUpGross(t *testing.T) {
	// 1 * 0.005 = 0.005 -> 0.01 half-up.
	got, err := Calculate([]LineInput{line("I", "x", "1", "0.005", "0", "B")})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got.Lines[0].GrossAmount != cents(t, "0.01") {
		t.Errorf("gross = %s, want 0.01", got.Lines[0].GrossAmount)
	}
}

func TestCalculateMixedTypesTotals(t *testing.T) {
	got, err := Calculate([]LineInput{
		line("B1", "item b", "1", "11600", "0", "B"),
		line("A1", "item a", "1", "500", "0", "A"),
	})
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	if got.TotalGrossAmount != cents(t, "12100.00") {
		t.Errorf("total_gross = %s, want 12100.00", got.TotalGrossAmount)
	}
	if got.TotalSupplyAmount != cents(t, "12100.00") {
		t.Errorf("total_supply = %s, want 12100.00", got.TotalSupplyAmount)
	}
	if got.TotalTaxableBase != cents(t, "10500.00") {
		t.Errorf("total_taxable_base = %s, want 10500.00", got.TotalTaxableBase)
	}
	if got.TotalVAT != cents(t, "1600.00") {
		t.Errorf("total_vat = %s, want 1600.00", got.TotalVAT)
	}
	if got.TotalPayable != cents(t, "12100.00") {
		t.Errorf("total_payable = %s, want 12100.00", got.TotalPayable)
	}
	if got.TaxableByType["B"] != cents(t, "10000.00") {
		t.Errorf("B taxable = %s", got.TaxableByType["B"])
	}
	if got.VATByType["B"] != cents(t, "1600.00") {
		t.Errorf("B vat = %s", got.VATByType["B"])
	}
	if got.TaxableByType["A"] != cents(t, "500.00") {
		t.Errorf("A taxable = %s", got.TaxableByType["A"])
	}
	if got.VATByType["A"] != 0 {
		t.Errorf("A vat = %s, want 0", got.VATByType["A"])
	}
}

func TestCalculateInvariants(t *testing.T) {
	items := []LineInput{
		line("1", "a", "1.5", "99.99", "10", "B"),
		line("2", "b", "2", "0.03", "33.33", "E"),
		line("3", "c", "7", "1.2345", "0", "A"),
		line("4", "d", "0.25", "1000", "5", "C"),
	}
	got, err := Calculate(items)
	if err != nil {
		t.Fatalf("Calculate: %v", err)
	}
	for _, l := range got.Lines {
		if l.TaxableBase+l.VAT != l.SupplyAmount {
			t.Errorf("line %s: base+vat != supply", l.ItemCode)
		}
		if l.GrossAmount-l.DiscountAmount != l.SupplyAmount {
			t.Errorf("line %s: gross-discount != supply", l.ItemCode)
		}
		if l.VAT < 0 || l.TaxableBase < 0 {
			t.Errorf("line %s: negative component", l.ItemCode)
		}
	}
	if got.TotalTaxableBase+got.TotalVAT != got.TotalSupplyAmount {
		t.Errorf("totals: base+vat != supply")
	}
	if got.TotalGrossAmount-got.TotalDiscountAmount != got.TotalSupplyAmount {
		t.Errorf("totals: gross-discount != supply")
	}
	if got.TotalPayable != got.TotalSupplyAmount {
		t.Errorf("total_payable != total_supply")
	}
}

func TestCalculateValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		items []LineInput
	}{
		{"empty items", nil},
		{"zero quantity", []LineInput{line("I", "x", "0", "100", "0", "B")}},
		{"negative quantity", []LineInput{line("I", "x", "-1", "100", "0", "B")}},
		{"negative price", []LineInput{line("I", "x", "1", "-5", "0", "B")}},
		{"discount over 100", []LineInput{line("I", "x", "1", "100", "101", "B")}},
		{"negative discount", []LineInput{line("I", "x", "1", "100", "-1", "B")}},
		{"invalid tax type", []LineInput{line("I", "x", "1", "100", "0", "Z")}},
		{"empty item code", []LineInput{line("", "x", "1", "100", "0", "B")}},
		{"non-numeric quantity", []LineInput{line("I", "x", "abc", "100", "0", "B")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Calculate(tc.items); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}

func TestAmountJSONMarshalsAsNumber(t *testing.T) {
	s := Summary{TotalPayable: cents(t, "11600.00"), TotalVAT: cents(t, "1600.00")}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	text := string(b)
	if !strings.Contains(text, `"total_payable":11600.00`) {
		t.Errorf("expected 11600.00 JSON number, got: %s", text)
	}
	if !strings.Contains(text, `"total_vat":1600.00`) {
		t.Errorf("expected 1600.00 JSON number, got: %s", text)
	}
}

func TestAmountUnmarshalJSONRoundTrip(t *testing.T) {
	var amt Amount
	if err := json.Unmarshal([]byte(`"11600.00"`), &amt); err != nil {
		t.Fatalf("unmarshal quoted: %v", err)
	}
	if amt != cents(t, "11600.00") {
		t.Errorf("got %s, want 11600.00", amt)
	}
	if err := json.Unmarshal([]byte(`11600.00`), &amt); err != nil {
		t.Fatalf("unmarshal number: %v", err)
	}
	if amt != cents(t, "11600.00") {
		t.Errorf("got %s, want 11600.00", amt)
	}
	if err := json.Unmarshal([]byte(`12.345`), &amt); err != nil {
		t.Fatalf("unmarshal 3dp: %v", err)
	}
	if amt != cents(t, "12.35") {
		t.Errorf("got %s, want 12.35 (half-up)", amt)
	}
}
