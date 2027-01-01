package printing

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func minimalModel(blocks ...Block) TemplateModel {
	return TemplateModel{
		SchemaVersion: 1,
		Page:          a4Page(),
		Theme:         baseTheme(),
		Blocks:        []Block{{Type: "body", Blocks: blocks}},
	}
}

func sampleRenderData() map[string]any {
	company := &CompanyData{Name: "单据坊科技", SealURI: "data:image/png;base64,AAAA"}
	pd := &PrintDocument{
		DocNo: "HT202701-0001", DocTypeCode: "SALES_CONTRACT", DocTypeName: "销售合同", Title: "销售合同",
		DocDate: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC), Status: "CONFIRMED",
		Remark: "首单", TotalQty: decimal.NewFromInt(2), TotalAmount: decimal.RequireFromString("1234.5"),
		CustomFields: map[string]string{"payment_method": "款到发货"},
		CustomerName: "某某科技", CustomerContact: "张工",
		Lines: []PrintLine{
			{LineNo: 1, ProductName: "螺丝", Spec: "M4", UnitName: "颗", Quantity: decimal.NewFromInt(2), UnitPrice: decimal.RequireFromString("617.25"), Amount: decimal.RequireFromString("1234.5"), Remark: "含运费"},
		},
		Clauses: []PrintClause{{SeqNo: 1, Title: "交货", Content: "于 {{doc.date+7d}} 前交货"}},
	}
	return BuildContext(pd, company, "管理员", time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC))
}

func TestRenderHTMLVariablesFiltersAndEscaping(t *testing.T) {
	model := minimalModel(
		tb("{{company.name}} / {{partner.name}}", 0, true, ""),
		tb("合计：{{document.total_amount | money}} 大写：{{document.total_amount | amount_cn}}", 0, false, ""),
		tb("日期：{{document.doc_date | date}} 别名：{{partner.contact | default(\"-\")}}", 0, false, ""),
		tb("自定义：{{document.custom.payment_method}} 缺失：{{document.custom.not_exist}}", 0, false, ""),
		tb("XSS：<script>alert(1)</script>", 0, false, ""),
		linesTable(a4LineColumns()),
		Block{Type: "clauses", Title: "合同条款"},
	)
	vctx := &ValidationContext{CustomKeys: map[string]string{"payment_method": "付款方式", "not_exist": "不存在"}}
	if err := model.Validate(vctx); err != nil {
		t.Fatalf("validate: %v", err)
	}
	res, err := RenderHTML(&model, sampleRenderData())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	html := res.HTML
	for _, want := range []string{
		"单据坊科技 / 某某科技",
		"合计：1,234.50", "大写：壹仟贰佰叁拾肆元伍角",
		"日期：2027-01-05", "别名：张工",
		"自定义：款到发货",
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"<td", "螺丝", "含运费",
		"合同条款", "于 2027-01-12 前交货", "一、",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML missing %q", want)
		}
	}
	if strings.Contains(html, "<script>alert") {
		t.Error("script tag must be escaped")
	}
	if !strings.Contains(html, "@page { size: 210.00mm 297.00mm;") {
		t.Error("missing @page size")
	}
}

func TestRenderConditionalAndDotMatrix(t *testing.T) {
	model := minimalModel(
		Block{Type: "conditional", Condition: "document.remark", Then: []Block{tb("有备注：{{document.remark}}", 0, false, "")}, Else: []Block{tb("无备注", 0, false, "")}},
		Block{Type: "conditional", Condition: `document.status == "CONFIRMED"`, Then: []Block{tb("已确认", 0, false, "")}},
		Block{Type: "conditional", Condition: "document.total_amount > 1000", Then: []Block{tb("大额", 0, false, "")}},
		Block{Type: "watermark", Text: "样张", Opacity: 0.1, Angle: -30},
		linesTable(a4LineColumns()),
	)
	if err := model.Validate(nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	res, err := RenderHTML(&model, sampleRenderData())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.HTML, "有备注：首单") || strings.Contains(res.HTML, "无备注") || !strings.Contains(res.HTML, "已确认") || !strings.Contains(res.HTML, "大额") {
		t.Error("conditional rendering mismatch")
	}
	if !strings.Contains(res.HTML, `<div class="df-watermark"`) {
		t.Error("standard template should keep watermark")
	}

	// Dot matrix: 12pt min, black, no watermark, thicker borders.
	dm := model
	dm.Page.PrinterType = PrinterDotMatrix
	dm.Page.Size = "241X140"
	dm.Theme.FontSize = 8
	if err := dm.Validate(nil); err != nil {
		t.Fatal(err)
	}
	res2, err := RenderHTML(&dm, sampleRenderData())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res2.HTML, `<div class="df-watermark"`) {
		t.Error("dot-matrix must hide watermark")
	}
	if !strings.Contains(res2.HTML, "font-size: 12.00pt") || !strings.Contains(res2.HTML, "border: 0.75pt solid #000") {
		t.Error("dot-matrix CSS expectations not met")
	}
}

