package clauses

import (
	"testing"
	"time"
)

func TestExpandPlaceholders(t *testing.T) {
	docDate := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	vars := PlaceholderVars{
		DocNo:       "HT202701-0001",
		DocTitle:    "销售合同",
		PartnerName: "某某科技",
		CompanyName: "单据坊科技",
		DocDate:     docDate,
		Today:       time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
	}
	cases := []struct{ in, want string }{
		{"单号 {{doc.no}}", "单号 HT202701-0001"},
		{"日期 {{doc.date}}", "日期 2027-01-31"},
		{"月末 {{doc.date+1m}}", "月末 2027-02-28"},
		{"加7天 {{doc.date+7d}}", "加7天 2027-02-07"},
		{"减2天 {{doc.date-2d}}", "减2天 2027-01-29"},
		{"加1年 {{doc.date+1y}}", "加1年 2028-01-31"},
		{"标题 {{doc.title}}，客户 {{partner.name}}", "标题 销售合同，客户 某某科技"},
		{"公司 {{company.name}}", "公司 单据坊科技"},
		{"今天 {{today}} {{today+7d}}", "今天 2027-03-01 2027-03-08"},
		{"未知 {{unknown.var}} 保留", "未知 {{unknown.var}} 保留"},
		{"无占位符", "无占位符"},
	}
	for _, c := range cases {
		if got := ExpandPlaceholders(c.in, vars); got != c.want {
			t.Errorf("ExpandPlaceholders(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAddMonthsClampedLeapYear(t *testing.T) {
	// 2028 is a leap year: Jan 31 + 1 month -> Feb 29.
	d := time.Date(2028, 1, 31, 0, 0, 0, 0, time.UTC)
	if got := AddMonthsClamped(d, 1).Format("2006-01-02"); got != "2028-02-29" {
		t.Fatalf("got %s", got)
	}
	if got := AddMonthsClamped(d, -1).Format("2006-01-02"); got != "2027-12-31" {
		t.Fatalf("got %s", got)
	}
}
