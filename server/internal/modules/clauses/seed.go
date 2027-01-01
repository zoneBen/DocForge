package clauses

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
)

type builtinClause struct {
	Code     string
	Category string
	Title    string
	Content  string
	SortNo   int
}

// BuiltinClauseCodes are the immutable codes of seeded clauses.
const (
	BuiltinSalesStandard   = "BUILTIN_SALES_STANDARD"
	BuiltinQuotationNotes  = "BUILTIN_QUOTATION_NOTES"
	BuiltinDeliverySignoff = "BUILTIN_DELIVERY_SIGNOFF"
)

func builtinClauses() []builtinClause {
	return []builtinClause{
		{
			Code:     BuiltinSalesStandard,
			Category: "销售",
			Title:    "销售标准条款",
			SortNo:   10,
			Content: "一、交货与验收：卖方按约定时间交货，买方应在收货后 7 日内完成验收，逾期未提出书面异议视为验收合格。\n" +
				"二、结算方式：买方应于 {{doc.date+30d}} 前付清全部货款；逾期付款的，每逾期一日按未付金额的万分之五支付违约金。\n" +
				"三、质量保证：卖方保证所供货物符合约定规格与质量标准，质保期内非人为损坏的，卖方负责免费更换。\n" +
				"四、不可抗力：因不可抗力导致合同无法履行的，受影响方应及时通知对方并提供证明，双方协商解决。",
		},
		{
			Code:     BuiltinQuotationNotes,
			Category: "报价",
			Title:    "报价说明条款",
			SortNo:   20,
			Content: "一、本报价自 {{doc.date}} 起 30 日内有效，逾期请与 {{company.name}} 重新确认价格。\n" +
				"二、以上报价为含税价，运费另计；具体以双方签订的合同为准。\n" +
				"三、报价产品规格如有变更，以双方书面确认的为准。",
		},
		{
			Code:     BuiltinDeliverySignoff,
			Category: "出库",
			Title:    "出库签收条款",
			SortNo:   30,
			Content: "一、请收货方当面核对商品名称、规格、数量及外观，确认无误后在签收栏签名。\n" +
				"二、签收即视为对商品数量及外观验收合格；如有异议，请于收货当日以书面形式通知 {{company.name}}。\n" +
				"三、本出库单为交付凭证，单号 {{doc.no}}，日期 {{doc.date}}。",
		},
	}
}

// Seed inserts built-in clauses when their codes are missing. Existing rows
// (including user edits to built-in clauses) are never overwritten.
func Seed(ctx context.Context, db *sql.DB, logger *slog.Logger) error {
	if db == nil {
		return nil
	}
	for _, c := range builtinClauses() {
		var id int64
		err := db.QueryRowContext(ctx, `SELECT id FROM doc_clause WHERE code = ?`, c.Code).Scan(&id)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = db.ExecContext(ctx, `
			INSERT INTO doc_clause (code, category, title, content, enabled, sort_no)
			VALUES (?, ?, ?, ?, 1, ?)`, c.Code, c.Category, c.Title, c.Content, c.SortNo)
		if err != nil {
			return err
		}
	}
	if logger != nil {
		logger.Debug("seeded builtin clauses")
	}
	return nil
}
