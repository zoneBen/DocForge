package printing

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"docforge/server/internal/core/clock"
)

// Builtin template codes (immutable).
const (
	BuiltinSalesContract   = "BUILTIN_SALES_CONTRACT"
	BuiltinSalesOrder      = "BUILTIN_SALES_ORDER"
	BuiltinDeliveryNote    = "BUILTIN_DELIVERY_NOTE"
	BuiltinDeliveryNote241 = "BUILTIN_DELIVERY_NOTE_241X140"
	BuiltinQuotation       = "BUILTIN_QUOTATION"
)

type builtinTemplate struct {
	Code        string
	Name        string
	DocTypeCode string
	Model       func() TemplateModel
}

// ---- block helpers ----

func tb(content string, fs float64, bold bool, align string) Block {
	b := Block{Type: "text", Content: content}
	if fs > 0 || bold || align != "" {
		b.Style = &TextStyle{FontSize: fs, Bold: bold, Align: align}
	}
	return b
}

func spacer(h float64) Block { return Block{Type: "spacer", Height: h} }

func hdivider() Block { return Block{Type: "divider", Thickness: 1, Color: "#1f2328"} }

func colOf(width string, blocks ...Block) Column { return Column{Width: width, Blocks: blocks} }

func rowOf(cols ...Column) Block { return Block{Type: "row", Columns: cols} }

func pageNumberFooter() Block {
	return Block{Type: "footer", Blocks: []Block{{Type: "page_number", Format: "第 {{page.current}} / {{page.total}} 页"}}}
}

func linesTable(columns []Column) Block {
	return Block{Type: "table", Source: "document.lines", HeaderRepeat: true, Columns: columns}
}

func a4LineColumns() []Column {
	return []Column{
		{Field: "line_no", Title: "序号", Width: "6%", Align: "center"},
		{Field: "product_name", Title: "商品名称", Width: "24%"},
		{Field: "spec", Title: "规格", Width: "14%"},
		{Field: "quantity", Title: "数量", Width: "9%", Align: "right"},
		{Field: "unit_name", Title: "单位", Width: "7%", Align: "center"},
		{Field: "unit_price", Title: "单价", Width: "11%", Align: "right", Format: "money"},
		{Field: "amount", Title: "金额", Width: "13%", Align: "right", Format: "money"},
		{Field: "remark", Title: "备注", Width: "16%"},
	}
}

func totalRowBlock() Block {
	return rowOf(
		colOf("70%", tb("合计金额（大写）：{{document.total_amount | amount_cn}}", 10.5, true, "")),
		colOf("30%", tb("￥{{document.total_amount | money}}", 11, true, "right")),
	)
}

func baseTheme() ThemeSpec {
	return ThemeSpec{
		FontFamily:  DefaultFontFamily,
		FontSize:    10.5,
		LineHeight:  1.5,
		Color:       "#1f2328",
		AccentColor: "#1a5fb4",
	}
}

func a4Page() PageSpec {
	return PageSpec{
		Size:         "A4",
		Orientation:  "PORTRAIT",
		Margin:       Margin{Top: 18, Right: 15, Bottom: 18, Left: 15},
		FooterHeight: 10,
	}
}

func a4Header(companyLine string) Block {
	return Block{Type: "header", Blocks: []Block{
		rowOf(
			colOf("16%", Block{Type: "image", Source: "company.logo", Width: &SizeValue{Num: 18}, Height: 18, Fit: "contain"}),
			colOf("84%",
				tb("{{company.name}}", 15, true, ""),
				tb("地址：{{company.address}}　电话：{{company.phone}}", 9, false, ""),
				tb("税号：{{company.tax_no}}　开户行：{{company.bank_name}} {{company.bank_account}}", 9, false, ""),
			),
		),
		hdivider(),
	}}
}

func a4Model(buildBody func() []Block, layers []TemplateLayer) TemplateModel {
	body := append([]Block{
		tb("{{document.title}}", 18, true, "center"),
		tb("编号：{{document.doc_no}}　　日期：{{document.doc_date | date}}", 10, false, ""),
		spacer(4),
	}, buildBody()...)
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page:          a4Page(),
		Theme:         baseTheme(),
		Blocks: []Block{
			a4Header(""),
			{Type: "body", Blocks: body},
			pageNumberFooter(),
		},
		Layers: layers,
	}
}

// ---- builtin models ----

