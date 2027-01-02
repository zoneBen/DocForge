package documents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/dec"
	"docforge/server/internal/core/rmb"
	"docforge/server/internal/modules/clauses"
	"docforge/server/internal/modules/masterdata"
)

// ClauseResolver resolves default clauses for a (doc type, customer) pair.
type ClauseResolver interface {
	ResolveFor(ctx context.Context, docTypeID, customerID int64) ([]clauses.ResolvedClause, error)
}

// TemplateResolver resolves default templates and archives confirmed documents.
type TemplateResolver interface {
	ResolveDefaultTemplate(ctx context.Context, docTypeID, customerID int64) (templateID int64, version int, err error)
	ArchiveDocument(ctx context.Context, docID int64, actor audit.Actor) error
}

// Service implements document type and document operations.
type Service struct {
	store     *Store
	audit     *audit.Writer
	now       clock.Clock
	logger    *slog.Logger
	customers *masterdata.Service
	clauses   ClauseResolver
	templates TemplateResolver
}

// NewService builds the documents service.
func NewService(store *Store, now clock.Clock, auditWriter *audit.Writer, customers *masterdata.Service, logger *slog.Logger) *Service {
	if now == nil {
		now = clock.System{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{store: store, audit: auditWriter, now: now, logger: logger, customers: customers}
}

// SetClauseResolver wires the clauses service (call once at startup).
func (s *Service) SetClauseResolver(r ClauseResolver) { s.clauses = r }

// SetTemplateResolver wires the printing service (call once at startup).
func (s *Service) SetTemplateResolver(r TemplateResolver) { s.templates = r }

func (s *Service) writeAuditTx(ctx context.Context, db database.DBTX, e audit.Entry) error {
	if s.audit == nil {
		return nil
	}
	return s.audit.Write(ctx, db, audit.ActorFrom(ctx), e)
}

// ---- document types ----

var docTypeCodeRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,31}$`)
var customKeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ListDocTypes returns doc types.
func (s *Service) ListDocTypes(ctx context.Context, enabled *bool) ([]DocTypeDTO, error) {
	rows, err := s.store.ListDocTypes(ctx, enabled)
	if err != nil {
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	out := make([]DocTypeDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToDTO())
	}
	return out, nil
}

// GetDocType returns one doc type.
func (s *Service) GetDocType(ctx context.Context, id int64) (*DocTypeDTO, error) {
	row, err := s.store.GetDocType(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据类型不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	dto := row.ToDTO()
	return &dto, nil
}

func validateCustomFieldDefs(defs []CustomFieldDef) ([]CustomFieldDef, error) {
	if len(defs) > 30 {
		return nil, apperr.ValidationField("custom_fields", "自定义字段最多 30 个")
	}
	seen := map[string]bool{}
	out := make([]CustomFieldDef, 0, len(defs))
	allowedTypes := map[string]bool{"text": true, "textarea": true, "number": true, "date": true, "select": true, "checkbox": true}
	for i, def := range defs {
		def.Key = strings.TrimSpace(def.Key)
		def.Label = strings.TrimSpace(def.Label)
		def.Type = strings.ToLower(strings.TrimSpace(def.Type))
		def.Default = strings.TrimSpace(def.Default)
		prefix := fmt.Sprintf("custom_fields[%d]", i)
		if !customKeyRE.MatchString(def.Key) {
			return nil, apperr.ValidationField(prefix+".key", "字段键须以小写字母开头，仅包含小写字母、数字和下划线")
		}
		if seen[def.Key] {
			return nil, apperr.ValidationField(prefix+".key", "字段键重复: "+def.Key)
		}
		seen[def.Key] = true
		if def.Label == "" || utf8.RuneCountInString(def.Label) > 64 {
			return nil, apperr.ValidationField(prefix+".label", "字段名称不能为空且不超过 64 个字符")
		}
		if !allowedTypes[def.Type] {
			return nil, apperr.ValidationField(prefix+".type", "字段类型仅支持 text / textarea / number / date / select / checkbox")
		}
		if def.Type == "select" {
			if len(def.Options) == 0 {
				return nil, apperr.ValidationField(prefix+".options", "下拉选项不能为空")
			}
			cleaned := make([]string, 0, len(def.Options))
			for _, o := range def.Options {
				o = strings.TrimSpace(o)
				if o == "" || utf8.RuneCountInString(o) > 64 {
					return nil, apperr.ValidationField(prefix+".options", "下拉选项不能为空且不超过 64 个字符")
				}
				cleaned = append(cleaned, o)
			}
			def.Options = cleaned
		} else {
			def.Options = nil
		}
		if def.Default != "" {
			if msg := validateCustomValue(def, def.Default); msg != "" {
				return nil, apperr.ValidationField(prefix+".default", "默认值无效："+msg)
			}
		}
		out = append(out, def)
	}
	return out, nil
}

// validateCustomValue returns a Chinese error message or "" when the value is valid.
func validateCustomValue(def CustomFieldDef, value string) string {
	value = strings.TrimSpace(value)
	switch def.Type {
	case "text":
		if utf8.RuneCountInString(value) > 255 {
			return "不能超过 255 个字符"
		}
	case "textarea":
		if utf8.RuneCountInString(value) > 2000 {
			return "不能超过 2000 个字符"
		}
	case "number":
		if _, err := dec.Parse(value); err != nil {
			return "必须是数字"
		}
	case "date":
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return "日期格式须为 yyyy-MM-dd"
		}
	case "select":
		found := false
		for _, o := range def.Options {
			if o == value {
				found = true
				break
			}
		}
		if !found {
			return "必须是下拉选项之一"
		}
	case "checkbox":
		if value != "true" && value != "false" {
			return "勾选项取值无效"
		}
	}
	return ""
}

// CreateDocType creates a document type.
func (s *Service) CreateDocType(ctx context.Context, in DocTypeInput) (*DocTypeDTO, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if !docTypeCodeRE.MatchString(code) {
		return nil, apperr.ValidationField("code", "类型编码须以大写字母开头，仅包含大写字母、数字和下划线，长度 2-32")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, apperr.ValidationField("name", "类型名称不能为空且不超过 64 个字符")
	}
	rule := NumberRule{Prefix: "", DateFormat: "yyyyMMdd", Width: 4, Reset: ResetMonth}
	if in.NumberRule != nil {
		rule = *in.NumberRule
	}
	rule, err := normalizeNumberRule(rule)
	if err != nil {
		return nil, err
	}
	defs, err := validateCustomFieldDefs(in.CustomFields)
	if err != nil {
		return nil, err
	}
	schema := DefaultInfoSchema()
	if in.Schema != nil {
		schema, err = normalizeInfoSchema(*in.Schema)
		if err != nil {
			return nil, err
		}
	}
	if exists, err := s.store.DocTypeCodeExists(ctx, code, 0); err != nil {
		return nil, apperr.Internal("校验单据类型编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("单据类型编码已存在").WithField("code", "单据类型编码已存在")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	sortNo := 100
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	id, err := s.store.InsertDocType(ctx, DocTypeRow{
		Code: code, Name: name, Builtin: false, Enabled: enabled,
		NumberRule: rule, CustomFields: defs, Schema: schema, SortNo: sortNo,
	})
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("单据类型编码已存在").WithField("code", "单据类型编码已存在")
		}
		return nil, apperr.Internal("创建单据类型失败").WithCause(err)
	}
	dto, err := s.GetDocType(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionCreate, Resource: "doc_type", ResourceID: dto.ID,
			Detail: map[string]any{"code": dto.Code, "name": dto.Name},
		})
	}
	return dto, nil
}

// UpdateDocType updates a document type (code is immutable).
func (s *Service) UpdateDocType(ctx context.Context, id int64, in DocTypeInput) (*DocTypeDTO, error) {
	row, err := s.store.GetDocType(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据类型不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	if code := strings.ToUpper(strings.TrimSpace(in.Code)); code != "" && code != row.Code {
		return nil, apperr.ValidationField("code", "单据类型编码创建后不可修改")
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		if utf8.RuneCountInString(name) > 64 {
			return nil, apperr.ValidationField("name", "类型名称不能超过 64 个字符")
		}
		row.Name = name
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	if in.NumberRule != nil {
		rule, err := normalizeNumberRule(*in.NumberRule)
		if err != nil {
			return nil, err
		}
		row.NumberRule = rule
	}
	if in.CustomFields != nil {
		defs, err := validateCustomFieldDefs(in.CustomFields)
		if err != nil {
			return nil, err
		}
		row.CustomFields = defs
	}
	if in.Schema != nil {
		schema, err := normalizeInfoSchema(*in.Schema)
		if err != nil {
			return nil, err
		}
		row.Schema = schema
	}
	if in.SortNo != nil {
		row.SortNo = *in.SortNo
	}
	if err := s.store.UpdateDocType(ctx, *row); err != nil {
		return nil, apperr.Internal("更新单据类型失败").WithCause(err)
	}
	dto, err := s.GetDocType(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionUpdate, Resource: "doc_type", ResourceID: dto.ID,
			Detail: map[string]any{"code": dto.Code, "name": dto.Name, "enabled": dto.Enabled},
		})
	}
	return dto, nil
}

// DeleteDocType soft-deletes a custom doc type without documents.
func (s *Service) DeleteDocType(ctx context.Context, id int64) error {
	row, err := s.store.GetDocType(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("单据类型不存在")
		}
		return apperr.Internal("查询单据类型失败").WithCause(err)
	}
	if row.Builtin {
		return apperr.Conflict("内置单据类型不可删除，只能停用")
	}
	has, err := s.store.DocTypeHasDocuments(ctx, id)
	if err != nil {
		return apperr.Internal("校验单据引用失败").WithCause(err)
	}
	if has {
		return apperr.Conflict("该单据类型已有单据，只能停用，不能删除")
	}
	if err := s.store.SoftDeleteDocType(ctx, id); err != nil {
		return apperr.Internal("删除单据类型失败").WithCause(err)
	}
	if s.audit != nil {
		_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionDelete, Resource: "doc_type", ResourceID: itoa(id), Detail: map[string]any{"code": row.Code},
		})
	}
	return nil
}

// PreviewNextNumber returns the next document number without consuming it.
func (s *Service) PreviewNextNumber(ctx context.Context, id int64) (string, error) {
	row, err := s.store.GetDocType(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", apperr.NotFound("单据类型不存在")
		}
		return "", apperr.Internal("查询单据类型失败").WithCause(err)
	}
	number, err := s.store.PreviewNextNumber(ctx, row.ID, row.NumberRule, todayDate())
	if err != nil {
		return "", apperr.Internal("生成单号预览失败").WithCause(err)
	}
	return number, nil
}

// CustomerDefaults resolves customer snapshot, template and clauses for a new document.
func (s *Service) CustomerDefaults(ctx context.Context, docTypeID, customerID int64) (*DefaultsDTO, error) {
	if _, err := s.store.GetDocType(ctx, docTypeID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据类型不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	cust, err := s.customers.GetCustomer(ctx, customerID)
	if err != nil {
		return nil, err
	}
	out := &DefaultsDTO{
		Clauses: []DocumentClauseDTO{},
		CustomerSnapshot: CustomerSnapshot{
			Code: cust.Code, Name: cust.Name, ShortName: cust.ShortName, Contact: cust.Contact,
			Phone: cust.Phone, Email: cust.Email, Address: cust.Address, TaxNo: cust.TaxNo,
			BankName: cust.BankName, BankAccount: cust.BankAccount,
		},
	}
	if s.templates != nil {
		if tid, ver, err := s.templates.ResolveDefaultTemplate(ctx, docTypeID, customerID); err == nil && tid > 0 {
			out.TemplateID = itoa(tid)
			out.TemplateVersion = ver
		}
	}
	if s.clauses != nil {
		resolved, err := s.clauses.ResolveFor(ctx, docTypeID, customerID)
		if err != nil {
			return nil, err
		}
		for i, rc := range resolved {
			item := DocumentClauseDTO{SeqNo: i + 1, Title: rc.Title, Content: rc.Content}
			if rc.ClauseID != nil && *rc.ClauseID > 0 {
				item.ClauseID = itoa(*rc.ClauseID)
			}
			out.Clauses = append(out.Clauses, item)
		}
	}
	if emps, err := s.customers.ListCustomerEmployees(ctx, customerID); err == nil {
		out.CustomerEmployees = emps
	}
	return out, nil
}

// ---- helpers ----

func todayDate() time.Time {
	y, m, d := time.Now().In(time.Local).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func parseDocDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, apperr.ValidationField("doc_date", "单据日期格式须为 yyyy-MM-dd")
	}
	return t, nil
}

// lineBuildResult carries computed lines and totals.
type lineBuildResult struct {
	Lines       []LineRow
	TotalQty    dec.D
	TotalAmount dec.D
}

// buildLines validates and normalizes input lines, computes amounts and totals.
// requested is the product info cache; it is filled on demand.
func (s *Service) buildLines(ctx context.Context, inputs []DocumentLineInput, allowedDisabledProducts map[int64]bool) (*lineBuildResult, error) {
	if len(inputs) > 500 {
		return nil, apperr.Validation("明细行不能超过 500 行")
	}
	res := &lineBuildResult{Lines: make([]LineRow, 0, len(inputs))}
	totalQty := dec.D{}
	totalAmount := dec.D{}
	productCache := map[int64]*ProductInfo{}
	var fieldErrs []apperr.FieldError

	for i, in := range inputs {
		prefix := fmt.Sprintf("lines[%d]", i)
		line := LineRow{
			LineNo:      i + 1,
			ProductCode: strings.TrimSpace(in.ProductCode),
			ProductName: strings.TrimSpace(in.ProductName),
			Spec:        strings.TrimSpace(in.Spec),
			UnitName:    strings.TrimSpace(in.UnitName),
			Remark:      strings.TrimSpace(in.Remark),
		}
		if pid := strings.TrimSpace(in.ProductID); pid != "" {
			id, err := parseID(pid)
			if err != nil {
				fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_id", Message: "商品 ID 无效"})
				continue
			}
			line.ProductID = id
			info, ok := productCache[id]
			if !ok {
				p, err := s.store.GetProduct(ctx, id)
				if err != nil {
					if errors.Is(err, ErrNotFound) {
						fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_id", Message: "商品不存在"})
						continue
					}
					return nil, apperr.Internal("查询商品失败").WithCause(err)
				}
				productCache[id] = p
				info = p
			}
			if !info.Enabled && !allowedDisabledProducts[id] {
				fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_id", Message: "商品「" + info.Name + "」已停用"})
				continue
			}
			if line.ProductCode == "" {
				line.ProductCode = info.Code
			}
			if line.ProductName == "" {
				line.ProductName = info.Name
			}
			if line.Spec == "" {
				line.Spec = info.Spec
			}
			if line.UnitName == "" {
				line.UnitName = info.Unit
			}
		}
		if utf8.RuneCountInString(line.ProductCode) > 64 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_code", Message: "商品编码不能超过 64 个字符"})
		}
		if utf8.RuneCountInString(line.ProductName) > 128 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_name", Message: "商品名称不能超过 128 个字符"})
		}
		if utf8.RuneCountInString(line.Spec) > 128 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".spec", Message: "规格不能超过 128 个字符"})
		}
		if utf8.RuneCountInString(line.UnitName) > 32 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_name", Message: "单位不能超过 32 个字符"})
		}
		if utf8.RuneCountInString(line.Remark) > 500 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".remark", Message: "行备注不能超过 500 个字符"})
		}
		qty := in.Quantity.Plain()
		price := in.UnitPrice.Plain()
		if qty.IsNegative() {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".quantity", Message: "数量不能为负数"})
		} else if !qty.Equal(qty.Round(4)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".quantity", Message: "数量最多 4 位小数"})
		} else if qty.GreaterThan(decimal.NewFromInt(1_000_000_000_000)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".quantity", Message: "数量过大"})
		}
		if price.IsNegative() {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_price", Message: "单价不能为负数"})
		} else if !price.Equal(price.Round(4)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_price", Message: "单价最多 4 位小数"})
		} else if price.GreaterThan(decimal.NewFromInt(1_000_000_000_000)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_price", Message: "单价过大"})
		}
		line.Quantity = dec.NewD(dec.Round(qty, 4))
		line.UnitPrice = dec.NewD(dec.Round(price, 4))
		line.Amount = dec.NewD(dec.Amount(line.Quantity.Plain(), line.UnitPrice.Plain()))
		totalQty = dec.NewD(dec.Round(totalQty.Plain().Add(line.Quantity.Plain()), 4))
		totalAmount = dec.NewD(dec.Round(totalAmount.Plain().Add(line.Amount.Plain()), 2))
		res.Lines = append(res.Lines, line)
	}
	if len(fieldErrs) > 0 {
		return nil, apperr.Validation("明细数据有误").WithFields(fieldErrs)
	}
	res.TotalQty = totalQty
	res.TotalAmount = totalAmount
	return res, nil
}

// buildClauses normalizes clause snapshot inputs.
func buildClauses(inputs []DocumentClauseInput, strict bool) ([]ClauseRow, error) {
	if len(inputs) > 100 {
		return nil, apperr.Validation("条款不能超过 100 条")
	}
	var fieldErrs []apperr.FieldError
	out := make([]ClauseRow, 0, len(inputs))
	for i, in := range inputs {
		prefix := fmt.Sprintf("clauses[%d]", i)
		title := strings.TrimSpace(in.Title)
		content := strings.TrimSpace(in.Content)
		if title == "" && content == "" {
			continue
		}
		if utf8.RuneCountInString(title) > 128 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".title", Message: "条款标题不能超过 128 个字符"})
		}
		if content == "" && strict {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".content", Message: "条款内容不能为空"})
		}
		if utf8.RuneCountInString(content) > 10000 {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".content", Message: "条款内容不能超过 10000 个字符"})
		}
		var cid int64
		if raw := strings.TrimSpace(in.ClauseID); raw != "" {
			if id, err := parseID(raw); err == nil {
				cid = id
			}
		}
		out = append(out, ClauseRow{ClauseID: cid, SeqNo: len(out) + 1, Title: title, Content: content})
	}
	if len(fieldErrs) > 0 {
		return nil, apperr.Validation("条款数据有误").WithFields(fieldErrs)
	}
	return out, nil
}

// normalizeCustomFields validates values against the doc type definitions.
func normalizeCustomFields(defs []CustomFieldDef, values map[string]string, applyDefaults bool, strictRequired bool) (map[string]string, error) {
	out := map[string]string{}
	var fieldErrs []apperr.FieldError
	defKeys := map[string]bool{}
	for _, def := range defs {
		defKeys[def.Key] = true
		val, present := values[def.Key]
		val = strings.TrimSpace(val)
		if !present && applyDefaults && def.Default != "" {
			val = def.Default
		}
		if val != "" {
			if msg := validateCustomValue(def, val); msg != "" {
				fieldErrs = append(fieldErrs, apperr.FieldError{Field: "custom_fields." + def.Key, Message: def.Label + msg})
				continue
			}
		}
		if strictRequired && def.Required && val == "" {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: "custom_fields." + def.Key, Message: "请填写「" + def.Label + "」"})
		}
		out[def.Key] = val
	}
	_ = defKeys
	if len(fieldErrs) > 0 {
		return nil, apperr.Validation("自定义字段有误").WithFields(fieldErrs)
	}
	return out, nil
}

// ---- DTO conversion ----

func toLineDTOs(lines []LineRow) []DocumentLineDTO {
	out := make([]DocumentLineDTO, 0, len(lines))
	for _, l := range lines {
		dto := DocumentLineDTO{
			LineNo:      l.LineNo,
			ProductCode: l.ProductCode,
			ProductName: l.ProductName,
			Spec:        l.Spec,
			UnitName:    l.UnitName,
			Quantity:    l.Quantity.String(),
			UnitPrice:   l.UnitPrice.String(),
			Amount:      l.Amount.String(),
			Remark:      l.Remark,
		}
		if l.ProductID > 0 {
			dto.ProductID = itoa(l.ProductID)
		}
		out = append(out, dto)
	}
	return out
}

func toClauseDTOs(clauses []ClauseRow) []DocumentClauseDTO {
	out := make([]DocumentClauseDTO, 0, len(clauses))
	for i, c := range clauses {
		seq := c.SeqNo
		if seq <= 0 {
			seq = i + 1
		}
		dto := DocumentClauseDTO{SeqNo: seq, Title: c.Title, Content: c.Content}
		if c.ClauseID > 0 {
			dto.ClauseID = itoa(c.ClauseID)
		}
		out = append(out, dto)
	}
	return out
}

func toDocumentDTO(d *DocumentRow, lines []LineRow, clauses []ClauseRow, includeLines, includeClauses bool) DocumentDTO {
	dto := DocumentDTO{
		ID:                  itoa(d.ID),
		DocNo:               d.DocNo,
		DocTypeID:           itoa(d.DocTypeID),
		DocTypeCode:         d.DocTypeCode,
		DocTypeName:         d.DocTypeName,
		CustomerID:          itoa(d.CustomerID),
		Status:              d.Status,
		Title:               d.Title,
		DocDate:             d.DocDate.Format("2006-01-02"),
		CustomerCode:        d.CustomerCode,
		CustomerName:        d.CustomerName,
		CustomerShortName:   d.CustomerShortName,
		CustomerContact:     d.CustomerContact,
		CustomerPhone:       d.CustomerPhone,
		CustomerEmail:       d.CustomerEmail,
		CustomerAddress:     d.CustomerAddress,
		CustomerTaxNo:       d.CustomerTaxNo,
		CustomerBankName:    d.CustomerBankName,
		CustomerBankAccount: d.CustomerBankAccount,
		CustomerContactRole: d.CustomerContactRole,
		EmployeeName:        d.EmployeeName,
		EmployeeRole:        d.EmployeeRole,
		EmployeePhone:       d.EmployeePhone,
		TotalQty:            d.TotalQty.String(),
		TotalAmount:         d.TotalAmount.String(),
		TotalAmountCn:       rmb.AmountCN(d.TotalAmount.Plain()),
		Remark:              d.Remark,
		CustomFields:        d.CustomFields,
		ConfirmedBy:         zeroEmpty(d.ConfirmedBy),
		ConfirmedByName:     d.ConfirmedByName,
		VoidedBy:            zeroEmpty(d.VoidedBy),
		VoidedByName:        d.VoidedByName,
		VoidReason:          d.VoidReason,
		CreatedBy:           zeroEmpty(d.CreatedBy),
		CreatedByName:       d.CreatedByName,
		CreatedAt:           d.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:           d.UpdatedAt.UTC().Format(time.RFC3339),
		RowVersion:          d.RowVersion,
		Editable:            d.Status == StatusDraft,
	}
	if d.TemplateID > 0 {
		dto.TemplateID = itoa(d.TemplateID)
	}
	if d.EmployeeID > 0 {
		dto.EmployeeID = itoa(d.EmployeeID)
	}
	if d.CustomerEmployeeID > 0 {
		dto.CustomerEmployeeID = itoa(d.CustomerEmployeeID)
	}
	dto.TemplateVersion = d.TemplateVersion
	if d.ConfirmedAt != nil {
		dto.ConfirmedAt = d.ConfirmedAt.UTC().Format(time.RFC3339)
	}
	if d.VoidedAt != nil {
		dto.VoidedAt = d.VoidedAt.UTC().Format(time.RFC3339)
	}
	if dto.CustomFields == nil {
		dto.CustomFields = map[string]string{}
	}
	if includeLines {
		dto.Lines = toLineDTOs(lines)
	}
	if includeClauses {
		dto.Clauses = toClauseDTOs(clauses)
	}
	return dto
}

func zeroEmpty(v int64) string {
	if v <= 0 {
		return ""
	}
	return itoa(v)
}

func parseID(raw string) (int64, error) {
	return parseIDStrict(raw)
}

func parseIDStrict(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q", raw)
	}
	return id, nil
}

// applyCustomerEmployee copies the selected customer employee/contact onto the
// document snapshot (contact, phone, email and role).
func applyCustomerEmployee(doc *DocumentRow, e *customerEmployeeLite) {
	doc.CustomerEmployeeID = e.ID
	doc.CustomerContact = e.Name
	if strings.TrimSpace(e.Phone) != "" {
		doc.CustomerPhone = e.Phone
	}
	if strings.TrimSpace(e.Email) != "" {
		doc.CustomerEmail = e.Email
	}
	doc.CustomerContactRole = e.Role
}

// resolveCustomerEmployeeForCreate picks the explicit customer employee when
// given, otherwise falls back to the customer's primary/first enabled contact.
func (s *Service) resolveCustomerEmployeeForCreate(ctx context.Context, doc *DocumentRow, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		ceid, err := parseID(raw)
		if err != nil {
			return apperr.ValidationField("customer_employee_id", "客户联系人 ID 无效")
		}
		emp, err := s.store.GetCustomerEmployeeLite(ctx, ceid)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return apperr.ValidationField("customer_employee_id", "客户联系人不存在")
			}
			return apperr.Internal("查询客户联系人失败").WithCause(err)
		}
		if emp.CustomerID != doc.CustomerID {
			return apperr.ValidationField("customer_employee_id", "客户联系人不属于所选客户")
		}
		if !emp.Enabled {
			return apperr.ValidationField("customer_employee_id", "客户联系人已停用")
		}
		applyCustomerEmployee(doc, emp)
		return nil
	}
	list, err := s.store.ListCustomerEmployeesLite(ctx, doc.CustomerID)
	if err != nil {
		return nil // non-fatal: snapshot keeps the customer master contact
	}
	for i := range list {
		if list[i].Enabled {
			applyCustomerEmployee(doc, &list[i])
			break
		}
	}
	return nil
}

// resolveCustomerEmployeeForUpdate applies the customer employee selection on
// save. A nil/omitted selection keeps the current employee for the same
// customer (or picks the new customer's primary after switching customer).
func (s *Service) resolveCustomerEmployeeForUpdate(ctx context.Context, doc *DocumentRow, existing *DocumentRow, customerChanged bool, selection *string) error {
	if selection != nil {
		raw := strings.TrimSpace(*selection)
		if raw == "" {
			doc.CustomerEmployeeID = 0
			doc.CustomerContactRole = ""
			return nil // snapshot already refreshed from customer master
		}
		ceid, err := parseID(raw)
		if err != nil {
			return apperr.ValidationField("customer_employee_id", "客户联系人 ID 无效")
		}
		emp, err := s.store.GetCustomerEmployeeLite(ctx, ceid)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return apperr.ValidationField("customer_employee_id", "客户联系人不存在")
			}
			return apperr.Internal("查询客户联系人失败").WithCause(err)
		}
		if emp.CustomerID != doc.CustomerID {
			return apperr.ValidationField("customer_employee_id", "客户联系人不属于所选客户")
		}
		if !emp.Enabled && ceid != existing.CustomerEmployeeID {
			return apperr.ValidationField("customer_employee_id", "客户联系人已停用")
		}
		applyCustomerEmployee(doc, emp)
		return nil
	}
	if customerChanged {
		list, err := s.store.ListCustomerEmployeesLite(ctx, doc.CustomerID)
		if err == nil {
			for i := range list {
				if list[i].Enabled {
					applyCustomerEmployee(doc, &list[i])
					break
				}
			}
		}
		return nil
	}
	if existing.CustomerEmployeeID > 0 {
		if emp, err := s.store.GetCustomerEmployeeLite(ctx, existing.CustomerEmployeeID); err == nil && emp.CustomerID == doc.CustomerID {
			applyCustomerEmployee(doc, emp)
		} else {
			doc.CustomerEmployeeID = 0
			doc.CustomerContactRole = ""
		}
	}
	return nil
}

// resolveEmployeeForUpdate keeps or replaces our-side employee snapshot.
func (s *Service) resolveEmployeeForUpdate(ctx context.Context, doc *DocumentRow, existing *DocumentRow, selection *string) error {
	if selection == nil {
		doc.EmployeeID = existing.EmployeeID
		doc.EmployeeName = existing.EmployeeName
		doc.EmployeeRole = existing.EmployeeRole
		doc.EmployeePhone = existing.EmployeePhone
		return nil
	}
	raw := strings.TrimSpace(*selection)
	if raw == "" {
		doc.EmployeeID = 0
		doc.EmployeeName = ""
		doc.EmployeeRole = ""
		doc.EmployeePhone = ""
		return nil
	}
	eid, err := parseID(raw)
	if err != nil {
		return apperr.ValidationField("employee_id", "员工 ID 无效")
	}
	emp, err := s.store.GetEmployeeLite(ctx, eid)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.ValidationField("employee_id", "员工不存在")
		}
		return apperr.Internal("查询员工失败").WithCause(err)
	}
	if !emp.Enabled && eid != existing.EmployeeID {
		return apperr.ValidationField("employee_id", "员工已停用")
	}
	doc.EmployeeID = emp.ID
	doc.EmployeeName = emp.Name
	doc.EmployeeRole = emp.Role
	doc.EmployeePhone = emp.Phone
	return nil
}

// resolveEmployeeForCreate sets our-side employee snapshot for a new document.
func (s *Service) resolveEmployeeForCreate(ctx context.Context, doc *DocumentRow, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	eid, err := parseID(raw)
	if err != nil {
		return apperr.ValidationField("employee_id", "员工 ID 无效")
	}
	emp, err := s.store.GetEmployeeLite(ctx, eid)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.ValidationField("employee_id", "员工不存在")
		}
		return apperr.Internal("查询员工失败").WithCause(err)
	}
	if !emp.Enabled {
		return apperr.ValidationField("employee_id", "员工已停用")
	}
	doc.EmployeeID = emp.ID
	doc.EmployeeName = emp.Name
	doc.EmployeeRole = emp.Role
	doc.EmployeePhone = emp.Phone
	return nil
}
