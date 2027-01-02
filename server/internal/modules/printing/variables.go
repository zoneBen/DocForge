package printing

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type variableDef struct {
	Group string
	Label string
}

// variableRegistry lists every statically known template variable path.
var variableRegistry = map[string]variableDef{
	"company.name":         {"company", "公司名称"},
	"company.short_name":   {"company", "公司简称"},
	"company.address":      {"company", "公司地址"},
	"company.phone":        {"company", "公司电话"},
	"company.email":        {"company", "公司邮箱"},
	"company.tax_no":       {"company", "公司税号"},
	"company.bank_name":    {"company", "开户行"},
	"company.bank_account": {"company", "银行账号"},
	"company.logo":         {"company", "公司 Logo"},
	"company.seal":         {"company", "电子印章"},
	"company.signature":    {"company", "电子签名"},
	"company.assets":       {"company", "公司资产列表"},

	"employee.name":  {"employee", "经手员工姓名"},
	"employee.role":  {"employee", "经手员工角色"},
	"employee.phone": {"employee", "经手员工电话"},

	"partner.code":         {"partner", "客户编码"},
	"partner.name":         {"partner", "客户名称"},
	"partner.short_name":   {"partner", "客户简称"},
	"partner.contact":      {"partner", "联系人"},
	"partner.phone":        {"partner", "联系电话"},
	"partner.email":        {"partner", "客户邮箱"},
	"partner.address":      {"partner", "客户地址"},
	"partner.tax_no":       {"partner", "客户税号"},
	"partner.bank_name":    {"partner", "客户开户行"},
	"partner.bank_account": {"partner", "客户银行账号"},
	"partner.contact_role": {"partner", "对方联系人角色"},

	"document.doc_no":          {"document", "单据编号"},
	"document.title":           {"document", "单据标题"},
	"document.doc_date":        {"document", "单据日期"},
	"document.status":          {"document", "单据状态"},
	"document.remark":          {"document", "单据备注"},
	"document.total_qty":       {"document", "合计数量"},
	"document.total_amount":    {"document", "合计金额"},
	"document.total_amount_cn": {"document", "合计金额大写"},
	"document.doc_type_name":   {"document", "单据类型名称"},
	"document.doc_type_code":   {"document", "单据类型编码"},
	"document.created_by_name": {"document", "制单人"},
	"document.confirmed_at":    {"document", "确认时间"},
	"document.voided_at":       {"document", "作废时间"},
	"document.void_reason":     {"document", "作废原因"},
	"document.custom":          {"document", "自定义字段"},
	"document.lines":           {"document", "明细行"},
	"document.clauses":         {"document", "条款"},

	"page.current": {"page", "当前页码"},
	"page.total":   {"page", "总页数"},

	"user.display_name": {"user", "当前用户"},

	"system.today":    {"system", "今天日期"},
	"system.app_name": {"system", "系统名称"},
}

var documentLineFieldLabels = map[string]string{
	"line_no": "序号", "product_code": "商品编码", "product_name": "商品名称", "spec": "规格",
	"unit_name": "单位", "quantity": "数量", "unit_price": "单价", "amount": "金额", "remark": "备注",
}

var documentClauseFieldLabels = map[string]string{
	"seq_no": "序号", "title": "条款标题", "content": "条款内容",
}

var tableSourceFields = map[string]map[string]string{
	"document.lines":   documentLineFieldLabels,
	"document.clauses": documentClauseFieldLabels,
}

var allowedFilters = map[string]bool{
	"money": true, "amount_cn": true, "date": true, "datetime": true,
	"upper": true, "default": true, "qr": true, "barcode": true,
}

