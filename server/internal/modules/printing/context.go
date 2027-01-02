package printing

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"docforge/server/internal/core/rmb"
	"docforge/server/internal/modules/clauses"
)

// CompanyData is the resolved company profile with image data URIs.
type CompanyData struct {
	Name         string
	ShortName    string
	Address      string
	Phone        string
	Email        string
	TaxNo        string
	BankName     string
	BankAccount  string
	LogoURI      string
	SealURI      string
	SignatureURI string
	Assets       map[string]string // code -> data URI
	AssetNames   map[string]string // code -> display name
	Hash         string
}

// PrintLine is one document line for rendering.
type PrintLine struct {
	LineNo      int
	ProductCode string
	ProductName string
	Spec        string
	UnitName    string
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	Amount      decimal.Decimal
	Remark      string
}

// PrintClause is one clause snapshot for rendering.
type PrintClause struct {
	SeqNo   int
	Title   string
	Content string
}

// PrintDocument is the document header + lines + clauses for rendering.
type PrintDocument struct {
	ID                  int64
	DocNo               string
	DocTypeID           int64
	DocTypeCode         string
	DocTypeName         string
	Title               string
	DocDate             time.Time
	Status              string
	Remark              string
	TotalQty            decimal.Decimal
	TotalAmount         decimal.Decimal
	CustomFields        map[string]string
	TemplateID          int64
	TemplateVersion     int
	CustomerID          int64
	CustomerCode        string
	CustomerName        string
	CustomerShortName   string
	CustomerContact     string
	CustomerPhone       string
	CustomerEmail       string
	CustomerAddress     string
	CustomerTaxNo       string
	CustomerBankName    string
	CustomerBankAccount string
	CustomerContactRole string
	EmployeeName        string
	EmployeeRole        string
	EmployeePhone       string
	CreatedByName       string
	ConfirmedAt         *time.Time
	VoidedAt            *time.Time
	VoidReason          string
	Lines               []PrintLine
	Clauses             []PrintClause
}

// CustomFieldLite is the subset of a doc type custom field needed for samples.
type CustomFieldLite struct {
	Key     string
	Label   string
	Type    string
	Default string
	Options []string
}

func statusName(status string) string {
	switch status {
	case "DRAFT":
		return "草稿"
	case "CONFIRMED":
		return "已确认"
	case "VOID":
		return "已作废"
	}
	return status
}

