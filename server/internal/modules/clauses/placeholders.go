package clauses

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PlaceholderVars are the values substituted into clause content.
type PlaceholderVars struct {
	DocNo       string
	DocTitle    string
	PartnerName string
	CompanyName string
	DocDate     time.Time
	Today       time.Time
}

var placeholderRE = regexp.MustCompile(`\{\{\s*(doc\.no|doc\.date|doc\.title|partner\.name|company\.name|today)\s*([+-]\s*\d+\s*[dmy])?\s*\}\}`)

// ExpandPlaceholders replaces the whitelisted clause placeholders. Unknown
// placeholders are left untouched. Dates are formatted yyyy-MM-dd.
func ExpandPlaceholders(content string, v PlaceholderVars) string {
	if !strings.Contains(content, "{{") {
		return content
	}
	today := v.Today
	if today.IsZero() {
		today = time.Now()
	}
	return placeholderRE.ReplaceAllStringFunc(content, func(match string) string {
		m := placeholderRE.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		name := m[1]
		offset := m[2]
		switch name {
		case "doc.no":
			return v.DocNo
		case "doc.title":
			return v.DocTitle
		case "partner.name":
			return v.PartnerName
		case "company.name":
			return v.CompanyName
		case "doc.date":
			if v.DocDate.IsZero() {
				return match
			}
			return formatDate(applyOffset(v.DocDate, offset))
		case "today":
			return formatDate(applyOffset(today, offset))
		}
		return match
	})
}

func formatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func applyOffset(t time.Time, offset string) time.Time {
	offset = strings.ReplaceAll(strings.ReplaceAll(offset, " ", ""), "\t", "")
	if len(offset) < 3 {
		return t
	}
	sign := 1
	switch offset[0] {
	case '+':
		sign = 1
	case '-':
		sign = -1
	default:
		return t
	}
	unit := offset[len(offset)-1]
	n, err := strconv.Atoi(offset[1 : len(offset)-1])
	if err != nil {
		return t
	}
	n *= sign
	switch unit {
	case 'd':
		return t.AddDate(0, 0, n)
	case 'm':
		return AddMonthsClamped(t, n)
	case 'y':
		return AddMonthsClamped(t, n*12)
	default:
		return t
	}
}

// AddMonthsClamped adds months to t, clamping the day to the last day of the
// target month (1/31 + 1m -> 2/28 or 2/29).
func AddMonthsClamped(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	total := int(month) - 1 + months
	newYear := year + floorDiv(total, 12)
	newMonth := total - floorDiv(total, 12)*12 + 1
	last := daysInMonth(newYear, time.Month(newMonth))
	if day > last {
		day = last
	}
	return time.Date(newYear, time.Month(newMonth), day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
