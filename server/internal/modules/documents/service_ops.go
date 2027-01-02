package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/dec"
	"docforge/server/internal/modules/clauses"
	"docforge/server/internal/modules/masterdata"
)

// ---- helpers ----

func (s *Service) loadCustomer(ctx context.Context, id int64) (*masterdata.CustomerDTO, error) {
	cust, err := s.customers.GetCustomer(ctx, id)
	if err != nil {
		if e, ok := apperr.As(err); ok && e.Code == apperr.CodeNotFound {
			return nil, nil
		}
		return nil, err
	}
	return cust, nil
}

func snapshotFrom(c *masterdata.CustomerDTO) CustomerSnapshot {
	return CustomerSnapshot{
		Code: c.Code, Name: c.Name, ShortName: c.ShortName, Contact: c.Contact, Phone: c.Phone,
		Email: c.Email, Address: c.Address, TaxNo: c.TaxNo, BankName: c.BankName, BankAccount: c.BankAccount,
	}
}

func applySnapshot(d *DocumentRow, s CustomerSnapshot) {
	d.CustomerCode = s.Code
	d.CustomerName = s.Name
	d.CustomerShortName = s.ShortName
	d.CustomerContact = s.Contact
	d.CustomerPhone = s.Phone
	d.CustomerEmail = s.Email
	d.CustomerAddress = s.Address
	d.CustomerTaxNo = s.TaxNo
	d.CustomerBankName = s.BankName
	d.CustomerBankAccount = s.BankAccount
}

func clausesFromResolved(resolved []clauses.ResolvedClause) []ClauseRow {
	out := make([]ClauseRow, 0, len(resolved))
	for _, rc := range resolved {
		var cid int64
		if rc.ClauseID != nil {
			cid = *rc.ClauseID
		}
		out = append(out, ClauseRow{ClauseID: cid, SeqNo: len(out) + 1, Title: rc.Title, Content: rc.Content})
	}
	return out
}

// resolveTemplateForCreate validates an explicit template or resolves the default.
func (s *Service) resolveTemplateForCreate(ctx context.Context, docTypeID, customerID int64, templateIDStr string) (int64, int, error) {
	if raw := strings.TrimSpace(templateIDStr); raw != "" {
		id, err := parseID(raw)
		if err != nil {
			return 0, 0, apperr.ValidationField("template_id", "模板 ID 无效")
		}
		tpl, err := s.store.GetTemplate(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return 0, 0, apperr.ValidationField("template_id", "模板不存在")
			}
			return 0, 0, apperr.Internal("查询模板失败").WithCause(err)
		}
		if tpl.DocTypeID != docTypeID {
			return 0, 0, apperr.ValidationField("template_id", "模板不属于当前单据类型")
		}
		if tpl.Status != "ACTIVE" {
			return 0, 0, apperr.ValidationField("template_id", "模板未发布，不能用于单据")
		}
		return tpl.ID, tpl.Version, nil
	}
	if s.templates == nil {
		return 0, 0, nil
	}
	id, ver, err := s.templates.ResolveDefaultTemplate(ctx, docTypeID, customerID)
	if err != nil {
		return 0, 0, err
	}
	return id, ver, nil
}

func (s *Service) upsertMemory(ctx context.Context, tx *sql.Tx, customerID, docID, userID int64, lines []LineRow, at time.Time) error {
	for _, l := range lines {
		if l.ProductID <= 0 {
			continue
		}
		up := masterdata.MemoryUpsert{
			CustomerID: customerID,
			ProductID:  l.ProductID,
			DocID:      docID,
			UserID:     userID,
			UnitPrice:  l.UnitPrice,
			Remark:     l.Remark,
			At:         at,
		}
		if err := s.customers.UpsertMemoryTx(ctx, tx, up); err != nil {
			return err
		}
	}
	return nil
}

func actorUserID(ctx context.Context) int64 {
	if a := audit.ActorFrom(ctx); a.UserID > 0 {
		return a.UserID
	}
	return 0
}

// ---- list / get ----

