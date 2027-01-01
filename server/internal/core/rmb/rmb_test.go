package rmb

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestAmountCN(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"0", "零元整"},
		{"0.01", "壹分"},
		{"0.10", "壹角整"},
		{"0.15", "壹角伍分"},
		{"1.00", "壹元整"},
		{"10", "壹拾元整"},
		{"100.5", "壹佰元伍角整"},
		{"1234.5", "壹仟贰佰叁拾肆元伍角整"},
		{"1001", "壹仟零壹元整"},
		{"10001", "壹万零壹元整"},
		{"100000001", "壹亿零壹元整"},
		{"10000000000", "壹佰亿元整"},
		{"123456789.12", "壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖元壹角贰分"},
		{"-123.45", "负壹佰贰拾叁元肆角伍分"},
		{"-0.05", "负伍分"},
		{"0.004", "零元整"},
		{"0.999", "壹元整"},
	}
	for _, c := range cases {
		d, err := decimal.NewFromString(c.in)
		if err != nil {
			t.Fatalf("parse %s: %v", c.in, err)
		}
		if got := AmountCN(d); got != c.want {
			t.Errorf("AmountCN(%s) = %q, want %q", c.in, got, c.want)
		}
	}
}
