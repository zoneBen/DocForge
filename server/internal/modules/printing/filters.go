package printing

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"docforge/server/internal/core/dec"
	"docforge/server/internal/core/rmb"
)

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case []map[string]any:
		return len(t) == 0
	}
	return false
}

func toDecimal(v any) (decimal.Decimal, bool) {
	switch t := v.(type) {
	case decimal.Decimal:
		return t, true
	case dec.D:
		return t.Decimal, true
	case *decimal.Decimal:
		if t == nil {
			return decimal.Zero, false
		}
		return *t, true
	case string:
		d, err := decimal.NewFromString(strings.TrimSpace(t))
		return d, err == nil
	case int:
		return decimal.NewFromInt(int64(t)), true
	case int64:
		return decimal.NewFromInt(t), true
	case int32:
		return decimal.NewFromInt(int64(t)), true
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return decimal.Zero, false
		}
		return decimal.NewFromFloat(t), true
	case json.Number:
		d, err := decimal.NewFromString(t.String())
		return d, err == nil
	}
	return decimal.Zero, false
}

func toText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case decimal.Decimal:
		return t.String()
	case dec.D:
		return t.String()
	case time.Time:
		return t.Format("2006-01-02")
	case bool:
		if t {
			return "true"
		}
		return "false"
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

// FormatMoney formats a decimal with thousands separators and fixed decimals.
func FormatMoney(d decimal.Decimal, scale int32) string {
	rounded := d.Round(scale)
	neg := rounded.IsNegative()
	s := rounded.Abs().StringFixed(scale)
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	n := len(intPart)
	for i, ch := range intPart {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	if neg && !rounded.IsZero() {
		out = "-" + out
	}
	return out
}

// FormatDateValue renders a date as yyyy-MM-dd.
func FormatDateValue(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format("2006-01-02")
	case string:
		s := strings.TrimSpace(t)
		if len(s) >= 10 {
			if _, err := time.Parse("2006-01-02", s[:10]); err == nil {
				return s[:10]
			}
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed.Format("2006-01-02")
			}
		}
		return s
	}
	return toText(v)
}

// FormatDateTimeValue renders a datetime as yyyy-MM-dd HH:mm.
func FormatDateTimeValue(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format("2006-01-02 15:04")
	case string:
		s := strings.TrimSpace(t)
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed.Format("2006-01-02 15:04")
			}
		}
		return s
	}
	return toText(v)
}

// applyFilters runs the whitelisted filter chain on a value.
func applyFilters(v any, filters []filterCall) string {
	cur := v
	for _, f := range filters {
		switch f.Name {
		case "money":
			if d, ok := toDecimal(cur); ok {
				cur = FormatMoney(d, 2)
			} else {
				cur = ""
			}
		case "amount_cn":
			if d, ok := toDecimal(cur); ok {
				cur = rmb.AmountCN(d)
			} else {
				cur = ""
			}
		case "date":
			cur = FormatDateValue(cur)
		case "datetime":
			cur = FormatDateTimeValue(cur)
		case "upper":
			cur = strings.ToUpper(toText(cur))
		case "default":
			if isEmptyValue(cur) {
				cur = f.Arg
			}
		case "qr", "barcode":
			cur = toText(cur)
		}
	}
	return toText(cur)
}

// evalText renders template text with variables to escaped HTML. Missing
// variables render as empty strings and are reported in warnings.
func evalText(content string, data map[string]any) (string, []string) {
	if !strings.Contains(content, "{{") {
		return html.EscapeString(content), nil
	}
	segs, err := splitText(content)
	if err != nil {
		return html.EscapeString(content), nil
	}
	var b strings.Builder
	var warnings []string
	for _, seg := range segs {
		if seg.Expr == nil {
			b.WriteString(html.EscapeString(seg.Literal))
			continue
		}
		v, ok := resolvePath(data, seg.Expr.Path)
		if (!ok || v == nil) && !hasFilter(seg.Expr, "default") {
			if !containsWarning(warnings, seg.Expr.Path) {
				warnings = append(warnings, seg.Expr.Path)
			}
			b.WriteString("")
			continue
		}
		b.WriteString(html.EscapeString(applyFilters(v, seg.Expr.Filters)))
	}
	return b.String(), warnings
}

// evalPlainText renders template text without HTML escaping (barcodes, conditions).
func evalPlainText(content string, data map[string]any) string {
	if !strings.Contains(content, "{{") {
		return content
	}
	segs, err := splitText(content)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, seg := range segs {
		if seg.Expr == nil {
			b.WriteString(seg.Literal)
			continue
		}
		v, ok := resolvePath(data, seg.Expr.Path)
		if !ok && !hasFilter(seg.Expr, "default") {
			continue
		}
		b.WriteString(applyFilters(v, seg.Expr.Filters))
	}
	return b.String()
}

func containsWarning(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// evalCondition evaluates a whitelisted condition against the render data.
func evalCondition(cond string, data map[string]any) bool {
	path, op, value, err := parseCondition(cond)
	if err != nil {
		return false
	}
	v, ok := resolvePath(data, path)
	if op == "empty" {
		return !ok || isEmptyValue(v)
	}
	if op == "exists" {
		return ok && !isEmptyValue(v)
	}
	if !ok {
		return false
	}
	switch op {
	case "==", "!=":
		eq := compareEqual(v, value)
		if op == "!=" {
			return !eq
		}
		return eq
	case ">", ">=", "<", "<=":
		left, ok1 := toDecimal(v)
		right, ok2 := toDecimal(value)
		if !ok1 || !ok2 {
			return false
		}
		cmp := left.Cmp(right)
		switch op {
		case ">":
			return cmp > 0
		case ">=":
			return cmp >= 0
		case "<":
			return cmp < 0
		case "<=":
			return cmp <= 0
		}
	}
	return false
}

func compareEqual(v any, want string) bool {
	if d, ok := toDecimal(v); ok {
		if w, ok2 := toDecimal(want); ok2 {
			return d.Equal(w)
		}
	}
	return strings.TrimSpace(toText(v)) == strings.TrimSpace(want)
}

func isNumericString(s string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return err == nil
}

// formatCellValue formats a table cell value with a column format.
func formatCellValue(v any, format string) string {
	switch format {
	case "money":
		if d, ok := toDecimal(v); ok {
			return FormatMoney(d, 2)
		}
		return toText(v)
	case "amount_cn":
		if d, ok := toDecimal(v); ok {
			return rmb.AmountCN(d)
		}
		return toText(v)
	case "date":
		return FormatDateValue(v)
	case "datetime":
		return FormatDateTimeValue(v)
	case "upper":
		return strings.ToUpper(toText(v))
	default:
		return toText(v)
	}
}