// ListDocuments returns paged document headers.
func (s *Service) ListDocuments(ctx context.Context, f ListFilter, offset, limit int) ([]DocumentDTO, int64, error) {
	if f.Status != "" {
		switch f.Status {
		case StatusDraft, StatusConfirmed, StatusVoid:
		default:
			return nil, 0, apperr.Validation("status 参数无效")
		}
	}
	for _, d := range []struct{ name, val string }{{"date_from", f.DateFrom}, {"date_to", f.DateTo}} {
		if d.val != "" {
			if _, err := time.Parse("2006-01-02", d.val); err != nil {
				return nil, 0, apperr.Validation(d.name + " 日期格式须为 yyyy-MM-dd")
			}
		}
	}
	f.Q = strings.TrimSpace(f.Q)
	rows, total, err := s.store.ListDocuments(ctx, f, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询单据失败").WithCause(err)
	}
	out := make([]DocumentDTO, 0, len(rows))
	for i := range rows {
		out = append(out, toDocumentDTO(&rows[i], nil, nil, false, false))
	}
	return out, total, nil
}

// GetDocument returns the full document detail.
func (s *Service) GetDocument(ctx context.Context, id int64) (*DocumentDTO, error) {
	doc, err := s.store.GetDocument(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	lines, err := s.store.GetLines(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据明细失败").WithCause(err)
	}
	clauseRows, err := s.store.GetClauses(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据条款失败").WithCause(err)
	}
	dto := toDocumentDTO(doc, lines, clauseRows, true, true)
	return &dto, nil
}

// ---- create / update / delete ----

// CreateDocument creates a DRAFT with auto number, customer snapshot, default template and default clauses.
func (s *Service) CreateDocument(ctx context.Context, in CreateDocumentInput) (*DocumentDTO, error) {
	docTypeID, err := parseID(in.DocTypeID)
	if err != nil {
		return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
	}
	docType, err := s.store.GetDocType(ctx, docTypeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.ValidationField("doc_type_id", "单据类型不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	if !docType.Enabled {
		return nil, apperr.ValidationField("doc_type_id", "单据类型已停用，无法新建单据")
	}
	customerID, err := parseID(in.CustomerID)
	if err != nil {
		return nil, apperr.ValidationField("customer_id", "请选择客户")
	}
	cust, err := s.loadCustomer(ctx, customerID)
	if err != nil {
		return nil, err
	}
	if cust == nil {
		return nil, apperr.ValidationField("customer_id", "客户不存在")
	}
	if !cust.Enabled {
		return nil, apperr.ValidationField("customer_id", "客户已停用，无法新建单据")
	}
	docDate := todayDate()
	if strings.TrimSpace(in.DocDate) != "" {
		docDate, err = parseDocDate(in.DocDate)
		if err != nil {
			return nil, err
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = docType.Name
	}
	if utf8.RuneCountInString(title) > 128 {
		return nil, apperr.ValidationField("title", "单据标题不能超过 128 个字符")
	}
	remark := strings.TrimSpace(in.Remark)
	if utf8.RuneCountInString(remark) > 1000 {
		return nil, apperr.ValidationField("remark", "备注不能超过 1000 个字符")
	}
	custom, err := normalizeCustomFields(docType.CustomFields, in.CustomFields, true, false)
	if err != nil {
		return nil, err
	}
	templateID, templateVersion, err := s.resolveTemplateForCreate(ctx, docType.ID, customerID, in.TemplateID)
	if err != nil {
		return nil, err
	}
	var clauseRows []ClauseRow
	if in.Clauses != nil {
		clauseRows, err = buildClauses(in.Clauses, false)
		if err != nil {
			return nil, err
		}
	} else if s.clauses != nil {
		resolved, err := s.clauses.ResolveFor(ctx, docType.ID, customerID)
		if err != nil {
			return nil, err
		}
		clauseRows = clausesFromResolved(resolved)
	}
	lineRes, err := s.buildLines(ctx, in.Lines, nil)
	if err != nil {
		return nil, err
	}

	doc := &DocumentRow{
		DocTypeID:       docType.ID,
		CustomerID:      customerID,
		TemplateID:      templateID,
		TemplateVersion: templateVersion,
		Title:           title,
		DocDate:         docDate,
		Status:          StatusDraft,
		TotalQty:        lineRes.TotalQty,
		TotalAmount:     lineRes.TotalAmount,
		Remark:          remark,
		CustomFields:    custom,
		CreatedBy:       actorUserID(ctx),
		CreatedByName:   actorName(ctx),
	}
	applySnapshot(doc, snapshotFrom(cust))
	if err := s.resolveEmployeeForCreate(ctx, doc, in.EmployeeID); err != nil {
		return nil, err
	}
	if err := s.resolveCustomerEmployeeForCreate(ctx, doc, in.CustomerEmployeeID); err != nil {
		return nil, err
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("创建单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	docNo, err := s.store.NextNumber(ctx, tx, docType.ID, docType.NumberRule, docDate)
	if err != nil {
		return nil, apperr.Internal("生成单号失败").WithCause(err)
	}
	doc.DocNo = docNo
	id, err := s.store.InsertDocument(ctx, tx, doc)
	if err != nil {
		return nil, apperr.Internal("保存单据失败").WithCause(err)
	}
	if err := s.store.ReplaceLines(ctx, tx, id, lineRes.Lines); err != nil {
		return nil, apperr.Internal("保存单据明细失败").WithCause(err)
	}
	if err := s.store.ReplaceClauses(ctx, tx, id, clauseRows); err != nil {
		return nil, apperr.Internal("保存单据条款失败").WithCause(err)
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionCreate, Resource: "biz_document", ResourceID: itoa(id),
		Detail: map[string]any{"doc_no": docNo, "doc_type": docType.Code, "customer_id": customerID},
	}); err != nil {
		return nil, apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("创建单据失败").WithCause(err)
	}
	return s.GetDocument(ctx, id)
}

// UpdateDocument saves a DRAFT (full header/lines/clauses replacement, optimistic lock).
func (s *Service) UpdateDocument(ctx context.Context, id int64, in UpdateDocumentInput) (*DocumentDTO, error) {
	existing, err := s.store.GetDocument(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	if existing.Status != StatusDraft {
		return nil, apperr.InvalidState("仅草稿状态的单据可以修改")
	}
	if in.RowVersion != existing.RowVersion {
		return nil, apperr.VersionConflict("单据已被其他人修改，请刷新后重试")
	}
	docType, err := s.store.GetDocType(ctx, existing.DocTypeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.InvalidState("单据类型已不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}

	doc := *existing
	if t := strings.TrimSpace(in.Title); t != "" {
		if utf8.RuneCountInString(t) > 128 {
			return nil, apperr.ValidationField("title", "单据标题不能超过 128 个字符")
		}
		doc.Title = t
	}
	if strings.TrimSpace(in.DocDate) != "" {
		docDate, err := parseDocDate(in.DocDate)
		if err != nil {
			return nil, err
		}
		doc.DocDate = docDate
	}
	if cid := strings.TrimSpace(in.CustomerID); cid != "" {
		newID, err := parseID(cid)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "客户 ID 无效")
		}
		if newID != existing.CustomerID {
			cust, err := s.loadCustomer(ctx, newID)
			if err != nil {
				return nil, err
			}
			if cust == nil {
				return nil, apperr.ValidationField("customer_id", "客户不存在")
			}
			if !cust.Enabled {
				return nil, apperr.ValidationField("customer_id", "客户已停用，不能用于单据")
			}
			doc.CustomerID = newID
		}
	}
	// Refresh the customer snapshot on every save (customers may have been edited).
	cust, err := s.loadCustomer(ctx, doc.CustomerID)
	if err != nil {
		return nil, err
	}
	if cust == nil {
		return nil, apperr.ValidationField("customer_id", "客户不存在")
	}
	applySnapshot(&doc, snapshotFrom(cust))
	customerChanged := doc.CustomerID != existing.CustomerID
	if err := s.resolveEmployeeForUpdate(ctx, &doc, existing, in.EmployeeID); err != nil {
		return nil, err
	}
	if err := s.resolveCustomerEmployeeForUpdate(ctx, &doc, existing, customerChanged, in.CustomerEmployeeID); err != nil {
		return nil, err
	}

	if raw := strings.TrimSpace(in.TemplateID); raw != "" {
		tid, err := parseID(raw)
		if err != nil {
			return nil, apperr.ValidationField("template_id", "模板 ID 无效")
		}
		if tid != existing.TemplateID {
			tpl, err := s.store.GetTemplate(ctx, tid)
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					return nil, apperr.ValidationField("template_id", "模板不存在")
				}
				return nil, apperr.Internal("查询模板失败").WithCause(err)
			}
			if tpl.DocTypeID != doc.DocTypeID {
				return nil, apperr.ValidationField("template_id", "模板不属于当前单据类型")
			}
			if tpl.Status != "ACTIVE" {
				return nil, apperr.ValidationField("template_id", "模板未发布，不能用于单据")
			}
			doc.TemplateID = tpl.ID
			doc.TemplateVersion = tpl.Version
		}
	}
	remark := strings.TrimSpace(in.Remark)
	if utf8.RuneCountInString(remark) > 1000 {
		return nil, apperr.ValidationField("remark", "备注不能超过 1000 个字符")
	}
	doc.Remark = remark

	if in.CustomFields != nil {
		custom, err := normalizeCustomFields(docType.CustomFields, in.CustomFields, false, false)
		if err != nil {
			return nil, err
		}
		doc.CustomFields = custom
	} else {
		// Re-normalize existing values against the current definitions.
		custom, err := normalizeCustomFields(docType.CustomFields, existing.CustomFields, false, false)
		if err != nil {
			return nil, err
		}
		doc.CustomFields = custom
	}

	existingLines, err := s.store.GetLines(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据明细失败").WithCause(err)
	}
	allowedDisabled := map[int64]bool{}
	for _, l := range existingLines {
		if l.ProductID > 0 {
			allowedDisabled[l.ProductID] = true
		}
	}
	var lineRes *lineBuildResult
	if in.Lines != nil {
		lineRes, err = s.buildLines(ctx, in.Lines, allowedDisabled)
		if err != nil {
			return nil, err
		}
	} else {
		// Keep existing lines, recompute totals.
		lineRes = &lineBuildResult{Lines: existingLines}
		for i := range existingLines {
			qty := existingLines[i].Quantity.Plain()
			price := existingLines[i].UnitPrice.Plain()
			lineRes.Lines[i].Amount = dec.NewD(dec.Amount(qty, price))
			lineRes.TotalQty = dec.NewD(dec.Round(lineRes.TotalQty.Plain().Add(qty), 4))
			lineRes.TotalAmount = dec.NewD(dec.Round(lineRes.TotalAmount.Plain().Add(lineRes.Lines[i].Amount.Plain()), 2))
		}
	}
	doc.TotalQty = lineRes.TotalQty
	doc.TotalAmount = lineRes.TotalAmount

	var clauseRows []ClauseRow
	if in.Clauses != nil {
		clauseRows, err = buildClauses(in.Clauses, false)
		if err != nil {
			return nil, err
		}
	} else {
		clauseRows, err = s.store.GetClauses(ctx, id)
		if err != nil {
			return nil, apperr.Internal("查询单据条款失败").WithCause(err)
		}
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("保存单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	n, err := s.store.UpdateDocument(ctx, tx, &doc, in.RowVersion)
	if err != nil {
		return nil, apperr.Internal("保存单据失败").WithCause(err)
	}
	if n == 0 {
		cur, gerr := s.store.GetDocument(ctx, id)
		if gerr != nil {
			return nil, apperr.Internal("查询单据失败").WithCause(gerr)
		}
		if cur.Status != StatusDraft {
			return nil, apperr.InvalidState("仅草稿状态的单据可以修改")
		}
		return nil, apperr.VersionConflict("单据已被其他人修改，请刷新后重试")
	}
	if err := s.store.ReplaceLines(ctx, tx, id, lineRes.Lines); err != nil {
		return nil, apperr.Internal("保存单据明细失败").WithCause(err)
	}
	if err := s.store.ReplaceClauses(ctx, tx, id, clauseRows); err != nil {
		return nil, apperr.Internal("保存单据条款失败").WithCause(err)
	}
	now := s.now.Now()
	if err := s.upsertMemory(ctx, tx, doc.CustomerID, id, actorUserID(ctx), lineRes.Lines, now); err != nil {
		return nil, apperr.Internal("更新价格备注记忆失败").WithCause(err)
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionUpdate, Resource: "biz_document", ResourceID: itoa(id),
		Detail: map[string]any{"doc_no": doc.DocNo, "total_amount": doc.TotalAmount.String()},
	}); err != nil {
		return nil, apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("保存单据失败").WithCause(err)
	}
	return s.GetDocument(ctx, id)
}

// DeleteDocument soft-deletes a DRAFT (the number is not reused).
func (s *Service) DeleteDocument(ctx context.Context, id int64) error {
	if _, err := s.store.GetDocument(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("单据不存在")
		}
		return apperr.Internal("查询单据失败").WithCause(err)
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return apperr.Internal("删除单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	n, err := s.store.SoftDeleteDocument(ctx, tx, id)
	if err != nil {
		return apperr.Internal("删除单据失败").WithCause(err)
	}
	if n == 0 {
		cur, gerr := s.store.GetDocument(ctx, id)
		if gerr != nil {
			if errors.Is(gerr, ErrNotFound) {
				return apperr.NotFound("单据不存在")
			}
			return apperr.Internal("查询单据失败").WithCause(gerr)
		}
		if cur.Status != StatusDraft {
			return apperr.InvalidState("仅草稿状态的单据可以删除")
		}
		return apperr.Conflict("删除失败，请重试")
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionDelete, Resource: "biz_document", ResourceID: itoa(id), Detail: nil,
	}); err != nil {
		return apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return apperr.Internal("删除单据失败").WithCause(err)
	}
	return nil
}

// ---- confirm / void ----

// ConfirmDocument validates and locks a DRAFT, updates the price memory and archives a PDF.
func (s *Service) ConfirmDocument(ctx context.Context, id int64) (*DocumentDTO, error) {
	doc, err := s.store.GetDocument(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	if doc.Status != StatusDraft {
		return nil, apperr.InvalidState("仅草稿状态的单据可以确认")
	}
	docType, err := s.store.GetDocType(ctx, doc.DocTypeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.InvalidState("单据类型已不存在，无法确认")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	lines, err := s.store.GetLines(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据明细失败").WithCause(err)
	}
	if len(lines) == 0 {
		return nil, apperr.Validation("至少需要一行有效明细").WithField("lines", "至少需要一行有效明细")
	}
	var fieldErrs []apperr.FieldError
	totalQty := dec.D{}
	totalAmount := dec.D{}
	for i := range lines {
		l := &lines[i]
		prefix := fmt.Sprintf("lines[%d]", i)
		if strings.TrimSpace(l.ProductName) == "" {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".product_name", Message: "商品名称不能为空"})
		}
		qty := l.Quantity.Plain()
		price := l.UnitPrice.Plain()
		if !qty.IsPositive() {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".quantity", Message: "数量必须大于 0"})
		} else if !qty.Equal(qty.Round(4)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".quantity", Message: "数量最多 4 位小数"})
		}
		if price.IsNegative() {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_price", Message: "单价不能为负数"})
		} else if !price.Equal(price.Round(4)) {
			fieldErrs = append(fieldErrs, apperr.FieldError{Field: prefix + ".unit_price", Message: "单价最多 4 位小数"})
		}
		l.Amount = dec.NewD(dec.Amount(qty, price))
		totalQty = dec.NewD(dec.Round(totalQty.Plain().Add(qty), 4))
		totalAmount = dec.NewD(dec.Round(totalAmount.Plain().Add(l.Amount.Plain()), 2))
	}
	custom, err := normalizeCustomFields(docType.CustomFields, doc.CustomFields, false, true)
	if err != nil {
		if e, ok := apperr.As(err); ok {
			fieldErrs = append(fieldErrs, e.FieldErrors...)
		}
	}
	clauseRows, err := s.store.GetClauses(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据条款失败").WithCause(err)
	}
	var clauseInputs []DocumentClauseInput
	for _, c := range clauseRows {
		cid := ""
		if c.ClauseID > 0 {
			cid = itoa(c.ClauseID)
		}
		clauseInputs = append(clauseInputs, DocumentClauseInput{ClauseID: cid, Title: c.Title, Content: c.Content})
	}
	if _, err := buildClauses(clauseInputs, true); err != nil {
		if e, ok := apperr.As(err); ok {
			fieldErrs = append(fieldErrs, e.FieldErrors...)
		}
	}
	if len(fieldErrs) > 0 {
		return nil, apperr.Validation("单据校验未通过，请完善后确认").WithFields(fieldErrs)
	}
	doc.CustomFields = custom

	// Resolve the template version used for archive.
	templateID := doc.TemplateID
	templateVersion := doc.TemplateVersion
	if templateID > 0 {
		tpl, terr := s.store.GetTemplate(ctx, templateID)
		if terr != nil || tpl.Status != "ACTIVE" {
			templateID = 0
		} else {
			templateVersion = tpl.Version
		}
	}
	if templateID == 0 && s.templates != nil {
		tid, ver, rerr := s.templates.ResolveDefaultTemplate(ctx, doc.DocTypeID, doc.CustomerID)
		if rerr != nil {
			return nil, rerr
		}
		templateID, templateVersion = tid, ver
	}
	if templateID == 0 {
		return nil, apperr.Validation("该单据类型没有可用模板，请先在模板管理中发布模板").WithField("template_id", "没有可用模板")
	}

	now := s.now.Now()
	userID := actorUserID(ctx)
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("确认单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := s.store.GetDocumentForUpdate(ctx, tx, id)
	if err != nil {
		return nil, apperr.Internal("确认单据失败").WithCause(err)
	}
	if locked.Status != StatusDraft {
		return nil, apperr.InvalidState("仅草稿状态的单据可以确认")
	}
	if err := s.store.ReplaceLines(ctx, tx, id, lines); err != nil {
		return nil, apperr.Internal("保存单据明细失败").WithCause(err)
	}
	if err := s.store.MarkConfirmed(ctx, tx, id, userID, templateID, templateVersion, totalQty, totalAmount, now); err != nil {
		return nil, apperr.Internal("确认单据失败").WithCause(err)
	}
	if err := s.upsertMemory(ctx, tx, doc.CustomerID, id, userID, lines, now); err != nil {
		return nil, apperr.Internal("更新价格备注记忆失败").WithCause(err)
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionConfirm, Resource: "biz_document", ResourceID: itoa(id),
		Detail: map[string]any{"doc_no": doc.DocNo, "total_amount": totalAmount.String(), "template_id": templateID, "template_version": templateVersion},
	}); err != nil {
		return nil, apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("确认单据失败").WithCause(err)
	}

	if s.templates != nil {
		if err := s.templates.ArchiveDocument(ctx, id, audit.ActorFrom(ctx)); err != nil {
			s.logger.Warn("archive after confirm failed", "document_id", id, "error", err.Error())
		}
	}
	return s.GetDocument(ctx, id)
}