func contractModel() TemplateModel {
	body := []Block{
		tb("甲方（买方）：{{partner.name}}", 10.5, true, ""),
		tb("联系人：{{partner.contact | default(\"-\")}}　电话：{{partner.phone | default(\"-\")}}　地址：{{partner.address | default(\"-\")}}", 10, false, ""),
		tb("税号：{{partner.tax_no | default(\"-\")}}", 10, false, ""),
		spacer(2),
		tb("乙方（卖方）：{{company.name}}", 10.5, true, ""),
		tb(`交货日期：{{document.custom.delivery_date | default("-")}}　　付款方式：{{document.custom.payment_method | default("-")}}　　有效期至：{{document.custom.valid_until | default("-")}}`, 10, false, ""),
		spacer(4),
		linesTable(a4LineColumns()),
		spacer(2),
		totalRowBlock(),
		tb("合计数量：{{document.total_qty}}", 10, false, ""),
		Block{Type: "conditional", Condition: "document.remark", Then: []Block{tb("备注：{{document.remark}}", 10, false, "")}},
		spacer(6),
		Block{Type: "clauses", Title: "合同条款", Numbered: boolPtr(true), Bullet: "cn", FontSize: 9.5, LineHeight: 1.5},
		spacer(10),
		Block{Type: "signature", Height: 80,
			Left:  &SignatureSlot{Label: "甲方（盖章）："},
			Right: &SignatureSlot{Label: "乙方（盖章）：{{company.name}}"},
		},
	}
	layers := []TemplateLayer{{ID: "seal", Type: "seal", Page: "LAST", X: 145, Y: 228, Width: 42, Opacity: 0.9}}
	return a4Model(func() []Block { return body }, layers)
}

func salesOrderModel() TemplateModel {
	body := []Block{
		tb("客户：{{partner.name}}", 10.5, true, ""),
		tb("联系人：{{partner.contact | default(\"-\")}}　电话：{{partner.phone | default(\"-\")}}　地址：{{partner.address | default(\"-\")}}", 10, false, ""),
		tb(`交货日期：{{document.custom.delivery_date | default("-")}}　　付款方式：{{document.custom.payment_method | default("-")}}`, 10, false, ""),
		spacer(4),
		linesTable(a4LineColumns()),
		spacer(2),
		totalRowBlock(),
		tb("合计数量：{{document.total_qty}}", 10, false, ""),
		Block{Type: "conditional", Condition: "document.remark", Then: []Block{tb("备注：{{document.remark}}", 10, false, "")}},
		spacer(6),
		Block{Type: "clauses", Title: "订单条款", Numbered: boolPtr(true), Bullet: "cn", FontSize: 9.5, LineHeight: 1.5},
		spacer(10),
		Block{Type: "signature", Height: 60,
			Left:  &SignatureSlot{Label: "客户确认（签字/盖章）："},
			Right: &SignatureSlot{Label: "供方（盖章）：{{company.name}}"},
		},
	}
	return a4Model(func() []Block { return body }, nil)
}

func deliveryNoteA4Model() TemplateModel {
	body := []Block{
		tb("收货单位：{{partner.name}}", 10.5, true, ""),
		tb(`收货人：{{document.custom.receiver_name | default("-")}}　联系电话：{{document.custom.receiver_phone | default("-")}}`, 10, false, ""),
		tb(`收货地址：{{document.custom.receiver_address | default("-")}}　客户地址：{{partner.address | default("-")}}`, 10, false, ""),
		spacer(4),
		linesTable(a4LineColumns()),
		spacer(2),
		totalRowBlock(),
		tb("合计数量：{{document.total_qty}}", 10, false, ""),
		Block{Type: "conditional", Condition: "document.remark", Then: []Block{tb("备注：{{document.remark}}", 10, false, "")}},
		spacer(6),
		Block{Type: "clauses", Title: "签收条款", Numbered: boolPtr(true), Bullet: "cn", FontSize: 9.5, LineHeight: 1.5},
		spacer(10),
		Block{Type: "signature", Height: 50,
			Left:  &SignatureSlot{Label: "收货人签收：　　　　　　日期："},
			Right: &SignatureSlot{Label: "发货人（盖章）：{{company.name}}"},
		},
	}
	return a4Model(func() []Block { return body }, nil)
}

func deliveryNote241Model() TemplateModel {
	table := linesTable([]Column{
		{Field: "line_no", Title: "序号", Width: "5%", Align: "center"},
		{Field: "product_name", Title: "商品名称", Width: "22%"},
		{Field: "spec", Title: "规格", Width: "14%"},
		{Field: "unit_name", Title: "单位", Width: "6%", Align: "center"},
		{Field: "quantity", Title: "数量", Width: "9%", Align: "right"},
		{Field: "unit_price", Title: "单价", Width: "11%", Align: "right", Format: "money"},
		{Field: "amount", Title: "金额", Width: "13%", Align: "right", Format: "money"},
		{Field: "remark", Title: "备注", Width: "20%"},
	})
	body := []Block{
		tb("{{company.name}}", 15, true, "center"),
		tb("{{document.title}}", 16, true, "center"),
		rowOf(
			colOf("50%", tb("单号：{{document.doc_no}}", 12, false, "")),
			colOf("50%", tb("日期：{{document.doc_date | date}}", 12, false, "right")),
		),
		tb("收货单位：{{partner.name}}　收货人：{{document.custom.receiver_name}}　电话：{{document.custom.receiver_phone}}", 12, false, ""),
		tb("收货地址：{{document.custom.receiver_address}}", 12, false, ""),
		table,
		rowOf(
			colOf("68%", tb("合计大写：{{document.total_amount | amount_cn}}", 12, true, "")),
			colOf("32%", tb("￥{{document.total_amount | money}}", 12, true, "right")),
		),
		spacer(2),
		Block{Type: "signature", Height: 16,
			Left:  &SignatureSlot{Label: "收货人签收："},
			Right: &SignatureSlot{Label: "发货人：{{user.display_name}}"},
		},
	}
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size: "241X140", Orientation: "PORTRAIT",
			Margin:       Margin{Top: 4, Right: 18, Bottom: 4, Left: 8},
			PrinterType:  PrinterDotMatrix,
			PaperName:    "241*140",
			PrintScale:   1,
			PrintOffsetX: -8,
		},
		Theme: ThemeSpec{
			FontFamily:  `"SimHei", "Microsoft YaHei", sans-serif`,
			FontSize:    12,
			LineHeight:  1.3,
			Color:       "#000000",
			AccentColor: "#000000",
		},
		Blocks: []Block{{Type: "body", Blocks: body}},
	}
}

