// Package rmb renders decimal amounts as Chinese RMB uppercase strings.
package rmb

import (
	"strings"

	"github.com/shopspring/decimal"
)

var (
	cnDigits   = [10]string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
	cnUnits    = [4]string{"", "拾", "佰", "仟"}
	cnBigUnits = [4]string{"", "万", "亿", "万亿"}
	cnPowers   = [4]int64{1000, 100, 10, 1}
)

// AmountCN renders d as RMB uppercase, e.g. 1234.50 -> 壹仟贰佰叁拾肆元伍角.
func AmountCN(d decimal.Decimal) string {
	d = d.Round(2)
	negative := d.IsNegative()
	if negative {
		d = d.Abs()
	}
	intPart := d.IntPart()
	fraction := d.Sub(decimal.NewFromInt(intPart)).Mul(decimal.NewFromInt(100)).IntPart()
	cents := int(fraction)
	jiao := cents / 10
	fen := cents % 10

	var out string
	switch {
	case cents == 0:
		if intPart == 0 {
			out = "零元整"
		} else {
			out = cnInteger(intPart) + "元整"
		}
	case intPart > 0:
		out = cnInteger(intPart) + "元"
		if jiao == 0 {
			out += "零" + cnDigits[fen] + "分"
		} else {
			out += cnDigits[jiao] + "角"
			if fen > 0 {
				out += cnDigits[fen] + "分"
			} else {
				out += "整"
			}
		}
	default: // integer part is zero
		if jiao > 0 {
			out = cnDigits[jiao] + "角"
			if fen > 0 {
				out += cnDigits[fen] + "分"
			} else {
				out += "整"
			}
		} else {
			out = cnDigits[fen] + "分"
		}
	}
	if negative && out != "零元整" {
		out = "负" + out
	}
	return out
}

// cnInteger converts a non-negative integer into Chinese numerals with 万/亿
// section units. Consecutive zero sections collapse into one 零.
func cnInteger(n int64) string {
	if n == 0 {
		return "零"
	}
	var groups []int64
	for n > 0 {
		groups = append(groups, n%10000)
		n /= 10000
	}
	var b strings.Builder
	needZero := false
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g == 0 {
			if b.Len() > 0 {
				needZero = true
			}
			continue
		}
		if b.Len() > 0 && (needZero || g < 1000) {
			if !strings.HasSuffix(b.String(), "零") {
				b.WriteString("零")
			}
		}
		b.WriteString(cnFour(g))
		if i < len(cnBigUnits) {
			b.WriteString(cnBigUnits[i])
		}
		needZero = false
	}
	return b.String()
}

// cnFour converts one 0-9999 group. Internal zeros collapse to a single 零 and
// trailing zeros are dropped.
func cnFour(n int64) string {
	var b strings.Builder
	zeroPending := false
	for i := 0; i < 4; i++ {
		digit := (n / cnPowers[i]) % 10
		if digit == 0 {
			if b.Len() > 0 {
				zeroPending = true
			}
			continue
		}
		if zeroPending {
			b.WriteString("零")
			zeroPending = false
		}
		b.WriteString(cnDigits[digit])
		b.WriteString(cnUnits[3-i])
	}
	return b.String()
}