// VoidDocument voids a CONFIRMED document with a reason.
func (s *Service) VoidDocument(ctx context.Context, id int64, reason string) (*DocumentDTO, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperr.ValidationField("reason", "请填写作废原因")
	}
	if utf8.RuneCountInString(reason) > 255 {
		return nil, apperr.ValidationField("reason", "作废原因不能超过 255 个字符")
	}
	if _, err := s.store.GetDocument(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	now := s.now.Now()
	userID := actorUserID(ctx)
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("作废单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	locked, err := s.store.GetDocumentForUpdate(ctx, tx, id)
	if err != nil {
		return nil, apperr.Internal("作废单据失败").WithCause(err)
	}
	if locked.Status == StatusVoid {
		return nil, apperr.InvalidState("单据已作废")
	}
	if locked.Status != StatusConfirmed {
		return nil, apperr.InvalidState("仅已确认的单据可以作废")
	}
	if err := s.store.MarkVoid(ctx, tx, id, userID, reason, now); err != nil {
		return nil, apperr.Internal("作废单据失败").WithCause(err)
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionVoid, Resource: "biz_document", ResourceID: itoa(id),
		Detail: map[string]any{"doc_no": locked.DocNo, "reason": reason},
	}); err != nil {
		return nil, apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("作废单据失败").WithCause(err)
	}
	return s.GetDocument(ctx, id)
}

