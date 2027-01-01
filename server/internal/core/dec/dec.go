// Package dec holds decimal helpers. All monetary and quantity arithmetic uses
// shopspring/decimal; floats are never used for business values.
package dec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/shopspring/decimal"
)

const (
	ScaleQty    int32 = 4
	ScalePrice  int32 = 4
	ScaleAmount int32 = 2
)

// Parse parses a decimal string (trims whitespace).
func Parse(s string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(strings.TrimSpace(s))
	if err != nil {
		return decimal.Zero, fmt.Errorf("无效的数值 %q", s)
	}
	return d, nil
}

// ParseOrZero parses and returns zero on invalid input.
func ParseOrZero(s string) decimal.Decimal {
	d, err := Parse(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

// Round rounds d to scale places, half away from zero (四舍五入).
func Round(d decimal.Decimal, scale int32) decimal.Decimal {
	return d.Round(scale)
}

// Amount computes round(quantity × unit_price, 2).
func Amount(qty, price decimal.Decimal) decimal.Decimal {
	return Round(qty.Mul(price), ScaleAmount)
}

// Format renders d with a fixed number of decimals.
func Format(d decimal.Decimal, scale int32) string {
	return d.StringFixed(scale)
}

// FormatTrim renders d without trailing zeros.
func FormatTrim(d decimal.Decimal) string {
	return d.String()
}

// D is a JSON/huma-friendly decimal: it accepts either a JSON string or number
// on input and always serializes as a trimmed decimal string.
type D struct {
	decimal.Decimal
}

// NewD wraps a decimal.
func NewD(d decimal.Decimal) D { return D{Decimal: d} }

// ParseD parses a string into D.
func ParseD(s string) (D, error) {
	d, err := Parse(s)
	if err != nil {
		return D{}, err
	}
	return D{Decimal: d}, nil
}

// IsZero reports whether the value is zero (zero value D counts as zero).
func (d D) IsZero() bool { return d.Decimal.IsZero() }

// MarshalJSON writes a quoted decimal string.
func (d D) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Decimal.String())
}

// UnmarshalJSON accepts a quoted string, a bare number, or null.
func (d *D) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` || s == "" {
		d.Decimal = decimal.Zero
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	}
	parsed, err := Parse(s)
	if err != nil {
		return err
	}
	d.Decimal = parsed
	return nil
}

// Schema implements huma.SchemaProvider.
func (D) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Description: "十进制数值字符串"}
}

// Plain is a convenience to convert a D into a plain decimal.
func (d D) Plain() decimal.Decimal { return d.Decimal }