var (
	pathRE   = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z0-9_]+)*$`)
	filterRE = regexp.MustCompile(`^[a-z_]+$`)
)

type filterCall struct {
	Name string
	Arg  string
}

type parsedExpr struct {
	Path    string
	Filters []filterCall
}

type textSegment struct {
	Literal string
	Expr    *parsedExpr
}

// splitText splits template text into literal and {{expression}} segments.
func splitText(text string) ([]textSegment, error) {
	var out []textSegment
	for len(text) > 0 {
		start := strings.Index(text, "{{")
		end := strings.Index(text, "}}")
		if start == -1 {
			if end != -1 {
				return nil, fmt.Errorf("变量表达式存在多余的 }}")
			}
			out = append(out, textSegment{Literal: text})
			break
		}
		if end != -1 && end < start {
			return nil, fmt.Errorf("变量表达式存在多余的 }}")
		}
		if start > 0 {
			out = append(out, textSegment{Literal: text[:start]})
		}
		rest := text[start+2:]
		closeIdx := strings.Index(rest, "}}")
		if closeIdx == -1 {
			return nil, fmt.Errorf("变量表达式缺少 }}")
		}
		raw := strings.TrimSpace(rest[:closeIdx])
		if len(raw) > 300 {
			return nil, fmt.Errorf("变量表达式过长")
		}
		if strings.Contains(raw, "{{") {
			return nil, fmt.Errorf("变量表达式不能嵌套 {{")
		}
		expr, err := parseExpression(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, textSegment{Expr: expr})
		text = rest[closeIdx+2:]
	}
	return out, nil
}

func parseExpression(raw string) (*parsedExpr, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("变量表达式不能为空")
	}
	parts := strings.Split(raw, "|")
	if len(parts) > 9 {
		return nil, fmt.Errorf("变量过滤器过多")
	}
	path := strings.TrimSpace(parts[0])
	path = strings.TrimPrefix(path, ".")
	if !pathRE.MatchString(path) || len(path) > 128 {
		return nil, fmt.Errorf("变量名 %q 格式无效", parts[0])
	}
	expr := &parsedExpr{Path: path}
	for _, fp := range parts[1:] {
		call, err := parseFilterCall(fp)
		if err != nil {
			return nil, err
		}
		expr.Filters = append(expr.Filters, call)
	}
	return expr, nil
}

func parseFilterCall(raw string) (filterCall, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return filterCall{}, fmt.Errorf("过滤器不能为空")
	}
	name := raw
	arg := ""
	hasArg := false
	if i := strings.IndexAny(raw, " ("); i >= 0 {
		hasArg = true
		name = strings.TrimSpace(raw[:i])
		arg = strings.TrimSpace(raw[i+1:])
		arg = strings.TrimSuffix(arg, ")")
		arg = strings.TrimSpace(arg)
		arg = strings.Trim(arg, `"'`)
	}
	if !filterRE.MatchString(name) || !allowedFilters[name] {
		return filterCall{}, fmt.Errorf("不支持的过滤器 %q", name)
	}
	if len(arg) > 100 {
		return filterCall{}, fmt.Errorf("过滤器参数过长")
	}
	if name == "default" && !hasArg {
		return filterCall{}, fmt.Errorf("default 过滤器需要参数，如 {{partner.contact | default(\"-\")}}")
	}
	if name != "default" && hasArg {
		return filterCall{}, fmt.Errorf("过滤器 %s 不接受参数", name)
	}
	return filterCall{Name: name, Arg: arg}, nil
}

func hasFilter(e *parsedExpr, name string) bool {
	for _, f := range e.Filters {
		if f.Name == name {
			return true
		}
	}
	return false
}