func TestValidationRejectsInvalidTemplates(t *testing.T) {
	bad := []TemplateModel{
		{SchemaVersion: 2, Page: a4Page(), Theme: baseTheme(), Blocks: []Block{{Type: "body", Blocks: []Block{tb("x", 0, false, "")}}}},
		minimalModel(tb("{{unknown.namespace}}", 0, false, "")),
		minimalModel(tb("{{document.doc_no | badfilter}}", 0, false, "")),
		minimalModel(Block{Type: "table", Source: "document.lines", Columns: []Column{{Field: "missing_field", Title: "X"}}}),
		minimalModel(Block{Type: "conditional", Condition: "document.total_amount > abc", Then: []Block{tb("x", 0, false, "")}}),
		{SchemaVersion: 1, Page: PageSpec{Size: "B5"}, Theme: baseTheme(), Blocks: []Block{{Type: "body", Blocks: []Block{tb("x", 0, false, "")}}}},
		minimalModel(Block{Type: "nonsense"}),
	}
	for i := range bad {
		m := bad[i]
		if err := m.Validate(nil); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
	// Unknown custom field rejected when validation context lists keys.
	m := minimalModel(tb("{{document.custom.nope}}", 0, false, ""))
	if err := m.Validate(&ValidationContext{CustomKeys: map[string]string{"ok": "OK"}}); err == nil {
		t.Error("expected unknown custom field error")
	}
}

func TestLegacySealMigratesToLayerAndFooterTemplate(t *testing.T) {
	m := minimalModel(Block{Type: "page_number", Format: "第 {{page.current}} / {{page.total}} 页"})
	m.Seal = &SealSpec{Enabled: true, Page: "LAST", X: 145, Y: 228, Width: 42, Opacity: 0.9}
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if m.Seal != nil || len(m.Layers) != 1 || m.Layers[0].Type != "seal" || m.Layers[0].Width != 42 {
		t.Fatalf("seal migration failed: %+v", m.Layers)
	}
	format, ok := m.FirstPageNumberFormat()
	if !ok {
		t.Fatal("page number block not found")
	}
	footer := BuildFooterTemplate(format, false)
	if !strings.Contains(footer, `<span class="pageNumber"></span>`) || !strings.Contains(footer, `<span class="totalPages"></span>`) || !strings.Contains(footer, "第 ") {
		t.Fatalf("unexpected footer template: %s", footer)
	}
}

func TestBarcodeAndQRCodeSVG(t *testing.T) {
	html, err := barcodeBlockHTML("HT202701-0001", "CODE128", 60, 18, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<svg") || !strings.Contains(html, "df-barcode-text") || !strings.Contains(html, "HT202701-0001") {
		t.Error("barcode HTML unexpected")
	}
	qr, err := qrcodeBlockHTML("https://example.com/HT202701-0001", 25)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(qr, "<svg") || !strings.Contains(qr, `viewBox="0 0 `) {
		t.Error("qrcode HTML unexpected")
	}
	if _, err := barcodeBlockHTML("ABC", "EAN13", 50, 15, false); err == nil {
		t.Error("expected EAN13 encode error for non-numeric content")
	}
}

func TestMoneyFormat(t *testing.T) {
	cases := map[string]string{
		"1234.5":    "1,234.50",
		"0":         "0.00",
		"-1234.567": "-1,234.57",
		"1000000":   "1,000,000.00",
		"0.004":     "0.00",
		"-0.001":    "0.00",
	}
	for in, want := range cases {
		d := decimal.RequireFromString(in)
		if got := FormatMoney(d, 2); got != want {
			t.Errorf("FormatMoney(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestSampleDataRendersAllBuiltins(t *testing.T) {
	for _, bt := range builtinTemplates() {
		model := bt.Model()
		fields := []CustomFieldLite{}
		// Provide sample custom keys for validation.
		keys := map[string]string{}
		for _, f := range extractCustomKeys(&model) {
			keys[f] = f
			fields = append(fields, CustomFieldLite{Key: f, Label: f, Type: "text"})
		}
		if err := model.Validate(&ValidationContext{CustomKeys: keys}); err != nil {
			t.Fatalf("%s validate: %v", bt.Code, err)
		}
		data := BuildSampleData("", "示例单据", fields, &CompanyData{Name: "单据坊科技"}, "管理员", time.Now())
		res, err := RenderHTML(&model, data)
		if err != nil {
			t.Fatalf("%s render: %v", bt.Code, err)
		}
		if !strings.Contains(res.HTML, "单据坊科技") {
			t.Errorf("%s sample render missing company name", bt.Code)
		}
	}
}

// extractCustomKeys scans text blocks for document.custom.<key> references.
func extractCustomKeys(m *TemplateModel) []string {
	seen := map[string]bool{}
	var walk func(bs []Block)
	walk = func(bs []Block) {
		for _, b := range bs {
			for _, s := range []string{b.Content, b.Title} {
				idx := 0
				for {
					i := strings.Index(s[idx:], "document.custom.")
					if i < 0 {
						break
					}
					rest := s[idx+i+len("document.custom."):]
					j := 0
					for j < len(rest) && (rest[j] == '_' || (rest[j] >= 'a' && rest[j] <= 'z') || (rest[j] >= '0' && rest[j] <= '9')) {
						j++
					}
					if j > 0 {
						seen[rest[:j]] = true
					}
					idx += i + j + 1
				}
			}
			walk(b.Blocks)
			walk(b.Then)
			walk(b.Else)
			for _, c := range b.Columns {
				walk(c.Blocks)
			}
		}
	}
	walk(m.Blocks)
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	return out
}
