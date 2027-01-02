// Package printing implements the DocForge TemplateModel, variable engine,
// HTML/CSS rendering and headless-Chromium PDF pipeline.
package printing

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/modules/documents"
)

// Template lifecycle statuses.
const (
	StatusDraft    = "DRAFT"
	StatusActive   = "ACTIVE"
	StatusInactive = "INACTIVE"
)

// Printer types.
const (
	PrinterStandard  = "STANDARD"
	PrinterDotMatrix = "DOT_MATRIX"
)

// SchemaVersion is the only supported TemplateModel schema version.
const SchemaVersion = 1

// DefaultFontFamily is the CSS font stack for Chinese output.
const DefaultFontFamily = `"Noto Sans CJK SC", "Source Han Sans SC", "Microsoft YaHei", "PingFang SC", sans-serif`

// pageSizesMM maps page size names to portrait [width, height] millimetres.
var pageSizesMM = map[string][2]float64{
	"A3":      {297, 420},
	"A4":      {210, 297},
	"A5":      {148, 210},
	"LETTER":  {215.9, 279.4},
	"241X279": {241, 279},
	"241X140": {241, 140},
	"241X93":  {241, 93},
	"381X279": {381, 279},
	"381X140": {381, 140},
	"381X93":  {381, 93},
}

// PageSizeNames lists supported page sizes in display order.
var PageSizeNames = []string{
	"A4", "A5", "A3", "LETTER",
	"241X279", "241X140", "241X93",
	"381X279", "381X140", "381X93",
}

// NormalizePageSize uppercases and normalizes × / x separators.
func NormalizePageSize(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "×", "X")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// IsFormPaperSize reports whether size is a pin-feed form preset.
func IsFormPaperSize(size string) bool {
	return strings.HasPrefix(size, "241X") || strings.HasPrefix(size, "381X")
}