func validVariablePath(path string, vctx *ValidationContext) error {
	parts := strings.Split(path, ".")
	switch parts[0] {
	case "company":
		if len(parts) == 2 {
			if _, ok := variableRegistry["company."+parts[1]]; ok {
				return nil
			}
		}
		if len(parts) == 3 && parts[1] == "asset" {
			return nil
		}
		if len(parts) == 3 && parts[1] == "assets" && (parts[2] == "code" || parts[2] == "name") {
			return nil
		}
	case "employee":
		if len(parts) == 2 {
			if _, ok := variableRegistry["employee."+parts[1]]; ok {
				if !vctx.EmployeeAllowed() {
					return fmt.Errorf("该单据类型未启用员工信息，不能使用 {{%s}}", path)
				}
				return nil
			}
		}
	case "document":
		if len(parts) == 2 {
			if _, ok := variableRegistry["document."+parts[1]]; ok {
				if parts[1] == "remark" && !vctx.RemarkAllowed() {
					return fmt.Errorf("该单据类型未启用单据备注，不能使用 {{%s}}", path)
				}
				return nil
			}
		}
		if len(parts) == 3 && parts[1] == "custom" {
			if vctx != nil && vctx.CustomKeys != nil {
				if _, ok := vctx.CustomKeys[parts[2]]; !ok {
					return fmt.Errorf("未定义的自定义字段 %q", parts[2])
				}
			}
			return nil
		}
		if len(parts) == 3 && parts[1] == "lines" {
			fields := tableSourceFields["document.lines"]
			if _, ok := fields[parts[2]]; !ok {
				return fmt.Errorf("明细字段 %q 不存在", parts[2])
			}
			if !vctx.LinesAllowed() {
				return fmt.Errorf("该单据类型未启用商品明细，不能使用 {{%s}}", path)
			}
			if !vctx.LineFieldAllowed(parts[2]) {
				return fmt.Errorf("该单据类型未选择明细列 %q", parts[2])
			}
			return nil
		}
		if len(parts) == 3 && parts[1] == "clauses" {
			fields := tableSourceFields["document.clauses"]
			if _, ok := fields[parts[2]]; !ok {
				return fmt.Errorf("条款字段 %q 不存在", parts[2])
			}
			if !vctx.ClausesAllowed() {
				return fmt.Errorf("该单据类型未启用条款，不能使用 {{%s}}", path)
			}
			return nil
		}
	case "partner":
		if len(parts) == 2 {
			if _, ok := variableRegistry["partner."+parts[1]]; ok {
				if !vctx.PartnerFieldAllowed(parts[1]) {
					return fmt.Errorf("该单据类型未选择客户信息字段 %q", parts[1])
				}
				return nil
			}
		}
	case "page", "user", "system":
		if len(parts) == 2 {
			if _, ok := variableRegistry[parts[0]+"."+parts[1]]; ok {
				return nil
			}
		}
	}
	return fmt.Errorf("未知变量 {{%s}}", path)
}

func validateExprPath(path string, vctx *ValidationContext, localNames map[string]bool) error {
	parts := strings.Split(path, ".")
	if localNames[parts[0]] {
		if len(parts) < 2 {
			return fmt.Errorf("循环变量 {{%s}} 需要访问字段，如 {{%s.name}}", path, path)
		}
		return nil
	}
	return validVariablePath(path, vctx)
}

func validateTextExpr(text string, vctx *ValidationContext, localNames map[string]bool) error {
	if !strings.Contains(text, "{{") && !strings.Contains(text, "}}") {
		return nil
	}
	segs, err := splitText(text)
	if err != nil {
		return err
	}
	for _, seg := range segs {
		if seg.Expr == nil {
			continue
		}
		if err := validateExprPath(seg.Expr.Path, vctx, localNames); err != nil {
			return err
		}
	}
	return nil
}

var condRE = regexp.MustCompile(`^([a-z_][a-z0-9_.]*)\s*(==|!=|>=|<=|>|<)\s*(.+)$`)

// parseCondition parses the whitelisted condition grammar:
//
//	path | !path | path == value | path != value | path > 10 | path >= 10 | path < 10 | path <= 10
func parseCondition(cond string) (path, op, value string, err error) {
	cond = strings.TrimSpace(cond)
	if cond == "" {
		return "", "", "", fmt.Errorf("条件不能为空")
	}
	if strings.HasPrefix(cond, "!") {
		p := strings.TrimSpace(strings.TrimPrefix(cond, "!"))
		if !pathRE.MatchString(p) {
			return "", "", "", fmt.Errorf("条件变量 %q 格式无效", p)
		}
		return p, "empty", "", nil
	}
	if m := condRE.FindStringSubmatch(cond); m != nil {
		v := strings.TrimSpace(m[3])
		v = strings.Trim(v, `"'`)
		return m[1], m[2], v, nil
	}
	if pathRE.MatchString(cond) {
		return cond, "exists", "", nil
	}
	return "", "", "", fmt.Errorf("条件表达式 %q 无效（仅支持 变量存在/为空/等于/不等于/数值比较）", cond)
}