func quotationModel() TemplateModel {
	body := []Block{
		tb("致：{{partner.name}}", 10.5, true, ""),
		tb("联系人：{{partner.contact | default(\"-\")}}　电话：{{partner.phone | default(\"-\")}}　地址：{{partner.address | default(\"-\")}}", 10, false, ""),
		tb(`报价有效期至：{{document.custom.valid_until | default("-")}}`, 10, false, ""),
		spacer(4),
		linesTable(a4LineColumns()),
		spacer(2),
		totalRowBlock(),
		tb("合计数量：{{document.total_qty}}", 10, false, ""),
		Block{Type: "conditional", Condition: "document.remark", Then: []Block{tb("备注：{{document.remark}}", 10, false, "")}},
		spacer(6),
		Block{Type: "clauses", Title: "报价说明", Numbered: boolPtr(true), Bullet: "cn", FontSize: 9.5, LineHeight: 1.5},
		spacer(10),
		Block{Type: "signature", Height: 50,
			Left:  &SignatureSlot{Label: "报价人：{{user.display_name}}"},
			Right: &SignatureSlot{Label: "{{company.name}}（盖章）"},
		},
	}
	return a4Model(func() []Block { return body }, nil)
}

func boolPtr(b bool) *bool { return &b }

func builtinTemplates() []builtinTemplate {
	return []builtinTemplate{
		{Code: BuiltinSalesContract, Name: "销售合同（A4）", DocTypeCode: "SALES_CONTRACT", Model: contractModel},
		{Code: BuiltinSalesOrder, Name: "销售订单（A4）", DocTypeCode: "SALES_ORDER", Model: salesOrderModel},
		{Code: BuiltinDeliveryNote, Name: "出库单（A4）", DocTypeCode: "DELIVERY_NOTE", Model: deliveryNoteA4Model},
		{Code: BuiltinDeliveryNote241, Name: "出库单（241×140 针式）", DocTypeCode: "DELIVERY_NOTE", Model: deliveryNote241Model},
		{Code: BuiltinQuotation, Name: "报价单（A4）", DocTypeCode: "QUOTATION", Model: quotationModel},
	}
}

// Seed inserts builtin templates. Existing untouched builtins (current_version = 1)
// are refreshed in place; templates edited by users are never overwritten.
func Seed(ctx context.Context, db *sql.DB, logger *slog.Logger) error {
	if db == nil {
		return nil
	}
	store := NewStore(db, clock.System{})
	created := 0
	for _, bt := range builtinTemplates() {
		docTypeID, _, fields, schema, err := store.GetDocTypeLiteByCode(ctx, bt.DocTypeCode)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return err
		}
		info := schema
		vctx := &ValidationContext{CustomKeys: map[string]string{}, Info: &info}
		for _, f := range fields {
			vctx.CustomKeys[f.Key] = f.Label
		}
		model := bt.Model()
		if err := model.Validate(vctx); err != nil {
			if logger != nil {
				logger.Warn("builtin template invalid; skipped", "code", bt.Code, "error", err.Error())
			}
			continue
		}
		pageSize := model.Page.Size
		orientation := model.Page.Orientation
		existing, err := store.GetTemplateByCode(ctx, bt.Code)
		if err == nil {
			if existing.CurrentVersion == 1 {
				if err := store.RefreshBuiltinTemplate(ctx, existing.ID, model, pageSize, orientation); err != nil {
					return err
				}
			}
			if existing.IsDefault {
				if err := store.EnsureDefaultTemplateBinding(ctx, docTypeID, existing.ID); err != nil {
					return err
				}
			}
			continue
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		hasDefault, err := store.DocTypeHasDefaultTemplate(ctx, docTypeID)
		if err != nil {
			return err
		}
		isDefault := !hasDefault
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		id, err := store.InsertTemplate(ctx, tx, TemplateRow{
			Code: bt.Code, Name: bt.Name, DocTypeID: docTypeID, Status: StatusActive, CurrentVersion: 1,
			IsDefault: isDefault, PageSize: pageSize, Orientation: orientation, Model: model,
		}, "内置模板")
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if isDefault {
			if err := store.EnsureDefaultTemplateBinding(ctx, docTypeID, id); err != nil {
				return err
			}
		}
		created++
	}
	if logger != nil && created > 0 {
		logger.Info("seeded builtin templates", "count", created)
	}
	return nil
}