// DuplicateDocument copies header, lines and clauses into a new DRAFT with a new number and today's date.
func (s *Service) DuplicateDocument(ctx context.Context, id int64) (*DocumentDTO, error) {
	src, err := s.store.GetDocument(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	docType, err := s.store.GetDocType(ctx, src.DocTypeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Conflict("原单据类型已不存在，无法复制")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	if !docType.Enabled {
		return nil, apperr.Conflict("单据类型已停用，无法复制")
	}
	cust, err := s.loadCustomer(ctx, src.CustomerID)
	if err != nil {
		return nil, err
	}
	if cust == nil {
		return nil, apperr.Conflict("原客户已不存在，无法复制")
	}
	if !cust.Enabled {
		return nil, apperr.Conflict("客户已停用，无法复制")
	}
	srcLines, err := s.store.GetLines(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据明细失败").WithCause(err)
	}
	srcClauses, err := s.store.GetClauses(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询单据条款失败").WithCause(err)
	}
	docDate := todayDate()
	doc := &DocumentRow{
		DocTypeID:     src.DocTypeID,
		CustomerID:    src.CustomerID,
		Title:         src.Title,
		DocDate:       docDate,
		Status:        StatusDraft,
		Remark:        src.Remark,
		CustomFields:  src.CustomFields,
		CreatedBy:     actorUserID(ctx),
		CreatedByName: actorName(ctx),
	}
	applySnapshot(doc, snapshotFrom(cust))
	// Keep the source document's chosen people snapshots (our employee and the
	// customer-side contact) instead of the customer master defaults.
	doc.CustomerContact = src.CustomerContact
	doc.CustomerPhone = src.CustomerPhone
	doc.CustomerEmail = src.CustomerEmail
	doc.CustomerContactRole = src.CustomerContactRole
	doc.CustomerEmployeeID = src.CustomerEmployeeID
	doc.EmployeeID = src.EmployeeID
	doc.EmployeeName = src.EmployeeName
	doc.EmployeeRole = src.EmployeeRole
	doc.EmployeePhone = src.EmployeePhone
	if s.templates != nil {
		if tid, ver, err := s.templates.ResolveDefaultTemplate(ctx, docType.ID, src.CustomerID); err == nil {
			doc.TemplateID, doc.TemplateVersion = tid, ver
		}
	}
	lines := make([]LineRow, 0, len(srcLines))
	totalQty := dec.D{}
	totalAmount := dec.D{}
	for i, l := range srcLines {
		qty := dec.NewD(dec.Round(l.Quantity.Plain(), 4))
		price := dec.NewD(dec.Round(l.UnitPrice.Plain(), 4))
		amount := dec.NewD(dec.Amount(qty.Plain(), price.Plain()))
		lines = append(lines, LineRow{
			LineNo: i + 1, ProductID: l.ProductID, ProductCode: l.ProductCode, ProductName: l.ProductName,
			Spec: l.Spec, UnitName: l.UnitName, Quantity: qty, UnitPrice: price, Amount: amount, Remark: l.Remark,
		})
		totalQty = dec.NewD(dec.Round(totalQty.Plain().Add(qty.Plain()), 4))
		totalAmount = dec.NewD(dec.Round(totalAmount.Plain().Add(amount.Plain()), 2))
	}
	doc.TotalQty = totalQty
	doc.TotalAmount = totalAmount
	clauseRows := make([]ClauseRow, 0, len(srcClauses))
	for i, c := range srcClauses {
		clauseRows = append(clauseRows, ClauseRow{ClauseID: c.ClauseID, SeqNo: i + 1, Title: c.Title, Content: c.Content})
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("复制单据失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	docNo, err := s.store.NextNumber(ctx, tx, docType.ID, docType.NumberRule, docDate)
	if err != nil {
		return nil, apperr.Internal("生成单号失败").WithCause(err)
	}
	doc.DocNo = docNo
	newID, err := s.store.InsertDocument(ctx, tx, doc)
	if err != nil {
		return nil, apperr.Internal("保存单据失败").WithCause(err)
	}
	if err := s.store.ReplaceLines(ctx, tx, newID, lines); err != nil {
		return nil, apperr.Internal("保存单据明细失败").WithCause(err)
	}
	if err := s.store.ReplaceClauses(ctx, tx, newID, clauseRows); err != nil {
		return nil, apperr.Internal("保存单据条款失败").WithCause(err)
	}
	if err := s.writeAuditTx(ctx, tx, audit.Entry{
		Action: audit.ActionDuplicate, Resource: "biz_document", ResourceID: itoa(newID),
		Detail: map[string]any{"source_id": id, "doc_no": docNo},
	}); err != nil {
		return nil, apperr.Internal("写入审计日志失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("复制单据失败").WithCause(err)
	}
	return s.GetDocument(ctx, newID)
}

// ArchiveDocument triggers an archive render (manual re-archive after a failure).
func (s *Service) ArchiveDocument(ctx context.Context, id int64) error {
	doc, err := s.store.GetDocument(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("单据不存在")
		}
		return apperr.Internal("查询单据失败").WithCause(err)
	}
	if doc.Status == StatusDraft {
		return apperr.InvalidState("草稿单据不能归档，请先确认")
	}
	if s.templates == nil {
		return apperr.Internal("打印服务未配置")
	}
	return s.templates.ArchiveDocument(ctx, id, audit.ActorFrom(ctx))
}

func actorName(ctx context.Context) string {
	// The audit actor only carries the username; display name is resolved by joins.
	return audit.ActorFrom(ctx).Username
}
