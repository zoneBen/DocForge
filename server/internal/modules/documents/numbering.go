package documents

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"docforge/server/internal/core/apperr"
)

// Reset periods.
const (
	ResetNever = "NEVER"
	ResetYear  = "YEAR"
	ResetMonth = "MONTH"
)

var numberPrefixRE = regexp.MustCompile(`^[A-Z0-9_-]{0,16}$`)

// normalizeNumberRule applies defaults and validates a rule.
func normalizeNumberRule(r NumberRule) (NumberRule, error) {
	r.Prefix = strings.ToUpper(strings.TrimSpace(r.Prefix))
	if !numberPrefixRE.MatchString(r.Prefix) {
		return r, apperr.ValidationField("number_rule.prefix", "单号前缀只能包含大写字母、数字、下划线和短横线，最多 16 位")
	}
	r.DateFormat = strings.TrimSpace(r.DateFormat)
	if err := validateDateFormat(r.DateFormat); err != nil {
		return r, apperr.ValidationField("number_rule.date_format", "日期格式仅支持 yyyy、yy、MM、dd 的组合")
	}
	if r.Width == 0 {
		r.Width = 4
	}
	if r.Width < 1 || r.Width > 10 {
		return r, apperr.ValidationField("number_rule.width", "流水位数须在 1 到 10 之间")
	}
	r.Reset = strings.ToUpper(strings.TrimSpace(r.Reset))
	if r.Reset == "" {
		switch {
		case strings.Contains(r.DateFormat, "MM"):
			r.Reset = ResetMonth
		case strings.Contains(r.DateFormat, "yyyy") || strings.Contains(r.DateFormat, "yy"):
			r.Reset = ResetYear
		default:
			r.Reset = ResetNever
		}
	}
	switch r.Reset {
	case ResetNever, ResetYear, ResetMonth:
	default:
		return r, apperr.ValidationField("number_rule.reset", "重置周期仅支持 NEVER / YEAR / MONTH")
	}
	return r, nil
}

func validateDateFormat(f string) error {
	if len(f) > 32 {
		return fmt.Errorf("too long")
	}
	for i := 0; i < len(f); {
		switch {
		case strings.HasPrefix(f[i:], "yyyy"):
			i += 4
		case strings.HasPrefix(f[i:], "yy"):
			i += 2
		case strings.HasPrefix(f[i:], "MM"):
			i += 2
		case strings.HasPrefix(f[i:], "dd"):
			i += 2
		default:
			return fmt.Errorf("invalid token at %d", i)
		}
	}
	return nil
}

// PeriodKey returns the sequence bucket key for a date.
func (r NumberRule) PeriodKey(docDate time.Time) string {
	switch r.Reset {
	case ResetYear:
		return docDate.Format("2006")
	case ResetMonth:
		return docDate.Format("2006-01")
	default:
		return "ALL"
	}
}

// DatePart renders the date_format tokens for docDate.
func (r NumberRule) DatePart(docDate time.Time) string {
	if r.DateFormat == "" {
		return ""
	}
	out := r.DateFormat
	out = strings.ReplaceAll(out, "yyyy", docDate.Format("2006"))
	out = strings.ReplaceAll(out, "yy", docDate.Format("06"))
	out = strings.ReplaceAll(out, "MM", docDate.Format("01"))
	out = strings.ReplaceAll(out, "dd", docDate.Format("02"))
	return out
}

// FormatNumber builds the final document number from the rule and sequence.
func (r NumberRule) FormatNumber(docDate time.Time, seq int) string {
	seqPart := fmt.Sprintf("%0*d", r.Width, seq)
	head := r.Prefix + r.DatePart(docDate)
	if head == "" {
		return seqPart
	}
	return head + "-" + seqPart
}

// PreviewNumber renders a sample number with sequence 1.
func (r NumberRule) PreviewNumber(docDate time.Time) string {
	return r.FormatNumber(docDate, 1)
}