func companyMap(c *CompanyData) map[string]any {
	m := map[string]any{
		"name": "", "short_name": "", "address": "", "phone": "", "email": "", "tax_no": "",
		"bank_name": "", "bank_account": "", "logo": "", "seal": "", "signature": "",
		"asset": map[string]any{}, "assets": []map[string]any{},
	}
	if c == nil {
		return m
	}
	m["name"] = c.Name
	m["short_name"] = c.ShortName
	m["address"] = c.Address
	m["phone"] = c.Phone
	m["email"] = c.Email
	m["tax_no"] = c.TaxNo
	m["bank_name"] = c.BankName
	m["bank_account"] = c.BankAccount
	m["logo"] = c.LogoURI
	m["seal"] = c.SealURI
	m["signature"] = c.SignatureURI
	codes := make([]string, 0, len(c.Assets))
	for code := range c.Assets {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	list := make([]map[string]any, 0, len(codes))
	assetMap := map[string]any{}
	for _, code := range codes {
		assetMap[code] = c.Assets[code]
		list = append(list, map[string]any{"code": code, "name": c.AssetNames[code]})
	}
	m["asset"] = assetMap
	m["assets"] = list
	return m
}

func clauseVars(pd *PrintDocument, company *CompanyData, now time.Time) clauses.PlaceholderVars {
	companyName := ""
	if company != nil {
		companyName = company.Name
	}
	return clauses.PlaceholderVars{
		DocNo:       pd.DocNo,
		DocTitle:    pd.Title,
		PartnerName: pd.CustomerName,
		CompanyName: companyName,
		DocDate:     pd.DocDate,
		Today:       now,
	}
}

// BuildContext builds the full variable context for one document.
func BuildContext(pd *PrintDocument, company *CompanyData, userName string, now time.Time) map[string]any {
	vars := clauseVars(pd, company, now)
	custom := map[string]any{}
	for k, v := range pd.CustomFields {
		custom[k] = v
	}
	lines := make([]map[string]any, 0, len(pd.Lines))
	for _, l := range pd.Lines {
		lines = append(lines, map[string]any{
			"line_no": l.LineNo, "product_code": l.ProductCode, "product_name": l.ProductName,
			"spec": l.Spec, "unit_name": l.UnitName, "quantity": l.Quantity,
			"unit_price": l.UnitPrice, "amount": l.Amount, "remark": l.Remark,
		})
	}
	clauseItems := make([]map[string]any, 0, len(pd.Clauses))
	for _, c := range pd.Clauses {
		clauseItems = append(clauseItems, map[string]any{
			"seq_no":  c.SeqNo,
			"title":   clauses.ExpandPlaceholders(c.Title, vars),
			"content": clauses.ExpandPlaceholders(c.Content, vars),
		})
	}
	doc := map[string]any{
		"doc_no":          pd.DocNo,
		"title":           pd.Title,
		"doc_date":        pd.DocDate,
		"status":          pd.Status,
		"status_name":     statusName(pd.Status),
		"remark":          pd.Remark,
		"total_qty":       pd.TotalQty,
		"total_amount":    pd.TotalAmount,
		"total_amount_cn": rmb.AmountCN(pd.TotalAmount),
		"doc_type_name":   pd.DocTypeName,
		"doc_type_code":   pd.DocTypeCode,
		"created_by_name": pd.CreatedByName,
		"confirmed_at":    formatTimeStr(pd.ConfirmedAt),
		"voided_at":       formatTimeStr(pd.VoidedAt),
		"void_reason":     pd.VoidReason,
		"custom":          custom,
		"lines":           lines,
		"clauses":         clauseItems,
	}
	partner := map[string]any{
		"code": pd.CustomerCode, "name": pd.CustomerName, "short_name": pd.CustomerShortName,
		"contact": pd.CustomerContact, "phone": pd.CustomerPhone, "email": pd.CustomerEmail,
		"address": pd.CustomerAddress, "tax_no": pd.CustomerTaxNo,
		"bank_name": pd.CustomerBankName, "bank_account": pd.CustomerBankAccount,
		"contact_role": pd.CustomerContactRole,
	}
	employee := map[string]any{
		"name": pd.EmployeeName, "role": pd.EmployeeRole, "phone": pd.EmployeePhone,
	}
	return map[string]any{
		"company":  companyMap(company),
		"partner":  partner,
		"employee": employee,
		"document": doc,
		"page":     map[string]any{"current": "1", "total": "1"},
		"user":     map[string]any{"display_name": userName},
		"system":   map[string]any{"today": now.Format("2006-01-02"), "app_name": "DocForge 单据坊"},
	}
}

func formatTimeStr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

// BuildSampleData builds deterministic sample data for template previews.
func BuildSampleData(docTypeCode, docTypeName string, customDefs []CustomFieldLite, company *CompanyData, userName string, now time.Time) map[string]any {
	pd := &PrintDocument{
		DocNo:               sampleDocNo(docTypeCode, now),
		DocTypeCode:         docTypeCode,
		DocTypeName:         docTypeName,
		Title:               docTypeName,
		DocDate:             now,
		Status:              "CONFIRMED",
		Remark:              "示例备注：款到发货，运费另计。",
		CustomFields:        map[string]string{},
		CustomerCode:        "C0001",
		CustomerName:        "示例客户有限公司",
		CustomerShortName:   "示例客户",
		CustomerContact:     "张工",
		CustomerPhone:       "13800001234",
		CustomerEmail:       "customer@example.com",
		CustomerAddress:     "广东省深圳市南山区科技园示例路 100 号",
		CustomerTaxNo:       "91440300MA5EXAMPLE",
		CustomerBankName:    "示例银行深圳分行",
		CustomerBankAccount: "6222000011112222",
		CustomerContactRole: "采购",
		EmployeeName:        "李销售",
		EmployeeRole:        "销售",
		EmployeePhone:       "13900002222",
		CreatedByName:       userName,
		Lines: []PrintLine{
			{LineNo: 1, ProductCode: "P0001", ProductName: "不锈钢螺丝", Spec: "M4×10", UnitName: "颗", Quantity: decimal.NewFromInt(100), UnitPrice: decimal.RequireFromString("0.5"), Amount: decimal.RequireFromString("50")},
			{LineNo: 2, ProductCode: "P0002", ProductName: "铝合金支架", Spec: "AL-200", UnitName: "件", Quantity: decimal.NewFromInt(10), UnitPrice: decimal.RequireFromString("35.5"), Amount: decimal.RequireFromString("355")},
			{LineNo: 3, ProductCode: "P0003", ProductName: "安装服务", Spec: "上门安装", UnitName: "次", Quantity: decimal.NewFromInt(1), UnitPrice: decimal.RequireFromString("200"), Amount: decimal.RequireFromString("200")},
		},
		Clauses: []PrintClause{
			{SeqNo: 1, Title: "交货与验收", Content: "卖方按约定时间交货，买方应在收货后 7 日内完成验收，逾期未提出书面异议视为验收合格。"},
			{SeqNo: 2, Title: "结算方式", Content: "买方应于 {{doc.date+30d}} 前付清全部货款，逾期付款的按日计收违约金。"},
		},
	}
	pd.TotalQty = decimal.NewFromInt(111)
	pd.TotalAmount = decimal.RequireFromString("605")
	for _, def := range customDefs {
		val := def.Default
		if val == "" {
			switch def.Type {
			case "date":
				val = now.AddDate(0, 0, 30).Format("2006-01-02")
			case "number":
				val = "1"
			case "checkbox":
				val = "true"
			case "select":
				if len(def.Options) > 0 {
					val = def.Options[0]
				}
			case "textarea":
				val = "示例" + def.Label
			default:
				val = "示例" + def.Label
			}
		}
		pd.CustomFields[def.Key] = val
	}
	return BuildContext(pd, company, userName, now)
}

func sampleDocNo(docTypeCode string, now time.Time) string {
	switch strings.ToUpper(docTypeCode) {
	case "SALES_CONTRACT":
		return "HT" + now.Format("200601") + "-0001"
	case "SALES_ORDER":
		return "SO" + now.Format("20060102") + "-0001"
	case "DELIVERY_NOTE":
		return "CK" + now.Format("20060102") + "-0001"
	case "QUOTATION":
		return "BJ" + now.Format("200601") + "-0001"
	default:
		return "SAMPLE-" + now.Format("20060102") + "-0001"
	}
}

// HashString returns a sha256 hex digest of a string.
func HashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// dataURI builds a data URI from bytes and mime.
func dataURI(mime string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(data))
}
