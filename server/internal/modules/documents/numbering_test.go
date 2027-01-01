package documents

import (
	"testing"
	"time"
)

func TestNumberRuleNormalizeAndFormat(t *testing.T) {
	d := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		rule       NumberRule
		wantPeriod string
		want       string
	}{
		{NumberRule{Prefix: "ht", DateFormat: "yyyyMM", Width: 4, Reset: "MONTH"}, "2027-01", "HT202701-0001"},
		{NumberRule{Prefix: "SO", DateFormat: "yyyyMMdd", Width: 4, Reset: "YEAR"}, "2027", "SO20270105-0001"},
		{NumberRule{Prefix: "SH", DateFormat: "yyyyMM", Width: 3}, "2027-01", "SH202701-001"},
		{NumberRule{DateFormat: "yyyyMMdd", Width: 5}, "2027-01", "20270105-00001"},
		{NumberRule{Prefix: "X", Width: 2, Reset: "NEVER"}, "ALL", "X-01"},
	}
	for _, c := range cases {
		rule, err := normalizeNumberRule(c.rule)
		if err != nil {
			t.Fatalf("normalize %+v: %v", c.rule, err)
		}
		if got := rule.PeriodKey(d); got != c.wantPeriod {
			t.Errorf("PeriodKey(%+v) = %q, want %q", rule, got, c.wantPeriod)
		}
		if got := rule.FormatNumber(d, 1); got != c.want {
			t.Errorf("FormatNumber(%+v) = %q, want %q", rule, got, c.want)
		}
	}
}

func TestNumberRuleRejectsInvalid(t *testing.T) {
	bad := []NumberRule{
		{Prefix: "abc$", DateFormat: "yyyy", Width: 4},
		{Prefix: "A", DateFormat: "yyyy/MM", Width: 4},
		{Prefix: "A", DateFormat: "yyyy", Width: 0 + 99},
		{Prefix: "A", DateFormat: "yyyy", Width: 4, Reset: "WEEK"},
	}
	for _, r := range bad {
		if _, err := normalizeNumberRule(r); err == nil {
			t.Errorf("expected error for %+v", r)
		}
	}
}