var (
	colorRE      = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?([0-9a-fA-F]{2})?$`)
	cssLengthRE  = regexp.MustCompile(`^(\d+(\.\d+)?)(%|mm|px|em)?$`)
	fontFamilyRE = regexp.MustCompile(`^[A-Za-z0-9 ,"'\-\p{Han}]+$`)
	itemNameRE   = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]{0,31}$`)
)

// SizeValue accepts either a JSON number (millimetres) or a CSS length string.
type SizeValue struct {
	Num float64
	Str string
}

// UnmarshalJSON accepts number or string.
func (s *SizeValue) UnmarshalJSON(b []byte) error {
	t := strings.TrimSpace(string(b))
	if t == "null" || t == "" {
		*s = SizeValue{}
		return nil
	}
	if t[0] == '"' {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		s.Str = str
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("width/height 必须为数字或字符串")
	}
	s.Num = f
	return nil
}

// MarshalJSON emits the string form when set, otherwise the number.
func (s SizeValue) MarshalJSON() ([]byte, error) {
	if s.Str != "" {
		return json.Marshal(s.Str)
	}
	return json.Marshal(s.Num)
}

// Schema implements huma.SchemaProvider.
func (s SizeValue) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{
		Description: "数字（毫米）或 CSS 长度字符串（如 16%）",
		OneOf:       []*huma.Schema{{Type: huma.TypeNumber}, {Type: huma.TypeString}},
	}
}

// NumValue returns the numeric value (0 when unset).
func (s *SizeValue) NumValue() float64 {
	if s == nil {
		return 0
	}
	return s.Num
}

// Margin is the page margin in millimetres.
type Margin struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// PageSpec describes the physical page.
type PageSpec struct {
	Size         string  `json:"size"`
	Orientation  string  `json:"orientation,omitempty"`
	Margin       Margin  `json:"margin"`
	HeaderHeight float64 `json:"header_height,omitempty"`
	FooterHeight float64 `json:"footer_height,omitempty"`
	PrinterType  string  `json:"printer_type,omitempty"`
	PaperName    string  `json:"paper_name,omitempty"`
	PrintScale   float64 `json:"print_scale,omitempty"`
	PrintOffsetX float64 `json:"print_offset_x,omitempty"`
	PrintOffsetY float64 `json:"print_offset_y,omitempty"`
}

// ThemeSpec holds document-level typography.
type ThemeSpec struct {
	FontFamily  string  `json:"font_family"`
	FontSize    float64 `json:"font_size"`
	LineHeight  float64 `json:"line_height"`
	Color       string  `json:"color"`
	AccentColor string  `json:"accent_color"`
}

// TextStyle overrides per text block.
type TextStyle struct {
	FontSize float64 `json:"font_size,omitempty"`
	Bold     bool    `json:"bold,omitempty"`
	Italic   bool    `json:"italic,omitempty"`
	Align    string  `json:"align,omitempty"`
	Color    string  `json:"color,omitempty"`
}

// Column is used both as a column inside a row block (Width + Blocks) and as
// a table column definition (Field/Title/Width/Align/Format).
type Column struct {
	Width  string  `json:"width,omitempty"`
	Blocks []Block `json:"blocks,omitempty"`
	Field  string  `json:"field,omitempty"`
	Title  string  `json:"title,omitempty"`
	Align  string  `json:"align,omitempty"`
	Format string  `json:"format,omitempty"`
}

// SignatureSlot is one side of the signature block.
type SignatureSlot struct {
	Label string `json:"label,omitempty"`
	Image string `json:"image,omitempty"`
}

// Block is the union block type; active fields depend on Type.
type Block struct {
	Type string `json:"type"`

	// text / watermark / page_number / barcode / qrcode / clauses
	Content string     `json:"content,omitempty"`
	Style   *TextStyle `json:"style,omitempty"`
	Text    string     `json:"text,omitempty"`
	Format  string     `json:"format,omitempty"`

	// image / column / barcode / qrcode
	Source string     `json:"source,omitempty"`
	Width  *SizeValue `json:"width,omitempty"`
	Height float64    `json:"height,omitempty"`
	Fit    string     `json:"fit,omitempty"`

	// container / row
	Columns []Column `json:"columns,omitempty"`
	Gap     float64  `json:"gap,omitempty"`
	Align   string   `json:"align,omitempty"`
	Blocks  []Block  `json:"blocks,omitempty"`

	// divider
	Color     string  `json:"color,omitempty"`
	Thickness float64 `json:"thickness,omitempty"`

	// table
	HeaderRepeat bool    `json:"header_repeat,omitempty"`
	RowHeight    float64 `json:"row_height,omitempty"`

	// signature
	Left  *SignatureSlot `json:"left,omitempty"`
	Right *SignatureSlot `json:"right,omitempty"`

	// watermark
	Opacity float64 `json:"opacity,omitempty"`
	Angle   float64 `json:"angle,omitempty"`

	// barcode / qrcode
	BarcodeType string `json:"barcode_type,omitempty"`
	ShowText    bool   `json:"show_text,omitempty"`

	// clauses
	Title      string  `json:"title,omitempty"`
	Numbered   *bool   `json:"numbered,omitempty"`
	Bullet     string  `json:"bullet,omitempty"`
	FontSize   float64 `json:"font_size,omitempty"`
	LineHeight float64 `json:"line_height,omitempty"`

	// conditional
	Condition string  `json:"condition,omitempty"`
	Then      []Block `json:"then,omitempty"`
	Else      []Block `json:"else,omitempty"`

	// loop
	ItemName string `json:"item_name,omitempty"`
}

// SealSpec is the legacy top-level seal field, migrated to a seal layer.
type SealSpec struct {
	Enabled bool    `json:"enabled"`
	Page    string  `json:"page,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width,omitempty"`
	Opacity float64 `json:"opacity,omitempty"`
}

// TemplateLayer is an absolutely positioned overlay stamped onto the PDF.
type TemplateLayer struct {
	ID          string  `json:"id,omitempty"`
	Type        string  `json:"type"` // seal | image | barcode | qrcode
	Page        string  `json:"page,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width,omitempty"`
	Height      float64 `json:"height,omitempty"`
	Content     string  `json:"content,omitempty"`
	Source      string  `json:"source,omitempty"`
	BarcodeType string  `json:"barcode_type,omitempty"`
	ShowText    bool    `json:"show_text,omitempty"`
	Opacity     float64 `json:"opacity,omitempty"`
	Rotation    float64 `json:"rotation,omitempty"`
}

// TemplateModel is the single source of truth for a print template.
type TemplateModel struct {
	SchemaVersion int             `json:"schema_version"`
	Page          PageSpec        `json:"page"`
	Theme         ThemeSpec       `json:"theme"`
	Blocks        []Block         `json:"blocks"`
	Seal          *SealSpec       `json:"seal,omitempty"`
	Layers        []TemplateLayer `json:"layers,omitempty"`
}

// ValidationContext carries doc-type specifics into template validation.
type ValidationContext struct {
	// CustomKeys maps custom field keys to labels; nil means "any key allowed".
	CustomKeys map[string]string
	// Info is the document type's information schema; nil means legacy (allow all).
	Info *documents.InfoSchema
}

// LinesAllowed reports whether the doc type collects product lines.
func (v *ValidationContext) LinesAllowed() bool {
	return v == nil || v.Info == nil || v.Info.Items
}

// ClausesAllowed reports whether the doc type collects clauses.
func (v *ValidationContext) ClausesAllowed() bool {
	return v == nil || v.Info == nil || v.Info.Clauses
}

// EmployeeAllowed reports whether the doc type collects our-side employee info.
func (v *ValidationContext) EmployeeAllowed() bool {
	return v == nil || v.Info == nil || v.Info.Employee
}

// RemarkAllowed reports whether the doc type collects the document remark.
func (v *ValidationContext) RemarkAllowed() bool {
	return v == nil || v.Info == nil || v.Info.Remark
}

// LineFieldAllowed reports whether a product line column was selected for the type.
func (v *ValidationContext) LineFieldAllowed(field string) bool {
	if !v.LinesAllowed() {
		return false
	}
	if v == nil || v.Info == nil {
		return true
	}
	for _, f := range v.Info.ItemColumns {
		if f == field {
			return true
		}
	}
	return false
}

// PartnerFieldAllowed reports whether a customer information field was selected.
func (v *ValidationContext) PartnerFieldAllowed(field string) bool {
	if v == nil || v.Info == nil {
		return true
	}
	for _, f := range v.Info.CustomerFields {
		if f == field {
			return true
		}
	}
	if v.Info.CustomerEmployee && (field == "contact" || field == "phone" || field == "email" || field == "contact_role") {
		return true
	}
	return false
}

// IsDotMatrix reports whether the template targets a dot-matrix printer.
func (m *TemplateModel) IsDotMatrix() bool {
	return m.Page.PrinterType == PrinterDotMatrix
}

// Landscape reports whether the page orientation is landscape.
func (m *TemplateModel) Landscape() bool {
	return m.Page.Orientation == "LANDSCAPE"
}

// PageDimensionsMM returns the physical page width/height in millimetres.
func (m *TemplateModel) PageDimensionsMM() (float64, float64) {
	base, ok := pageSizesMM[NormalizePageSize(m.Page.Size)]
	if !ok {
		base = pageSizesMM["A4"]
	}
	w, h := base[0], base[1]
	if m.Landscape() && !IsFormPaperSize(NormalizePageSize(m.Page.Size)) {
		w, h = h, w
	}
	return w, h
}

// TransformPoint applies print scale and offset relative to the content origin.
func (m *TemplateModel) TransformPoint(x, y float64) (float64, float64) {
	scale := m.Page.PrintScale
	if scale == 0 {
		scale = 1
	}
	tx := m.Page.Margin.Left + (x-m.Page.Margin.Left)*scale + m.Page.PrintOffsetX
	ty := m.Page.Margin.Top + (y-m.Page.Margin.Top)*scale + m.Page.PrintOffsetY
	return tx, ty
}

const (
	maxBlocks   = 2000
	maxDepth    = 20
	maxTextLen  = 10000
	maxLayers   = 100
	maxWMText   = 200
	maxContCols = 8
)

func validateColor(field, c string) error {
	if c == "" || colorRE.MatchString(c) {
		return nil
	}
	return fmt.Errorf("%s 颜色值无效（应为 #RGB / #RRGGBB）", field)
}

func validateAlign(field, a string) error {
	switch a {
	case "", "left", "center", "right", "justify":
		return nil
	}
	return fmt.Errorf("%s 对齐方式无效", field)
}

// Validate checks the model, fills in defaults and migrates the legacy seal.
func (m *TemplateModel) Validate(vctx *ValidationContext) error {
	if m == nil {
		return fmt.Errorf("模板模型不能为空")
	}
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schema_version 必须为 1")
	}
	// Page
	m.Page.Size = NormalizePageSize(m.Page.Size)
	if m.Page.Size == "" {
		m.Page.Size = "A4"
	}
	if _, ok := pageSizesMM[m.Page.Size]; !ok {
		return fmt.Errorf("不支持的纸张规格 %q", m.Page.Size)
	}
	m.Page.Orientation = strings.ToUpper(strings.TrimSpace(m.Page.Orientation))
	if m.Page.Orientation == "" {
		m.Page.Orientation = "PORTRAIT"
	}
	if m.Page.Orientation != "PORTRAIT" && m.Page.Orientation != "LANDSCAPE" {
		return fmt.Errorf("纸张方向仅支持 PORTRAIT / LANDSCAPE")
	}
	if IsFormPaperSize(m.Page.Size) {
		m.Page.Orientation = "PORTRAIT"
	}
	m.Page.PrinterType = strings.ToUpper(strings.TrimSpace(m.Page.PrinterType))
	if m.Page.PrinterType == "" {
		m.Page.PrinterType = PrinterStandard
	}
	if m.Page.PrinterType != PrinterStandard && m.Page.PrinterType != PrinterDotMatrix {
		return fmt.Errorf("printer_type 仅支持 STANDARD / DOT_MATRIX")
	}
	m.Page.PaperName = strings.TrimSpace(m.Page.PaperName)
	if len(m.Page.PaperName) > 64 {
		return fmt.Errorf("paper_name 过长")
	}
	for name, v := range map[string]float64{
		"margin.top": m.Page.Margin.Top, "margin.right": m.Page.Margin.Right,
		"margin.bottom": m.Page.Margin.Bottom, "margin.left": m.Page.Margin.Left,
		"header_height": m.Page.HeaderHeight, "footer_height": m.Page.FooterHeight,
	} {
		if v < 0 || v > 100 {
			return fmt.Errorf("%s 须在 0 到 100 mm 之间", name)
		}
	}
	if m.Page.PrintScale == 0 {
		m.Page.PrintScale = 1
	}
	if m.Page.PrintScale < 0.5 || m.Page.PrintScale > 2 {
		return fmt.Errorf("print_scale 须在 0.5 到 2 之间")
	}
	if m.Page.PrintOffsetX < -200 || m.Page.PrintOffsetX > 200 || m.Page.PrintOffsetY < -200 || m.Page.PrintOffsetY > 200 {
		return fmt.Errorf("打印偏移须在 -200 到 200 mm 之间")
	}
	// Theme
	if strings.TrimSpace(m.Theme.FontFamily) == "" {
		m.Theme.FontFamily = DefaultFontFamily
	}
	if !fontFamilyRE.MatchString(m.Theme.FontFamily) || len(m.Theme.FontFamily) > 200 {
		return fmt.Errorf("字体设置无效")
	}
	if m.Theme.FontSize == 0 {
		m.Theme.FontSize = 10.5
	}
	if m.Theme.FontSize < 5 || m.Theme.FontSize > 72 {
		return fmt.Errorf("字号须在 5 到 72 之间")
	}
	if m.Theme.LineHeight == 0 {
		m.Theme.LineHeight = 1.5
	}
	if m.Theme.LineHeight < 1 || m.Theme.LineHeight > 3 {
		return fmt.Errorf("行高须在 1 到 3 之间")
	}
	if m.Theme.Color == "" {
		m.Theme.Color = "#1f2328"
	}
	if m.Theme.AccentColor == "" {
		m.Theme.AccentColor = "#1a5fb4"
	}
	if err := validateColor("theme.color", m.Theme.Color); err != nil {
		return err
	}
	if err := validateColor("theme.accent_color", m.Theme.AccentColor); err != nil {
		return err
	}

	// Root blocks
	if len(m.Blocks) > 64 {
		return fmt.Errorf("顶层区块过多")
	}
	total := 0
	for i := range m.Blocks {
		b := &m.Blocks[i]
		if b.Type != "header" && b.Type != "body" && b.Type != "footer" {
			return fmt.Errorf("第 %d 个顶层区块类型必须为 header / body / footer", i+1)
		}
		if len(b.Blocks) == 0 {
			return fmt.Errorf("%s 区块不能为空", b.Type)
		}
		if err := validateBlock(b, vctx, nil, 1, &total); err != nil {
			return err
		}
	}

	// Legacy seal -> seal layer migration.
	if m.Seal != nil && m.Seal.Enabled {
		page := strings.ToUpper(strings.TrimSpace(m.Seal.Page))
		if page == "" {
			page = "LAST"
		}
		width := m.Seal.Width
		if width == 0 {
			width = 42
		}
		opacity := m.Seal.Opacity
		if opacity == 0 {
			opacity = 0.9
		}
		m.Layers = append(m.Layers, TemplateLayer{
			ID: "seal-legacy", Type: "seal", Page: page, X: m.Seal.X, Y: m.Seal.Y,
			Width: width, Opacity: opacity,
		})
		m.Seal = nil
	} else if m.Seal != nil {
		m.Seal = nil
	}

	if len(m.Layers) > maxLayers {
		return fmt.Errorf("图层数量不能超过 %d 个", maxLayers)
	}
	pageW, pageH := m.PageDimensionsMM()
	for i := range m.Layers {
		if err := validateLayer(&m.Layers[i], i, pageW, pageH, vctx); err != nil {
			return err
		}
	}
	return nil
}

func validateLayer(l *TemplateLayer, idx int, pageW, pageH float64, vctx *ValidationContext) error {
	prefix := fmt.Sprintf("图层 %d", idx+1)
	l.Type = strings.ToLower(strings.TrimSpace(l.Type))
	l.Page = strings.ToUpper(strings.TrimSpace(l.Page))
	if l.Page == "" {
		l.Page = "LAST"
	}
	if l.Page != "FIRST" && l.Page != "LAST" && l.Page != "ALL" {
		return fmt.Errorf("%s：page 仅支持 FIRST / LAST / ALL", prefix)
	}
	if l.Opacity == 0 {
		l.Opacity = 1
	}
	if l.Opacity < 0 || l.Opacity > 1 {
		return fmt.Errorf("%s：opacity 须在 0 到 1 之间", prefix)
	}
	if l.Rotation < -180 || l.Rotation > 180 {
		return fmt.Errorf("%s：旋转角度须在 -180 到 180 之间", prefix)
	}
	if l.Width != 0 && (l.Width < 5 || l.Width > 200) {
		return fmt.Errorf("%s：宽度须在 5 到 200 mm 之间", prefix)
	}
	if l.Height != 0 && (l.Height < 5 || l.Height > 200) {
		return fmt.Errorf("%s：高度须在 5 到 200 mm 之间", prefix)
	}
	if l.X < 0 || l.Y < 0 || l.X > pageW || l.Y > pageH {
		return fmt.Errorf("%s：坐标超出页面范围", prefix)
	}
	switch l.Type {
	case "seal":
		if l.Width == 0 {
			l.Width = 42
		}
	case "image":
		if strings.TrimSpace(l.Source) == "" {
			return fmt.Errorf("%s：image 图层需要 source", prefix)
		}
		if err := validateImageSource(l.Source, vctx); err != nil {
			return fmt.Errorf("%s：%v", prefix, err)
		}
	case "barcode":
		if strings.TrimSpace(l.Content) == "" || len(l.Content) > 256 {
			return fmt.Errorf("%s：条码内容不能为空且不超过 256 个字符", prefix)
		}
		l.BarcodeType = strings.ToUpper(strings.TrimSpace(l.BarcodeType))
		if l.BarcodeType == "" {
			l.BarcodeType = "CODE128"
		}
		if !validBarcodeType(l.BarcodeType) {
			return fmt.Errorf("%s：条码类型仅支持 CODE128 / CODE39 / EAN13", prefix)
		}
		if l.Width == 0 {
			l.Width = 50
		}
		if l.Height == 0 {
			l.Height = 15
		}
		if err := validateTextExpr(l.Content, vctx, nil); err != nil {
			return fmt.Errorf("%s：%v", prefix, err)
		}
	case "qrcode":
		if strings.TrimSpace(l.Content) == "" || len(l.Content) > 1024 {
			return fmt.Errorf("%s：二维码内容不能为空且不超过 1024 个字符", prefix)
		}
		if l.Width == 0 {
			l.Width = 25
		}
		if l.Height == 0 {
			l.Height = 25
		}
		if err := validateTextExpr(l.Content, vctx, nil); err != nil {
			return fmt.Errorf("%s：%v", prefix, err)
		}
	default:
		return fmt.Errorf("%s：不支持的图层类型 %q", prefix, l.Type)
	}
	return nil
}

func validBarcodeType(t string) bool {
	return t == "CODE128" || t == "CODE39" || t == "EAN13"
}

func validateImageSource(src string, vctx *ValidationContext) error {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "data:image/") {
		if len(src) > 5<<20 {
			return fmt.Errorf("内嵌图片过大（不超过 5 MB）")
		}
		return nil
	}
	if strings.HasPrefix(src, "asset:") {
		code := strings.TrimPrefix(src, "asset:")
		if code == "" || len(code) > 64 {
			return fmt.Errorf("asset:<code> 图片源无效")
		}
		return nil
	}
	switch src {
	case "company.logo", "company.seal", "company.signature":
		return nil
	}
	if strings.HasPrefix(src, "company.asset.") {
		code := strings.TrimPrefix(src, "company.asset.")
		if code == "" || len(code) > 64 {
			return fmt.Errorf("company.asset.<code> 图片源无效")
		}
		return nil
	}
	return fmt.Errorf("图片来源仅支持 company.logo / company.seal / company.signature / asset:<code> 或 Data URI")
}

func validateBlock(b *Block, vctx *ValidationContext, localNames map[string]bool, depth int, total *int) error {
	*total++
	if *total > maxBlocks {
		return fmt.Errorf("区块总数不能超过 %d", maxBlocks)
	}
	if depth > maxDepth {
		return fmt.Errorf("区块嵌套层级不能超过 %d 层", maxDepth)
	}
	prefix := fmt.Sprintf("区块(%s)", b.Type)
	switch b.Type {
	case "header", "body", "footer":
		if depth > 1 {
			return fmt.Errorf("%s 容器仅允许出现在顶层", prefix)
		}
		if len(b.Blocks) == 0 {
			return fmt.Errorf("%s 容器不能为空", prefix)
		}
		for i := range b.Blocks {
			if err := validateBlock(&b.Blocks[i], vctx, localNames, depth+1, total); err != nil {
				return err
			}
		}
	case "text":
		if len(b.Content) > maxTextLen {
			return fmt.Errorf("文本区块内容不能超过 %d 个字符", maxTextLen)
		}
		if err := validateTextExpr(b.Content, vctx, localNames); err != nil {
			return fmt.Errorf("文本区块 %q：%v", truncateLabel(b.Content), err)
		}
		if b.Style != nil {
			if err := validateTextStyle(b.Style); err != nil {
				return err
			}
		}
	case "image":
		if strings.TrimSpace(b.Source) == "" {
			return fmt.Errorf("图片区块需要 source")
		}
		if err := validateImageSource(b.Source, vctx); err != nil {
			return err
		}
		if b.Width.NumValue() < 0 || b.Width.NumValue() > 500 || b.Height < 0 || b.Height > 500 {
			return fmt.Errorf("图片尺寸须在 0 到 500 mm 之间")
		}
		switch b.Fit {
		case "", "contain", "cover", "fill":
		default:
			return fmt.Errorf("图片填充方式仅支持 contain / cover / fill")
		}
	case "row":
		if len(b.Columns) == 0 || len(b.Columns) > maxContCols {
			return fmt.Errorf("分栏行需要 1 到 %d 列", maxContCols)
		}
		if b.Gap < 0 || b.Gap > 50 {
			return fmt.Errorf("分栏间距须在 0 到 50 mm 之间")
		}
		if err := validateAlign("分栏对齐", b.Align); err != nil {
			return err
		}
		for i := range b.Columns {
			col := &b.Columns[i]
			if col.Width != "" && !cssLengthRE.MatchString(col.Width) {
				return fmt.Errorf("第 %d 列宽度格式无效", i+1)
			}
			if len(col.Blocks) == 0 {
				return fmt.Errorf("第 %d 列不能为空", i+1)
			}
			for j := range col.Blocks {
				if err := validateBlock(&col.Blocks[j], vctx, localNames, depth+1, total); err != nil {
					return err
				}
			}
		}
	case "column":
		if b.Width == nil || strings.TrimSpace(b.Width.Str) == "" {
			return fmt.Errorf("column 区块需要字符串宽度（如 50%%）")
		}
		if !cssLengthRE.MatchString(b.Width.Str) {
			return fmt.Errorf("column 宽度格式无效")
		}
		if len(b.Blocks) == 0 {
			return fmt.Errorf("column 区块不能为空")
		}
		for i := range b.Blocks {
			if err := validateBlock(&b.Blocks[i], vctx, localNames, depth+1, total); err != nil {
				return err
			}
		}
	case "spacer":
		if b.Height < 0 || b.Height > 500 {
			return fmt.Errorf("间距高度须在 0 到 500 mm 之间")
		}
	case "divider":
		if err := validateColor("分割线颜色", b.Color); err != nil {
			return err
		}
		if b.Thickness < 0 || b.Thickness > 10 {
			return fmt.Errorf("分割线粗细须在 0 到 10 pt 之间")
		}
	case "table":
		if err := validateTable(b, vctx, localNames); err != nil {
			return err
		}
	case "clauses":
		if !vctx.ClausesAllowed() {
			return fmt.Errorf("该单据类型未启用条款（请先在单据类型中选择需要填写的信息）")
		}
		if len(b.Title) > 128 {
			return fmt.Errorf("条款区块标题不能超过 128 个字符")
		}
		if err := validateTextExpr(b.Title, vctx, localNames); err != nil {
			return err
		}
		if b.Bullet != "" && b.Bullet != "cn" && b.Bullet != "num" {
			return fmt.Errorf("条款编号样式仅支持 cn（一、二、）或 num（1. 2.）")
		}
		if b.FontSize != 0 && (b.FontSize < 5 || b.FontSize > 72) {
			return fmt.Errorf("条款字号须在 5 到 72 之间")
		}
		if b.LineHeight != 0 && (b.LineHeight < 1 || b.LineHeight > 3) {
			return fmt.Errorf("条款行高须在 1 到 3 之间")
		}
	case "signature":
		if b.Height < 0 || b.Height > 500 {
			return fmt.Errorf("签章区高度须在 0 到 500 mm 之间")
		}
		for _, slot := range []*SignatureSlot{b.Left, b.Right} {
			if slot == nil {
				continue
			}
			if err := validateTextExpr(slot.Label, vctx, localNames); err != nil {
				return fmt.Errorf("签章文字：%v", err)
			}
			if slot.Image != "" {
				if err := validateImageSource(slot.Image, vctx); err != nil {
					return fmt.Errorf("签章图片：%v", err)
				}
			}
		}
	case "conditional":
		if strings.TrimSpace(b.Condition) == "" {
			return fmt.Errorf("conditional 区块需要 condition")
		}
		if err := validateCondition(b.Condition, vctx, localNames); err != nil {
			return err
		}
		for i := range b.Then {
			if err := validateBlock(&b.Then[i], vctx, localNames, depth+1, total); err != nil {
				return err
			}
		}
		for i := range b.Else {
			if err := validateBlock(&b.Else[i], vctx, localNames, depth+1, total); err != nil {
				return err
			}
		}
	case "loop":
		if err := validateLoopSource(b.Source, vctx, localNames); err != nil {
			return err
		}
		if b.ItemName == "" {
			b.ItemName = "item"
		}
		if !itemNameRE.MatchString(b.ItemName) {
			return fmt.Errorf("loop 的 item_name 须为小写字母开头的标识符")
		}
		if len(b.Blocks) == 0 {
			return fmt.Errorf("loop 区块不能为空")
		}
		child := map[string]bool{}
		for k := range localNames {
			child[k] = true
		}
		child[b.ItemName] = true
		for i := range b.Blocks {
			if err := validateBlock(&b.Blocks[i], vctx, child, depth+1, total); err != nil {
				return err
			}
		}
	case "page_break":
		// nothing
	case "watermark":
		text := b.Text
		if text == "" {
			text = b.Content
		}
		if strings.TrimSpace(text) == "" || len([]rune(text)) > maxWMText {
			return fmt.Errorf("水印文字不能为空且不超过 %d 个字符", maxWMText)
		}
		if err := validateTextExpr(text, vctx, localNames); err != nil {
			return err
		}
		if b.Opacity < 0 || b.Opacity > 1 {
			return fmt.Errorf("水印透明度须在 0 到 1 之间")
		}
		if b.Angle < -360 || b.Angle > 360 {
			return fmt.Errorf("水印角度须在 -360 到 360 之间")
		}
	case "page_number":
		if b.Format != "" {
			if err := validateTextExpr(b.Format, vctx, localNames); err != nil {
				return err
			}
		}
	case "barcode":
		if strings.TrimSpace(b.Content) == "" || len(b.Content) > 256 {
			return fmt.Errorf("条码内容不能为空且不超过 256 个字符")
		}
		if err := validateTextExpr(b.Content, vctx, localNames); err != nil {
			return err
		}
		b.BarcodeType = strings.ToUpper(strings.TrimSpace(b.BarcodeType))
		if b.BarcodeType == "" {
			b.BarcodeType = "CODE128"
		}
		if !validBarcodeType(b.BarcodeType) {
			return fmt.Errorf("条码类型仅支持 CODE128 / CODE39 / EAN13")
		}
		if b.Width == nil || b.Width.NumValue() == 0 {
			b.Width = &SizeValue{Num: 50}
		}
		if b.Height == 0 {
			b.Height = 15
		}
		if b.Width.NumValue() < 5 || b.Width.NumValue() > 200 || b.Height < 5 || b.Height > 200 {
			return fmt.Errorf("条码尺寸须在 5 到 200 mm 之间")
		}
	case "qrcode":
		if strings.TrimSpace(b.Content) == "" || len(b.Content) > 1024 {
			return fmt.Errorf("二维码内容不能为空且不超过 1024 个字符")
		}
		if err := validateTextExpr(b.Content, vctx, localNames); err != nil {
			return err
		}
		if b.Width == nil || b.Width.NumValue() == 0 {
			b.Width = &SizeValue{Num: 25}
		}
		if b.Height == 0 {
			b.Height = 25
		}
		if b.Width.NumValue() < 5 || b.Width.NumValue() > 200 || b.Height < 5 || b.Height > 200 {
			return fmt.Errorf("二维码尺寸须在 5 到 200 mm 之间")
		}
	default:
		return fmt.Errorf("不支持的区块类型 %q", b.Type)
	}
	return nil
}

func validateTextStyle(st *TextStyle) error {
	if st.FontSize != 0 && (st.FontSize < 5 || st.FontSize > 72) {
		return fmt.Errorf("文本字号须在 5 到 72 之间")
	}
	if err := validateAlign("文本对齐", st.Align); err != nil {
		return err
	}
	return validateColor("文本颜色", st.Color)
}

func validateTable(b *Block, vctx *ValidationContext, localNames map[string]bool) error {
	fields, ok := tableSourceFields[b.Source]
	if !ok {
		return fmt.Errorf("明细表数据源仅支持 document.lines 或 document.clauses")
	}
	if b.Source == "document.lines" && !vctx.LinesAllowed() {
		return fmt.Errorf("该单据类型未启用商品明细")
	}
	if b.Source == "document.clauses" && !vctx.ClausesAllowed() {
		return fmt.Errorf("该单据类型未启用条款")
	}
	if len(b.Columns) == 0 || len(b.Columns) > 20 {
		return fmt.Errorf("明细表需要 1 到 20 列")
	}
	if b.RowHeight < 0 || b.RowHeight > 100 {
		return fmt.Errorf("明细表行高须在 0 到 100 mm 之间")
	}
	for i := range b.Columns {
		col := &b.Columns[i]
		col.Width = strings.TrimSpace(col.Width)
		if col.Width != "" && !cssLengthRE.MatchString(col.Width) {
			return fmt.Errorf("明细表第 %d 列宽度格式无效", i+1)
		}
		if col.Field == "" {
			return fmt.Errorf("明细表第 %d 列缺少 field", i+1)
		}
		label, exists := fields[col.Field]
		if !exists {
			return fmt.Errorf("明细表第 %d 列字段 %q 不在数据源 %s 中", i+1, col.Field, b.Source)
		}
		if b.Source == "document.lines" && !vctx.LineFieldAllowed(col.Field) {
			return fmt.Errorf("该单据类型未选择明细列 %q", col.Field)
		}
		if col.Title == "" {
			col.Title = label
		}
		if err := validateAlign("明细表列对齐", col.Align); err != nil {
			return err
		}
		switch col.Format {
		case "", "money", "amount_cn", "date", "datetime", "upper":
		default:
			return fmt.Errorf("明细表第 %d 列格式 %q 不受支持", i+1, col.Format)
		}
	}
	return nil
}

func truncateLabel(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 20 {
		return string(r[:20]) + "…"
	}
	return string(r)
}

// FirstPageNumberFormat finds the page_number block format (default when absent).
func (m *TemplateModel) FirstPageNumberFormat() (string, bool) {
	var found string
	var walk func(blocks []Block) bool
	walk = func(blocks []Block) bool {
		for i := range blocks {
			b := &blocks[i]
			if b.Type == "page_number" {
				found = b.Format
				return true
			}
			if len(b.Blocks) > 0 && walk(b.Blocks) {
				return true
			}
			if len(b.Then) > 0 && walk(b.Then) {
				return true
			}
			if len(b.Else) > 0 && walk(b.Else) {
				return true
			}
			for j := range b.Columns {
				if walk(b.Columns[j].Blocks) {
					return true
				}
			}
		}
		return false
	}
	if !walk(m.Blocks) {
		return "", false
	}
	if strings.TrimSpace(found) == "" {
		found = "第 {{page.current}} / {{page.total}} 页"
	}
	return found, true
}

// ParseDecimalString is a tiny helper useful for tests and callers.
func ParseDecimalString(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil
}
