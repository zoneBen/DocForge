package printing

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// HTMLResult is the rendered HTML output plus render warnings.
type HTMLResult struct {
	HTML     string
	Warnings []string
}

type renderState struct {
	dotMatrix bool
	warnings  []string
}

func (rs *renderState) addWarning(path string) {
	for _, w := range rs.warnings {
		if w == path {
			return
		}
	}
	rs.warnings = append(rs.warnings, path)
}

// RenderHTML turns a validated TemplateModel plus render data into a full HTML
// document ready for the headless browser.
func RenderHTML(model *TemplateModel, data map[string]any) (*HTMLResult, error) {
	if model == nil {
		return nil, fmt.Errorf("模板模型不能为空")
	}
	rs := &renderState{dotMatrix: model.IsDotMatrix()}
	var body strings.Builder
	for i := range model.Blocks {
		out, err := renderBlock(&model.Blocks[i], data, rs)
		if err != nil {
			return nil, err
		}
		body.WriteString(out)
	}
	if !rs.dotMatrix {
		if docMap, ok := data["document"].(map[string]any); ok {
			if st, _ := docMap["status"].(string); st == "VOID" {
				body.WriteString(`<div class="df-watermark" style="opacity:0.12;transform:translate(-50%,-50%) rotate(-30deg);font-size:72pt;">作废</div>`)
			}
		}
	}
	css := buildCSS(model)
	title := "DocForge 单据"
	if docMap, ok := data["document"].(map[string]any); ok {
		if t, ok := docMap["doc_type_name"].(string); ok && t != "" {
			title = t
		}
		if no, ok := docMap["doc_no"].(string); ok && no != "" {
			title += " " + no
		}
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</title><style>`)
	b.WriteString(css)
	b.WriteString(`</style></head><body><div class="df-root">`)
	b.WriteString(body.String())
	b.WriteString(`</div></body></html>`)
	return &HTMLResult{HTML: b.String(), Warnings: rs.warnings}, nil
}

func buildCSS(m *TemplateModel) string {
	w, h := m.PageDimensionsMM()
	var b strings.Builder
	fmt.Fprintf(&b, "@page { size: %.2fmm %.2fmm; margin: %.2fmm %.2fmm %.2fmm %.2fmm; }\n",
		w, h, m.Page.Margin.Top, m.Page.Margin.Right, m.Page.Margin.Bottom, m.Page.Margin.Left)
	b.WriteString("html, body { margin: 0; padding: 0; }\n")
	fontSize := m.Theme.FontSize
	lineHeight := m.Theme.LineHeight
	color := m.Theme.Color
	if m.IsDotMatrix() {
		if fontSize < 12 {
			fontSize = 12
		}
		if lineHeight < 1.4 {
			lineHeight = 1.4
		}
		color = "#000000"
	}
	fmt.Fprintf(&b, "body { font-family: %s; font-size: %.2fpt; line-height: %.2f; color: %s; -webkit-print-color-adjust: exact; print-color-adjust: exact; }\n",
		m.Theme.FontFamily, fontSize, lineHeight, color)
	b.WriteString(".df-root { width: 100%; }\n")
	b.WriteString(".df-header { margin-bottom: 3mm; }\n")
	b.WriteString(".df-footer { margin-top: 3mm; }\n")
	b.WriteString(".df-text { white-space: pre-wrap; word-break: break-word; }\n")
	b.WriteString(".df-row { display: flex; align-items: flex-start; }\n")
	b.WriteString(".df-col { min-width: 0; }\n")
	b.WriteString(".df-table { width: 100%; border-collapse: collapse; table-layout: fixed; }\n")
	b.WriteString(".df-table th, .df-table td { padding: 1mm 1.2mm; vertical-align: top; overflow-wrap: anywhere; }\n")
	if m.IsDotMatrix() {
		b.WriteString(".df-table th, .df-table td { border: 0.75pt solid #000 !important; color: #000 !important; background: transparent !important; }\n")
		b.WriteString(".df-table thead th { background: transparent !important; color: #000 !important; }\n")
		b.WriteString(".df-table tr { break-inside: avoid; }\n")
	} else {
		fmt.Fprintf(&b, ".df-table th, .df-table td { border: 0.5pt solid %s; }\n", m.Theme.Color)
		b.WriteString(".df-table thead th { background: #eef2f7; font-weight: 600; }\n")
		b.WriteString(".df-table tr { break-inside: avoid; }\n")
	}
	b.WriteString(".df-table thead { display: table-header-group; }\n")
	b.WriteString(".df-table thead.df-norepeat { display: table-row-group; }\n")
	b.WriteString(".df-sign { display: flex; justify-content: space-between; break-inside: avoid; }\n")
	b.WriteString(".df-sign-side { width: 48%; }\n")
	b.WriteString(".df-watermark { position: fixed; left: 50%; top: 50%; z-index: 0; pointer-events: none; font-weight: 700; white-space: nowrap; }\n")
	b.WriteString(".df-clause-item { display: flex; margin-bottom: 1.2mm; break-inside: avoid; }\n")
	b.WriteString(".df-clause-num { flex: 0 0 auto; }\n")
	b.WriteString(".df-clause-body { flex: 1 1 0; min-width: 0; }\n")
	b.WriteString(".df-clause-content { white-space: pre-wrap; word-break: break-word; }\n")
	b.WriteString(".df-page-break { break-after: page; page-break-after: always; }\n")
	if m.Page.PrintScale != 0 && m.Page.PrintScale != 1 || m.Page.PrintOffsetX != 0 || m.Page.PrintOffsetY != 0 {
		fmt.Fprintf(&b, ".df-root { transform: translate(%.3fmm, %.3fmm) scale(%.4f); transform-origin: top left; width: calc(100%% / %.4f); }\n",
			m.Page.PrintOffsetX, m.Page.PrintOffsetY, m.Page.PrintScale, m.Page.PrintScale)
	}
	return b.String()
}

func styleAttr(st *TextStyle, dotMatrix bool) string {
	if st == nil {
		return ""
	}
	var parts []string
	if st.FontSize > 0 {
		fs := st.FontSize
		if dotMatrix && fs < 12 {
			fs = 12
		}
		parts = append(parts, fmt.Sprintf("font-size:%.2fpt", fs))
	}
	if st.Bold {
		parts = append(parts, "font-weight:700")
	}
	if st.Italic {
		parts = append(parts, "font-style:italic")
	}
	if st.Align != "" {
		parts = append(parts, "text-align:"+st.Align)
	}
	if st.Color != "" && !dotMatrix {
		parts = append(parts, "color:"+st.Color)
	}
	return strings.Join(parts, ";")
}

func renderBlock(b *Block, data map[string]any, rs *renderState) (string, error) {
	switch b.Type {
	case "header", "body", "footer":
		return renderBlockList(b.Blocks, data, rs)
	case "text":
		content, warns := evalText(b.Content, data)
		for _, w := range warns {
			rs.addWarning(w)
		}
		style := styleAttr(b.Style, rs.dotMatrix)
		if style != "" {
			return fmt.Sprintf(`<div class="df-text" style="%s">%s</div>`, style, content), nil
		}
		return fmt.Sprintf(`<div class="df-text">%s</div>`, content), nil
	case "image":
		return renderImageBlock(b, data)
	case "row":
		justify := "flex-start"
		switch b.Align {
		case "center":
			justify = "center"
		case "right":
			justify = "flex-end"
		case "justify":
			justify = "space-between"
		}
		var colHTML strings.Builder
		for i := range b.Columns {
			col := &b.Columns[i]
			inner, err := renderBlockList(col.Blocks, data, rs)
			if err != nil {
				return "", err
			}
			widthCSS := "flex:1 1 0;"
			if col.Width != "" {
				widthCSS = fmt.Sprintf("width:%s;flex:0 0 %s;", col.Width, col.Width)
			}
			fmt.Fprintf(&colHTML, `<div class="df-col" style="%s">%s</div>`, widthCSS, inner)
		}
		return fmt.Sprintf(`<div class="df-row" style="gap:%.2fmm;justify-content:%s;">%s</div>`, b.Gap, justify, colHTML.String()), nil
	case "column":
		inner, err := renderBlockList(b.Blocks, data, rs)
		if err != nil {
			return "", err
		}
		w := ""
		if b.Width != nil {
			w = b.Width.Str
		}
		if w == "" {
			w = "100%"
		}
		return fmt.Sprintf(`<div class="df-col" style="width:%s;flex:0 0 %s;">%s</div>`, w, w, inner), nil
	case "spacer":
		h := b.Height
		if h <= 0 {
			h = 2
		}
		return fmt.Sprintf(`<div style="height:%.2fmm;"></div>`, h), nil
	case "divider":
		color := b.Color
		if color == "" {
			color = "#1f2328"
		}
		thickness := b.Thickness
		if thickness <= 0 {
			thickness = 0.5
		}
		if rs.dotMatrix {
			color = "#000000"
			if thickness < 0.75 {
				thickness = 0.75
			}
		}
		return fmt.Sprintf(`<div style="border-top:%.2fpt solid %s;margin:1mm 0;"></div>`, thickness, color), nil
	case "table":
		return renderTable(b, data, rs)
	case "clauses":
		return renderClauses(b, data, rs)
	case "signature":
		return renderSignature(b, data, rs)
	case "page_number":
		return "", nil
	case "watermark":
		if rs.dotMatrix {
			return "", nil
		}
		text := b.Text
		if text == "" {
			text = b.Content
		}
		rendered, warns := evalText(text, data)
		for _, w := range warns {
			rs.addWarning(w)
		}
		opacity := b.Opacity
		if opacity <= 0 {
			opacity = 0.08
		}
		angle := b.Angle
		if angle == 0 {
			angle = -30
		}
		return fmt.Sprintf(`<div class="df-watermark" style="opacity:%.2f;transform:translate(-50%%,-50%%) rotate(%.1fdeg);font-size:54pt;">%s</div>`,
			opacity, angle, rendered), nil
	case "page_break":
		return `<div class="df-page-break"></div>`, nil
	case "barcode":
		content := strings.TrimSpace(evalPlainText(b.Content, data))
		width := 50.0
		if b.Width != nil && b.Width.Num > 0 {
			width = b.Width.Num
		}
		height := b.Height
		if height <= 0 {
			height = 15
		}
		out, err := barcodeBlockHTML(content, b.BarcodeType, width, height, b.ShowText)
		if err != nil {
			return "", err
		}
		return out, nil
	case "qrcode":
		content := strings.TrimSpace(evalPlainText(b.Content, data))
		size := 25.0
		if b.Width != nil && b.Width.Num > 0 {
			size = b.Width.Num
		}
		if b.Height > 0 {
			size = b.Height
		}
		return qrcodeBlockHTML(content, size)
	case "conditional":
		blocks := b.Else
		if evalCondition(b.Condition, data) {
			blocks = b.Then
		}
		return renderBlockList(blocks, data, rs)
	case "loop":
		return renderLoop(b, data, rs)
	default:
		return "", fmt.Errorf("不支持的区块类型 %q", b.Type)
	}
}

func renderBlockList(blocks []Block, data map[string]any, rs *renderState) (string, error) {
	var b strings.Builder
	for i := range blocks {
		out, err := renderBlock(&blocks[i], data, rs)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
	}
	return b.String(), nil
}

func renderLoop(b *Block, data map[string]any, rs *renderState) (string, error) {
	srcVal, ok := resolvePath(data, b.Source)
	if !ok {
		return "", nil
	}
	items := toMapSlice(srcVal)
	itemName := b.ItemName
	if itemName == "" {
		itemName = "item"
	}
	var out strings.Builder
	for _, item := range items {
		child := make(map[string]any, len(data)+1)
		for k, v := range data {
			child[k] = v
		}
		child[itemName] = item
		htmlPart, err := renderBlockList(b.Blocks, child, rs)
		if err != nil {
			return "", err
		}
		out.WriteString(htmlPart)
	}
	return out.String(), nil
}

func toMapSlice(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func resolveImageSource(data map[string]any, source string) string {
	src := strings.TrimSpace(source)
	if src == "" {
		return ""
	}
	if strings.HasPrefix(src, "data:image/") {
		if len(src) <= 5<<20 {
			return src
		}
		return ""
	}
	var value any
	var ok bool
	if rest, found := strings.CutPrefix(src, "asset:"); found {
		value, ok = resolvePath(data, "company.asset."+rest)
	} else {
		value, ok = resolvePath(data, src)
	}
	if !ok {
		return ""
	}
	if s, ok := value.(string); ok && strings.HasPrefix(s, "data:image/") && len(s) <= 5<<20 {
		return s
	}
	return ""
}

func renderImageBlock(b *Block, data map[string]any) (string, error) {
	src := resolveImageSource(data, b.Source)
	if src == "" {
		return "", nil
	}
	var styles []string
	if b.Width != nil && b.Width.Num > 0 {
		styles = append(styles, fmt.Sprintf("width:%.2fmm", b.Width.Num))
	}
	if b.Height > 0 {
		styles = append(styles, fmt.Sprintf("height:%.2fmm", b.Height))
	}
	fit := b.Fit
	if fit == "" {
		fit = "contain"
	}
	if len(styles) > 0 {
		styles = append(styles, "object-fit:"+fit)
	} else {
		styles = append(styles, "max-width:100%")
	}
	styles = append(styles, "vertical-align:top")
	return fmt.Sprintf(`<img src="%s" alt="" style="%s;">`, src, strings.Join(styles, ";")), nil
}

func renderTable(b *Block, data map[string]any, rs *renderState) (string, error) {
	srcVal, ok := resolvePath(data, b.Source)
	if !ok {
		return "", nil
	}
	rows := toMapSlice(srcVal)
	var out strings.Builder
	out.WriteString(`<table class="df-table">`)
	if len(b.Columns) > 0 {
		out.WriteString(`<colgroup>`)
		for _, col := range b.Columns {
			if col.Width != "" {
				fmt.Fprintf(&out, `<col style="width:%s;">`, col.Width)
			} else {
				out.WriteString(`<col>`)
			}
		}
		out.WriteString(`</colgroup>`)
	}
	theadClass := ` class="df-table-head"`
	if !b.HeaderRepeat {
		theadClass = ` class="df-norepeat"`
	}
	out.WriteString(`<thead` + theadClass + `><tr>`)
	for _, col := range b.Columns {
		align := ""
		if col.Align != "" {
			align = "text-align:" + col.Align + ";"
		}
		fmt.Fprintf(&out, `<th style="%s">%s</th>`, align, html.EscapeString(col.Title))
	}
	out.WriteString(`</tr></thead><tbody>`)
	for _, row := range rows {
		rowStyle := ""
		if b.RowHeight > 0 {
			rowStyle = fmt.Sprintf(` style="height:%.2fmm;"`, b.RowHeight)
		}
		out.WriteString(`<tr` + rowStyle + `>`)
		for _, col := range b.Columns {
			cell := row[col.Field]
			text := formatCellValue(cell, col.Format)
			align := ""
			if col.Align != "" {
				align = "text-align:" + col.Align + ";"
			}
			fmt.Fprintf(&out, `<td style="%s">%s</td>`, align, html.EscapeString(text))
		}
		out.WriteString(`</tr>`)
	}
	out.WriteString(`</tbody></table>`)
	return out.String(), nil
}

func renderClauses(b *Block, data map[string]any, rs *renderState) (string, error) {
	docMap, _ := data["document"].(map[string]any)
	if docMap == nil {
		return "", nil
	}
	clauses := toMapSlice(docMap["clauses"])
	if len(clauses) == 0 {
		return "", nil
	}
	title := b.Title
	if title == "" {
		title = "条款"
	}
	titleHTML, warns := evalText(title, data)
	for _, w := range warns {
		rs.addWarning(w)
	}
	numbered := true
	if b.Numbered != nil {
		numbered = *b.Numbered
	}
	bullet := b.Bullet
	if bullet == "" {
		bullet = "cn"
	}
	fontSize := b.FontSize
	if fontSize <= 0 {
		fontSize = 9.5
	}
	lineHeight := b.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	if rs.dotMatrix {
		if fontSize < 12 {
			fontSize = 12
		}
		if lineHeight < 1.4 {
			lineHeight = 1.4
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, `<div class="df-clauses" style="font-size:%.2fpt;line-height:%.2f;">`, fontSize, lineHeight)
	fmt.Fprintf(&out, `<div class="df-clauses-title" style="font-weight:700;margin-bottom:1.5mm;">%s</div>`, titleHTML)
	for i, c := range clauses {
		num := ""
		if numbered {
			if bullet == "num" {
				num = strconv.Itoa(i+1) + "、"
			} else {
				num = cnOrdinal(i + 1 + 0)
			}
		}
		clauseTitle, _ := c["title"].(string)
		clauseContent, _ := c["content"].(string)
		out.WriteString(`<div class="df-clause-item">`)
		if numbered {
			fmt.Fprintf(&out, `<span class="df-clause-num">%s</span>`, html.EscapeString(num))
		}
		out.WriteString(`<div class="df-clause-body">`)
		if strings.TrimSpace(clauseTitle) != "" {
			fmt.Fprintf(&out, `<div style="font-weight:600;">%s</div>`, html.EscapeString(clauseTitle))
		}
		fmt.Fprintf(&out, `<div class="df-clause-content">%s</div>`, html.EscapeString(clauseContent))
		out.WriteString(`</div></div>`)
	}
	out.WriteString(`</div>`)
	return out.String(), nil
}

var cnDigitOrd = []string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}

// cnOrdinal renders 一、二、… for clause numbering.
func cnOrdinal(n int) string {
	if n <= 0 {
		return ""
	}
	if n < 10 {
		return cnDigitOrd[n] + "、"
	}
	if n < 20 {
		return "十" + suffixOrd(n%10) + "、"
	}
	if n < 100 {
		return cnDigitOrd[n/10] + "十" + suffixOrd(n%10) + "、"
	}
	return strconv.Itoa(n) + "、"
}

func suffixOrd(d int) string {
	if d == 0 {
		return ""
	}
	return cnDigitOrd[d]
}

func renderSignature(b *Block, data map[string]any, rs *renderState) (string, error) {
	height := b.Height
	if height <= 0 {
		height = 30
	}
	renderSide := func(slot *SignatureSlot) string {
		if slot == nil {
			return ""
		}
		label, _ := evalText(slot.Label, data)
		var sb strings.Builder
		sb.WriteString(`<div class="df-sign-side">`)
		if label != "" {
			fmt.Fprintf(&sb, `<div class="df-sign-label">%s</div>`, label)
		}
		if img := resolveImageSource(data, slot.Image); img != "" {
			fmt.Fprintf(&sb, `<img src="%s" alt="" style="max-width:60mm;max-height:30mm;object-fit:contain;">`, img)
		}
		sb.WriteString(`</div>`)
		return sb.String()
	}
	return fmt.Sprintf(`<div class="df-sign" style="min-height:%.2fmm;">%s%s</div>`, height, renderSide(b.Left), renderSide(b.Right)), nil
}

var footerPlaceholderRE = regexp.MustCompile(`\{\{\s*(page\.current|page\.total)\s*\}\}`)

// BuildFooterTemplate converts a page_number format into a Chromium footer template.
func BuildFooterTemplate(format string, dotMatrix bool) string {
	escaped := html.EscapeString(format)
	replaced := footerPlaceholderRE.ReplaceAllStringFunc(escaped, func(m string) string {
		if strings.Contains(m, "page.current") {
			return `<span class="pageNumber"></span>`
		}
		return `<span class="totalPages"></span>`
	})
	replaced = strings.ReplaceAll(replaced, "\n", " ")
	size := "8px"
	color := "#555555"
	if dotMatrix {
		size = "12px"
		color = "#000000"
	}
	return fmt.Sprintf(`<div style="width:100%%;font-size:%s;color:%s;text-align:center;font-family:'Microsoft YaHei',sans-serif;padding:0 8mm;">%s</div>`,
		size, color, replaced)
}
