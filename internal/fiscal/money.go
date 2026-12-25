package fiscal

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// Amount is money stored as integer cents to avoid float64 drift. It marshals
// as a JSON number with two decimal places.
type Amount int64

const centsPerUnit int64 = 100

// formatCents renders integer cents as a plain decimal string with two places.
func formatCents(c int64) string {
	sign := ""
	if c < 0 {
		sign = "-"
		c = -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/centsPerUnit, c%centsPerUnit)
}

// String renders the amount in major units (e.g. "11600.00").
func (a Amount) String() string { return formatCents(int64(a)) }

// MarshalJSON emits a JSON number (not a string) with exactly two decimals.
func (a Amount) MarshalJSON() ([]byte, error) {
	return []byte(formatCents(int64(a))), nil
}

// UnmarshalJSON accepts a JSON number or quoted string and stores integer cents.
func (a *Amount) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	d, err := decimal.NewFromString(s)
	if err != nil {
		return fmt.Errorf("invalid amount %q", string(data))
	}
	cents, err := toCents(d)
	if err != nil {
		return err
	}
	*a = cents
	return nil
}

// toCents rounds d to two decimal places using half-up and returns integer cents.
func toCents(d decimal.Decimal) (Amount, error) {
	rounded := d.Round(2)
	cents := rounded.Mul(decimal.NewFromInt(centsPerUnit))
	if !cents.IsInteger() {
		return 0, fmt.Errorf("amount %q does not fit cents", d.String())
	}
	return Amount(cents.IntPart()), nil
}

// parseDecimal converts a json.Number to a decimal.Decimal, treating the empty
// string as zero (used for optional fields such as discount_rate).
func parseDecimal(n json.Number) (decimal.Decimal, error) {
	s := n.String()
	if s == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("invalid decimal %q", s)
	}
	return d, nil
}