func validateCondition(cond string, vctx *ValidationContext, localNames map[string]bool) error {
	path, op, value, err := parseCondition(cond)
	if err != nil {
		return err
	}
	if err := validateExprPath(path, vctx, localNames); err != nil {
		return err
	}
	switch op {
	case ">", ">=", "<", "<=":
		if !isNumericString(value) {
			return fmt.Errorf("数值比较条件需要数字，得到 %q", value)
		}
	}
	return nil
}

func validateLoopSource(src string, vctx *ValidationContext, localNames map[string]bool) error {
	src = strings.TrimSpace(src)
	if src != "document.lines" && src != "document.clauses" && !localNames[src] {
		return fmt.Errorf("loop 的 source 仅支持 document.lines 或 document.clauses")
	}
	if src == "document.lines" && !vctx.LinesAllowed() {
		return fmt.Errorf("该单据类型未启用商品明细")
	}
	if src == "document.clauses" && !vctx.ClausesAllowed() {
		return fmt.Errorf("该单据类型未启用条款")
	}
	return nil
}

// variableInfo describes one entry for GET /templates/variables.
type variableInfo struct {
	Path    string `json:"path"`
	Label   string `json:"label"`
	Group   string `json:"group"`
	Sample  string `json:"sample,omitempty"`
	Dynamic bool   `json:"dynamic,omitempty"`
}

var variableSamples = map[string]string{
	"company.name": "单据坊科技有限公司", "company.logo": "(图片)", "company.seal": "(图片)", "company.signature": "(图片)",
	"partner.name": "某某科技有限公司", "partner.contact": "张工", "partner.phone": "13800000000",
	"document.doc_no": "HT202701-0001", "document.title": "销售合同", "document.doc_date": "2027-01-01",
	"document.total_amount": "1234.50", "document.total_amount_cn": "壹仟贰佰叁拾肆元伍角",
	"page.current": "1", "page.total": "1", "user.display_name": "系统管理员", "system.today": "2027-01-01",
	"system.app_name": "DocForge 单据坊",
	"employee.name":   "李销售", "employee.role": "销售", "employee.phone": "13900002222",
	"partner.contact_role": "采购",
}

// BuildVariableList returns variables grouped for the designer variable picker.
func BuildVariableList(vctx *ValidationContext) []variableInfo {
	out := []variableInfo{}
	for path, def := range variableRegistry {
		if path == "company.assets" || path == "document.lines" || path == "document.clauses" || path == "document.custom" {
			continue
		}
		if strings.HasPrefix(path, "employee.") && !vctx.EmployeeAllowed() {
			continue
		}
		if path == "document.remark" && !vctx.RemarkAllowed() {
			continue
		}
		if strings.HasPrefix(path, "partner.") && !vctx.PartnerFieldAllowed(strings.TrimPrefix(path, "partner.")) {
			continue
		}
		out = append(out, variableInfo{Path: path, Label: def.Label, Group: def.Group, Sample: variableSamples[path]})
	}
	if vctx.LinesAllowed() {
		for field, label := range documentLineFieldLabels {
			if !vctx.LineFieldAllowed(field) {
				continue
			}
			out = append(out, variableInfo{
				Path: "document.lines." + field, Label: "明细." + label, Group: "document.lines",
				Sample: "{{v}}", Dynamic: true,
			})
		}
	}
	if vctx.ClausesAllowed() {
		for field, label := range documentClauseFieldLabels {
			out = append(out, variableInfo{
				Path: "document.clauses." + field, Label: "条款." + label, Group: "document.clauses",
				Dynamic: true,
			})
		}
	}
	if vctx != nil {
		for key, label := range vctx.CustomKeys {
			out = append(out, variableInfo{
				Path: "document.custom." + key, Label: "自定义字段：" + label, Group: "custom",
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group == out[j].Group {
			return out[i].Path < out[j].Path
		}
		return out[i].Group < out[j].Group
	})
	return out
}

// resolvePath walks nested maps by dotted path.
func resolvePath(data map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	var cur any = data
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := m[p]
		if !ok {
			return nil, false
		}
		cur = v
	}
	return cur, true
}
