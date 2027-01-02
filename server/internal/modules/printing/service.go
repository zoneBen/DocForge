package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/filestore"
	"docforge/server/internal/modules/files"
)

// Service implements template management, rendering, preview and archiving.
type Service struct {
	store         *Store
	files         *files.Service
	renderer      *PDFRenderer
	audit         *audit.Writer
	now           clock.Clock
	logger        *slog.Logger
	cacheStore    *filestore.Store
	cacheMaxBytes int64
}

// NewService builds the printing service.
func NewService(store *Store, filesSvc *files.Service, renderer *PDFRenderer, cacheStore *filestore.Store,
	cacheMaxBytes int64, auditWriter *audit.Writer, now clock.Clock, logger *slog.Logger) *Service {
	if now == nil {
		now = clock.System{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	if cacheMaxBytes <= 0 {
		cacheMaxBytes = 1024 << 20
	}
	return &Service{
		store: store, files: filesSvc, renderer: renderer, audit: auditWriter,
		now: now, logger: logger, cacheStore: cacheStore, cacheMaxBytes: cacheMaxBytes,
	}
}

// ---- DTOs ----

// TemplateDTO is the API representation of a template.
type TemplateDTO struct {
	ID             string        `json:"id"`
	Code           string        `json:"code"`
	Name           string        `json:"name"`
	DocTypeID      string        `json:"doc_type_id"`
	DocTypeCode    string        `json:"doc_type_code"`
	DocTypeName    string        `json:"doc_type_name"`
	Status         string        `json:"status"`
	CurrentVersion int           `json:"current_version"`
	IsDefault      bool          `json:"is_default"`
	PageSize       string        `json:"page_size"`
	Orientation    string        `json:"orientation"`
	DefaultPrinter string        `json:"default_printer"`
	Model          TemplateModel `json:"model"`
	CreatedBy      string        `json:"created_by"`
	CreatedByName  string        `json:"created_by_name"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
}

// TemplateInput is the create payload.
type TemplateInput struct {
	Code           string         `json:"code,omitempty"`
	Name           string         `json:"name,omitempty"`
	DocTypeID      string         `json:"doc_type_id,omitempty"`
	Status         string         `json:"status,omitempty"`
	IsDefault      *bool          `json:"is_default,omitempty"`
	Model          *TemplateModel `json:"model,omitempty"`
	ChangeNote     string         `json:"change_note,omitempty"`
	DefaultPrinter string         `json:"default_printer,omitempty"`
}

// TemplateUpdateInput is the update payload.
type TemplateUpdateInput struct {
	Name           *string        `json:"name,omitempty"`
	Status         *string        `json:"status,omitempty"`
	IsDefault      *bool          `json:"is_default,omitempty"`
	Model          *TemplateModel `json:"model,omitempty"`
	ChangeNote     string         `json:"change_note,omitempty"`
	DefaultPrinter *string        `json:"default_printer,omitempty"`
}

// TemplateVersionDTO is a version snapshot (Model is filled for single gets).
type TemplateVersionDTO struct {
	TemplateID    string         `json:"template_id"`
	VersionNo     int            `json:"version_no"`
	ChangeNote    string         `json:"change_note"`
	CreatedBy     string         `json:"created_by"`
	CreatedByName string         `json:"created_by_name"`
	CreatedAt     string         `json:"created_at"`
	Model         *TemplateModel `json:"model,omitempty"`
}

// TemplateBindingDTO is a binding row.
type TemplateBindingDTO struct {
	ID             string `json:"id"`
	TemplateID     string `json:"template_id"`
	TemplateCode   string `json:"template_code"`
	TemplateName   string `json:"template_name"`
	TemplateStatus string `json:"template_status"`
	DocTypeID      string `json:"doc_type_id"`
	CustomerID     string `json:"customer_id"`
	CustomerName   string `json:"customer_name"`
	Priority       int    `json:"priority"`
	IsDefault      bool   `json:"is_default"`
	CreatedAt      string `json:"created_at"`
}

// TemplateBindingInput is the PUT /template-bindings payload.
type TemplateBindingInput struct {
	DocTypeID  string `json:"doc_type_id,omitempty"`
	CustomerID string `json:"customer_id,omitempty"`
	TemplateID string `json:"template_id,omitempty"`
}

// RenderResult is returned by POST /documents/{id}/render.
type RenderResult struct {
	FileID          string `json:"file_id"`
	FileName        string `json:"file_name"`
	Mime            string `json:"mime"`
	PageCount       int    `json:"page_count"`
	SHA256          string `json:"sha256"`
	SizeBytes       int    `json:"size_bytes"`
	PDFBase64       string `json:"pdf_base64"`
	TemplateID      string `json:"template_id"`
	TemplateVersion int    `json:"template_version"`
	Cached          bool   `json:"cached"`
	Copies          int    `json:"copies"`
}

func (t *TemplateRow) toDTO() TemplateDTO {
	return TemplateDTO{
		ID:             itoa64(t.ID),
		Code:           t.Code,
		Name:           t.Name,
		DocTypeID:      itoa64(t.DocTypeID),
		DocTypeCode:    t.DocTypeCode,
		DocTypeName:    t.DocTypeName,
		Status:         t.Status,
		CurrentVersion: t.CurrentVersion,
		IsDefault:      t.IsDefault,
		PageSize:       t.PageSize,
		Orientation:    t.Orientation,
		DefaultPrinter: t.DefaultPrinter,
		Model:          t.Model,
		CreatedBy:      zeroStr(t.CreatedBy),
		CreatedByName:  t.CreatedByName,
		CreatedAt:      t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func zeroStr(v int64) string {
	if v <= 0 {
		return ""
	}
	return itoa64(v)
}

func (s *Service) writeAudit(ctx context.Context, action, resource, id string, detail any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
		Action: action, Resource: resource, ResourceID: id, Detail: detail,
	})
}

func actorID(ctx context.Context) int64 {
	if a := audit.ActorFrom(ctx); a.UserID > 0 {
		return a.UserID
	}
	return 0
}

func actorDisplayName(ctx context.Context) string {
	if ac := authx.FromContext(ctx); ac != nil {
		if ac.DisplayName != "" {
			return ac.DisplayName
		}
		return ac.Username
	}
	return ""
}

func (s *Service) validationContext(ctx context.Context, docTypeID int64) (*ValidationContext, error) {
	_, _, _, fields, schema, err := s.store.GetDocTypeLite(ctx, docTypeID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.ValidationField("doc_type_id", "单据类型不存在")
		}
		return nil, apperr.Internal("查询单据类型失败").WithCause(err)
	}
	keys := map[string]string{}
	for _, f := range fields {
		keys[f.Key] = f.Label
	}
	info := schema
	return &ValidationContext{CustomKeys: keys, Info: &info}, nil
}

func (s *Service) validateModelForDocType(ctx context.Context, docTypeID int64, model *TemplateModel) error {
	vctx, err := s.validationContext(ctx, docTypeID)
	if err != nil {
		return err
	}
	if err := model.Validate(vctx); err != nil {
		return apperr.Validation("模板校验失败：" + err.Error())
	}
	return nil
}

var templateCodeRE = regexp.MustCompile(`^[A-Za-z0-9_\-]{2,64}$`)

// ---- template CRUD ----

// ListTemplates lists templates.
func (s *Service) ListTemplates(ctx context.Context, docTypeID int64, status string) ([]TemplateDTO, error) {
	rows, err := s.store.ListTemplates(ctx, docTypeID, status)
	if err != nil {
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	out := make([]TemplateDTO, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toDTO())
	}
	return out, nil
}

// GetTemplate returns one template.
func (s *Service) GetTemplate(ctx context.Context, id int64) (*TemplateDTO, error) {
	row, err := s.store.GetTemplate(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板不存在")
		}
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	dto := row.toDTO()
	return &dto, nil
}

func normalizeTemplateStatus(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", StatusDraft:
		return StatusDraft, nil
	case StatusActive:
		return StatusActive, nil
	case StatusInactive:
		return StatusInactive, nil
	}
	return "", apperr.ValidationField("status", "状态仅支持 DRAFT / ACTIVE / INACTIVE")
}

// CreateTemplate creates a template with version 1.
func (s *Service) CreateTemplate(ctx context.Context, in TemplateInput) (*TemplateDTO, error) {
	code := strings.TrimSpace(in.Code)
	if !templateCodeRE.MatchString(code) {
		return nil, apperr.ValidationField("code", "模板编码须为 2-64 位字母、数字、下划线或短横线")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return nil, apperr.ValidationField("name", "模板名称不能为空且不超过 128 个字符")
	}
	docTypeID, err := parseID64(in.DocTypeID)
	if err != nil {
		return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
	}
	if _, err := s.validationContext(ctx, docTypeID); err != nil {
		return nil, err
	}
	status, err := normalizeTemplateStatus(in.Status)
	if err != nil {
		return nil, err
	}
	isDefault := in.IsDefault != nil && *in.IsDefault
	if isDefault && status != StatusActive {
		return nil, apperr.ValidationField("is_default", "只有已发布（ACTIVE）的模板可以设为默认模板")
	}
	if in.Model == nil {
		return nil, apperr.ValidationField("model", "模板模型不能为空")
	}
	model := *in.Model
	if err := s.validateModelForDocType(ctx, docTypeID, &model); err != nil {
		return nil, err
	}
	if exists, err := s.store.TemplateCodeExists(ctx, code, 0); err != nil {
		return nil, apperr.Internal("校验模板编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("模板编码已存在").WithField("code", "模板编码已存在")
	}
	printer := strings.TrimSpace(in.DefaultPrinter)
	if utf8.RuneCountInString(printer) > 128 {
		return nil, apperr.ValidationField("default_printer", "默认打印机名称不能超过 128 个字符")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("创建模板失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	id, err := s.store.InsertTemplate(ctx, tx, TemplateRow{
		Code: code, Name: name, DocTypeID: docTypeID, Status: status, CurrentVersion: 1,
		IsDefault: isDefault, PageSize: model.Page.Size, Orientation: strings.ToUpper(model.Page.Orientation),
		DefaultPrinter: printer, Model: model, CreatedBy: actorID(ctx),
	}, strings.TrimSpace(in.ChangeNote))
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("模板编码已存在").WithField("code", "模板编码已存在")
		}
		return nil, apperr.Internal("创建模板失败").WithCause(err)
	}
	if isDefault {
		if err := s.store.ClearOtherDefaults(ctx, tx, docTypeID, id); err != nil {
			return nil, apperr.Internal("设置默认模板失败").WithCause(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("创建模板失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionTemplateSave, "doc_template", itoa64(id), map[string]any{"code": code, "version": 1, "status": status})
	return s.GetTemplate(ctx, id)
}

// UpdateTemplate updates metadata and/or saves a new model version.
func (s *Service) UpdateTemplate(ctx context.Context, id int64, in TemplateUpdateInput) (*TemplateDTO, error) {
	row, err := s.store.GetTemplate(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板不存在")
		}
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	name := row.Name
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		name = strings.TrimSpace(*in.Name)
		if utf8.RuneCountInString(name) > 128 {
			return nil, apperr.ValidationField("name", "模板名称不能超过 128 个字符")
		}
	}
	status := row.Status
	statusChanged := false
	if in.Status != nil && strings.TrimSpace(*in.Status) != "" {
		st, err := normalizeTemplateStatus(*in.Status)
		if err != nil {
			return nil, err
		}
		if st != row.Status {
			statusChanged = true
		}
		status = st
	}
	isDefault := row.IsDefault
	if in.IsDefault != nil {
		isDefault = *in.IsDefault
	}
	if isDefault && status != StatusActive {
		if in.IsDefault != nil && *in.IsDefault {
			return nil, apperr.ValidationField("is_default", "只有已发布（ACTIVE）的模板可以设为默认模板")
		}
		isDefault = false
	}
	printer := row.DefaultPrinter
	if in.DefaultPrinter != nil {
		printer = strings.TrimSpace(*in.DefaultPrinter)
		if utf8.RuneCountInString(printer) > 128 {
			return nil, apperr.ValidationField("default_printer", "默认打印机名称不能超过 128 个字符")
		}
	}
	var model *TemplateModel
	if in.Model != nil {
		m := *in.Model
		if err := s.validateModelForDocType(ctx, row.DocTypeID, &m); err != nil {
			return nil, err
		}
		model = &m
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("更新模板失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	if model != nil {
		newVersion := row.CurrentVersion + 1
		if err := s.store.SaveTemplateVersion(ctx, tx, id, newVersion, *model, model.Page.Size,
			strings.ToUpper(model.Page.Orientation), strings.TrimSpace(in.ChangeNote), actorID(ctx),
			name, status, isDefault, printer); err != nil {
			return nil, apperr.Internal("保存模板版本失败").WithCause(err)
		}
	} else {
		if err := s.store.UpdateTemplateMeta(ctx, tx, id, name, status, isDefault, printer, row.PageSize, row.Orientation); err != nil {
			return nil, apperr.Internal("更新模板失败").WithCause(err)
		}
	}
	if isDefault {
		if err := s.store.ClearOtherDefaults(ctx, tx, row.DocTypeID, id); err != nil {
			return nil, apperr.Internal("设置默认模板失败").WithCause(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("更新模板失败").WithCause(err)
	}
	action := audit.ActionTemplateSave
	if statusChanged && status == StatusActive {
		action = audit.ActionTemplatePublish
	}
	detail := map[string]any{"code": row.Code, "status": status, "is_default": isDefault}
	if model != nil {
		detail["version"] = row.CurrentVersion + 1
	}
	s.writeAudit(ctx, action, "doc_template", itoa64(id), detail)
	return s.GetTemplate(ctx, id)
}

// SaveVersion saves a new model version (POST /templates/{id}/versions).
func (s *Service) SaveVersion(ctx context.Context, id int64, model TemplateModel, changeNote string) (*TemplateDTO, error) {
	return s.UpdateTemplate(ctx, id, TemplateUpdateInput{Model: &model, ChangeNote: changeNote})
}

// ActivateTemplate publishes a template.
func (s *Service) ActivateTemplate(ctx context.Context, id int64) (*TemplateDTO, error) {
	active := StatusActive
	return s.UpdateTemplate(ctx, id, TemplateUpdateInput{Status: &active})
}

// DeleteTemplate soft-deletes a template.
func (s *Service) DeleteTemplate(ctx context.Context, id int64) error {
	row, err := s.store.GetTemplate(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("模板不存在")
		}
		return apperr.Internal("查询模板失败").WithCause(err)
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return apperr.Internal("删除模板失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.SoftDeleteTemplate(ctx, tx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("模板不存在")
		}
		return apperr.Internal("删除模板失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return apperr.Internal("删除模板失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "doc_template", itoa64(id), map[string]any{"code": row.Code})
	return nil
}

// ListVersions lists template versions (without model bodies).
func (s *Service) ListVersions(ctx context.Context, id int64) ([]TemplateVersionDTO, error) {
	if _, err := s.store.GetTemplate(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板不存在")
		}
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	rows, err := s.store.ListVersions(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询模板版本失败").WithCause(err)
	}
	out := make([]TemplateVersionDTO, 0, len(rows))
	for _, v := range rows {
		out = append(out, versionToDTO(v, false))
	}
	return out, nil
}

// GetVersion returns one version including its model.
func (s *Service) GetVersion(ctx context.Context, id int64, no int) (*TemplateVersionDTO, error) {
	v, err := s.store.GetVersion(ctx, id, no)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板版本不存在")
		}
		return nil, apperr.Internal("查询模板版本失败").WithCause(err)
	}
	dto := versionToDTO(*v, true)
	return &dto, nil
}

func versionToDTO(v TemplateVersionRow, withModel bool) TemplateVersionDTO {
	dto := TemplateVersionDTO{
		TemplateID:    itoa64(v.TemplateID),
		VersionNo:     v.VersionNo,
		ChangeNote:    v.ChangeNote,
		CreatedBy:     zeroStr(v.CreatedBy),
		CreatedByName: v.CreatedByName,
		CreatedAt:     v.CreatedAt.UTC().Format(time.RFC3339),
	}
	if withModel {
		m := v.Model
		dto.Model = &m
	}
	return dto
}

// RestoreVersion copies an old version as a new version.
func (s *Service) RestoreVersion(ctx context.Context, id int64, no int) (*TemplateDTO, error) {
	row, err := s.store.GetTemplate(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板不存在")
		}
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	v, err := s.store.GetVersion(ctx, id, no)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("模板版本不存在")
		}
		return nil, apperr.Internal("查询模板版本失败").WithCause(err)
	}
	model := v.Model
	if err := s.validateModelForDocType(ctx, row.DocTypeID, &model); err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("回滚模板失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	newVersion := row.CurrentVersion + 1
	note := fmt.Sprintf("回滚到版本 v%d", no)
	if err := s.store.SaveTemplateVersion(ctx, tx, id, newVersion, model, model.Page.Size,
		strings.ToUpper(model.Page.Orientation), note, actorID(ctx),
		row.Name, row.Status, row.IsDefault, row.DefaultPrinter); err != nil {
		return nil, apperr.Internal("回滚模板失败").WithCause(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("回滚模板失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionTemplateRestore, "doc_template", itoa64(id), map[string]any{"from_version": no, "new_version": newVersion})
	return s.GetTemplate(ctx, id)
}

// ---- bindings ----

// ListBindings lists template bindings.
func (s *Service) ListBindings(ctx context.Context, docTypeID int64) ([]TemplateBindingDTO, error) {
	rows, err := s.store.ListTemplateBindings(ctx, docTypeID)
	if err != nil {
		return nil, apperr.Internal("查询模板绑定失败").WithCause(err)
	}
	out := make([]TemplateBindingDTO, 0, len(rows))
	for _, b := range rows {
		out = append(out, templateBindingToDTO(b))
	}
	return out, nil
}

func templateBindingToDTO(b TemplateBindingRow) TemplateBindingDTO {
	dto := TemplateBindingDTO{
		ID:             itoa64(b.ID),
		TemplateID:     itoa64(b.TemplateID),
		TemplateCode:   b.TemplateCode,
		TemplateName:   b.TemplateName,
		TemplateStatus: b.TemplateStatus,
		DocTypeID:      itoa64(b.DocTypeID),
		CustomerName:   b.CustomerName,
		Priority:       b.Priority,
		IsDefault:      b.IsDefault,
		CreatedAt:      b.CreatedAt.UTC().Format(time.RFC3339),
	}
	if b.CustomerID > 0 {
		dto.CustomerID = itoa64(b.CustomerID)
	}
	return dto
}

// SetBinding replaces the binding for a (doc type, optional customer) slot.
func (s *Service) SetBinding(ctx context.Context, in TemplateBindingInput) ([]TemplateBindingDTO, error) {
	docTypeID, err := parseID64(in.DocTypeID)
	if err != nil {
		return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
	}
	templateID, err := parseID64(in.TemplateID)
	if err != nil {
		return nil, apperr.ValidationField("template_id", "请选择模板")
	}
	var customerID *int64
	if strings.TrimSpace(in.CustomerID) != "" {
		cid, err := parseID64(in.CustomerID)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "客户 ID 无效")
		}
		ok, err := s.store.CustomerExists(ctx, cid)
		if err != nil {
			return nil, apperr.Internal("校验客户失败").WithCause(err)
		}
		if !ok {
			return nil, apperr.ValidationField("customer_id", "客户不存在")
		}
		customerID = &cid
	}
	tpl, err := s.store.GetTemplate(ctx, templateID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.ValidationField("template_id", "模板不存在")
		}
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	if tpl.DocTypeID != docTypeID {
		return nil, apperr.ValidationField("template_id", "模板不属于该单据类型")
	}
	if tpl.Status != StatusActive {
		return nil, apperr.ValidationField("template_id", "只能绑定已发布（ACTIVE）的模板")
	}
	if err := s.store.ReplaceTemplateBinding(ctx, docTypeID, customerID, templateID); err != nil {
		return nil, apperr.Internal("保存模板绑定失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionBindingUpdate, "doc_template_binding", itoa64(docTypeID),
		map[string]any{"template_id": templateID, "customer_id": in.CustomerID})
	return s.ListBindings(ctx, docTypeID)
}

// Variables returns the variable registry for a doc type.
func (s *Service) Variables(ctx context.Context, docTypeID int64) ([]variableInfo, error) {
	var vctx *ValidationContext
	if docTypeID > 0 {
		vc, err := s.validationContext(ctx, docTypeID)
		if err != nil {
			return nil, err
		}
		vctx = vc
	}
	return BuildVariableList(vctx), nil
}

// ResolveDefaultTemplate implements the documents.TemplateResolver interface.
func (s *Service) ResolveDefaultTemplate(ctx context.Context, docTypeID, customerID int64) (int64, int, error) {
	id, ver, err := s.store.ResolveDefaultTemplate(ctx, docTypeID, customerID)
	if err != nil {
		return 0, 0, apperr.Internal("解析默认模板失败").WithCause(err)
	}
	return id, ver, nil
}

// ---- company / context data ----

func (s *Service) companyData(ctx context.Context) (*CompanyData, error) {
	ci, err := s.store.GetCompany(ctx)
	if err != nil {
		return nil, apperr.Internal("读取公司信息失败").WithCause(err)
	}
	cd := &CompanyData{
		Name: ci.Name, ShortName: ci.ShortName, Address: ci.Address, Phone: ci.Phone,
		Email: ci.Email, TaxNo: ci.TaxNo, BankName: ci.BankName, BankAccount: ci.BankAccount,
		Assets: map[string]string{}, AssetNames: map[string]string{},
	}
	readURI := func(fileID int64) string {
		if fileID <= 0 || s.files == nil {
			return ""
		}
		rec, data, err := s.files.Read(ctx, fileID)
		if err != nil {
			return ""
		}
		return dataURI(rec.Mime, data)
	}
	cd.LogoURI = readURI(ci.LogoFileID)
	cd.SealURI = readURI(ci.SealFileID)
	cd.SignatureURI = readURI(ci.SignatureFileID)

	var hashParts []string
	hashParts = append(hashParts, cd.LogoURI, cd.SealURI, cd.SignatureURI)
	if filesList, err := s.store.ListAssetFiles(ctx); err == nil {
		for _, f := range filesList {
			if s.files == nil {
				break
			}
			rec, data, err := s.files.Read(ctx, f.ID)
			if err != nil {
				continue
			}
			code := itoa64(f.ID)
			cd.Assets[code] = dataURI(rec.Mime, data)
			cd.AssetNames[code] = rec.FileName
			hashParts = append(hashParts, code+":"+rec.SHA256)
		}
	}
	sort.Strings(hashParts)
	cd.Hash = HashString(strings.Join(hashParts, "|"))
	return cd, nil
}

// ---- rendering ----

func (s *Service) renderModelPDF(ctx context.Context, model *TemplateModel, data map[string]any) ([]byte, error) {
	res, err := RenderHTML(model, data)
	if err != nil {
		return nil, apperr.RenderFailed("模板渲染失败：" + err.Error())
	}
	opt := PrintOptions{
		PaperWidthMM:   func() float64 { w, _ := model.PageDimensionsMM(); return w }(),
		PaperHeightMM:  func() float64 { _, h := model.PageDimensionsMM(); return h }(),
		MarginTopMM:    model.Page.Margin.Top,
		MarginRightMM:  model.Page.Margin.Right,
		MarginBottomMM: model.Page.Margin.Bottom,
		MarginLeftMM:   model.Page.Margin.Left,
	}
	if format, ok := model.FirstPageNumberFormat(); ok {
		opt.FooterHTML = BuildFooterTemplate(format, model.IsDotMatrix())
	}
	pdf, err := s.renderer.Render(ctx, res.HTML, opt)
	if err != nil {
		if errors.Is(err, ErrRendererUnavailable) {
			return nil, apperr.RendererUnavailable("PDF 渲染服务不可用，请检查服务器 Chrome/Edge 或浏览器配置")
		}
		return nil, apperr.RenderFailed("PDF 渲染失败：" + err.Error())
	}
	stamped, err := StampLayers(model, data, pdf)
	if err != nil {
		return nil, apperr.RenderFailed("图层叠加失败：" + err.Error())
	}
	return stamped, nil
}

func sanitizeFileSegment(s string) string {
	s = strings.TrimSpace(s)
	repl := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", "\r", "", "\n", "", "\t", " ")
	s = repl.Replace(s)
	if s == "" {
		return "未命名"
	}
	r := []rune(s)
	if len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

func buildPDFFileName(pd *PrintDocument) string {
	cust := pd.CustomerShortName
	if cust == "" {
		cust = pd.CustomerName
	}
	return fmt.Sprintf("%s_%s_%s_%s.pdf",
		sanitizeFileSegment(pd.DocTypeName), sanitizeFileSegment(pd.DocNo),
		sanitizeFileSegment(cust), pd.DocDate.Format("20060102"))
}

func (s *Service) resolveDocumentTemplate(ctx context.Context, pd *PrintDocument, templateID int64) (*TemplateRow, error) {
	if templateID > 0 {
		tpl, err := s.store.GetTemplate(ctx, templateID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, apperr.ValidationField("template_id", "模板不存在")
			}
			return nil, apperr.Internal("查询模板失败").WithCause(err)
		}
		if tpl.DocTypeID != pd.DocTypeID {
			return nil, apperr.ValidationField("template_id", "模板不属于当前单据类型")
		}
		if tpl.Status != StatusActive && tpl.ID != pd.TemplateID {
			return nil, apperr.ValidationField("template_id", "模板未发布，不能用于单据")
		}
		return tpl, nil
	}
	if pd.TemplateID > 0 {
		if tpl, err := s.store.GetTemplate(ctx, pd.TemplateID); err == nil {
			return tpl, nil
		}
	}
	id, _, err := s.store.ResolveDefaultTemplate(ctx, pd.DocTypeID, pd.CustomerID)
	if err != nil {
		return nil, apperr.Internal("解析默认模板失败").WithCause(err)
	}
	if id == 0 {
		return nil, apperr.Validation("该单据类型没有可用模板，请先在模板管理中发布模板")
	}
	tpl, err := s.store.GetTemplate(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询模板失败").WithCause(err)
	}
	return tpl, nil
}

func cacheKeyFor(tpl *TemplateRow, pd *PrintDocument, company *CompanyData, docDataHash string) string {
	opt := fmt.Sprintf("%s|%s|%v|%v|%v", tpl.Model.Page.Size, tpl.Model.Page.Orientation, tpl.Model.Page.PrintScale, tpl.Model.Page.PrintOffsetX, tpl.Model.Page.PrintOffsetY)
	h := HashString(fmt.Sprintf("tpl:%d:%d|doc:%d|data:%s|assets:%s|opt:%s",
		tpl.ID, tpl.CurrentVersion, pd.ID, docDataHash, company.Hash, opt))
	return fmt.Sprintf("%d/%d/%s.pdf", tpl.ID, tpl.CurrentVersion, h)
}

// RenderDocument renders a document to PDF, using the render cache and logging the result.
func (s *Service) RenderDocument(ctx context.Context, documentID, templateID int64, copies int) (*RenderResult, error) {
	if copies <= 0 {
		copies = 1
	}
	if copies > 99 {
		return nil, apperr.ValidationField("copies", "份数须在 1 到 99 之间")
	}
	pd, err := s.store.GetDocumentForPrint(ctx, documentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("单据不存在")
		}
		return nil, apperr.Internal("查询单据失败").WithCause(err)
	}
	tpl, err := s.resolveDocumentTemplate(ctx, pd, templateID)
	if err != nil {
		return nil, err
	}
	company, err := s.companyData(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now.Now()
	data := BuildContext(pd, company, actorDisplayName(ctx), now)
	pdJSON, _ := json.Marshal(pd)
	cacheKey := cacheKeyFor(tpl, pd, company, HashString(string(pdJSON)))
	fileName := buildPDFFileName(pd)

	insertFailLog := func(msg string) {
		_, _ = s.store.InsertPrintLog(ctx, PrintLogRow{
			DocumentID: pd.ID, TemplateID: tpl.ID, TemplateVersion: tpl.CurrentVersion,
			UserID: actorID(ctx), Copies: copies, Result: "FAILED", ErrorMessage: truncateStr(msg, 500),
		})
	}

	var pdf []byte
	cached := false
	if cachedBytes, cErr := s.cacheStore.ReadBytes(cacheKey); cErr == nil && len(cachedBytes) > 4 && string(cachedBytes[:4]) == "%PDF" {
		pdf = cachedBytes
		cached = true
	} else {
		out, rErr := s.renderModelPDF(ctx, &tpl.Model, data)
		if rErr != nil {
			insertFailLog(rErr.Error())
			return nil, rErr
		}
		pdf = out
		if _, err := s.cacheStore.SaveBytes(cacheKey, pdf); err != nil {
			s.logger.Warn("save render cache failed", "error", err.Error())
		}
	}
	pageCount, _ := PDFPageCount(pdf)
	sum := sha256.Sum256(pdf)
	sha := hex.EncodeToString(sum[:])
	rec, err := s.files.SaveGenerated(ctx, files.KindRender, fileName, "application/pdf", pdf)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.InsertPrintLog(ctx, PrintLogRow{
		DocumentID: pd.ID, TemplateID: tpl.ID, TemplateVersion: tpl.CurrentVersion,
		UserID: actorID(ctx), Copies: copies, PageCount: pageCount, Result: "SUCCESS",
		FileID: rec.ID, PDFSHA256: sha,
	}); err != nil {
		s.logger.Warn("insert print log failed", "error", err.Error())
	}
	s.writeAudit(ctx, audit.ActionRender, "biz_document", itoa64(pd.ID), map[string]any{
		"template_id": tpl.ID, "template_version": tpl.CurrentVersion, "cached": cached, "page_count": pageCount,
	})
	return &RenderResult{
		FileID: itoa64(rec.ID), FileName: fileName, Mime: "application/pdf",
		PageCount: pageCount, SHA256: sha, SizeBytes: len(pdf),
		PDFBase64:  base64.StdEncoding.EncodeToString(pdf),
		TemplateID: itoa64(tpl.ID), TemplateVersion: tpl.CurrentVersion, Cached: cached, Copies: copies,
	}, nil
}

// Preview renders a template with sample data or an existing document.
func (s *Service) Preview(ctx context.Context, templateID int64, sample string, documentID int64) ([]byte, string, error) {
	tpl, err := s.store.GetTemplate(ctx, templateID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, "", apperr.NotFound("模板不存在")
		}
		return nil, "", apperr.Internal("查询模板失败").WithCause(err)
	}
	company, err := s.companyData(ctx)
	if err != nil {
		return nil, "", err
	}
	var data map[string]any
	if documentID > 0 {
		pd, err := s.store.GetDocumentForPrint(ctx, documentID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, "", apperr.NotFound("单据不存在")
			}
			return nil, "", apperr.Internal("查询单据失败").WithCause(err)
		}
		data = BuildContext(pd, company, actorDisplayName(ctx), s.now.Now())
	} else if strings.EqualFold(strings.TrimSpace(sample), "DOCUMENT") {
		return nil, "", apperr.ValidationField("document_id", "选择单据预览时必须提供 document_id")
	} else {
		_, _, _, fields, _, err := s.store.GetDocTypeLite(ctx, tpl.DocTypeID)
		if err != nil {
			return nil, "", apperr.Internal("查询单据类型失败").WithCause(err)
		}
		data = BuildSampleData(tpl.DocTypeCode, tpl.DocTypeName, fields, company, actorDisplayName(ctx), s.now.Now())
	}
	pdf, err := s.renderModelPDF(ctx, &tpl.Model, data)
	if err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf("%s_预览.pdf", sanitizeFileSegment(tpl.Name))
	return pdf, name, nil
}

// GetDocumentPDF returns the archived PDF when available (templateID == 0),
// otherwise renders the document.
func (s *Service) GetDocumentPDF(ctx context.Context, documentID, templateID int64) ([]byte, string, error) {
	if templateID == 0 {
		if fileID, err := s.store.LatestArchiveFileID(ctx, documentID); err == nil && fileID > 0 {
			rec, data, err := s.files.Read(ctx, fileID)
			if err == nil {
				return data, rec.FileName, nil
			}
		}
	}
	res, err := s.RenderDocument(ctx, documentID, templateID, 1)
	if err != nil {
		return nil, "", err
	}
	pdf, err := base64.StdEncoding.DecodeString(res.PDFBase64)
	if err != nil {
		return nil, "", apperr.Internal("解码 PDF 失败").WithCause(err)
	}
	return pdf, res.FileName, nil
}

// ArchiveDocument renders and stores the immutable archive PDF for a confirmed/void document.
func (s *Service) ArchiveDocument(ctx context.Context, docID int64, actor audit.Actor) error {
	pd, err := s.store.GetDocumentForPrint(ctx, docID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("单据不存在")
		}
		return apperr.Internal("查询单据失败").WithCause(err)
	}
	if pd.Status == "DRAFT" {
		return apperr.InvalidState("草稿单据不能归档")
	}
	templateID := pd.TemplateID
	version := pd.TemplateVersion
	if templateID == 0 {
		id, ver, err := s.store.ResolveDefaultTemplate(ctx, pd.DocTypeID, pd.CustomerID)
		if err != nil {
			return apperr.Internal("解析默认模板失败").WithCause(err)
		}
		if id == 0 {
			return apperr.Validation("该单据类型没有可用模板，无法归档")
		}
		templateID, version = id, ver
	}
	tpl, err := s.store.GetTemplate(ctx, templateID)
	if err != nil {
		return apperr.Internal("查询模板失败").WithCause(err)
	}
	model := tpl.Model
	if version > 0 && version != tpl.CurrentVersion {
		if snap, err := s.store.GetVersion(ctx, templateID, version); err == nil {
			model = snap.Model
		} else {
			version = tpl.CurrentVersion
		}
	} else {
		version = tpl.CurrentVersion
	}
	company, err := s.companyData(ctx)
	if err != nil {
		return err
	}
	data := BuildContext(pd, company, actorDisplayName(ctx), s.now.Now())
	pdf, err := s.renderModelPDF(ctx, &model, data)
	if err != nil {
		_, _ = s.store.InsertPrintLog(ctx, PrintLogRow{
			DocumentID: pd.ID, TemplateID: templateID, TemplateVersion: version,
			UserID: actor.UserID, Copies: 1, Result: "FAILED", ErrorMessage: truncateStr(err.Error(), 500),
		})
		return err
	}
	pageCount, _ := PDFPageCount(pdf)
	sum := sha256.Sum256(pdf)
	sha := hex.EncodeToString(sum[:])
	fileName := buildPDFFileName(pd)
	key := fmt.Sprintf("%s/%d-%s.pdf", sanitizeFileSegment(pd.DocNo), version, sha)
	rec, err := s.files.SaveWithKey(ctx, files.KindArchive, key, fileName, "application/pdf", pdf)
	if err != nil {
		return err
	}
	if _, err := s.store.InsertPrintLog(ctx, PrintLogRow{
		DocumentID: pd.ID, TemplateID: templateID, TemplateVersion: version,
		UserID: actor.UserID, Copies: 1, PageCount: pageCount, Result: "SUCCESS",
		FileID: rec.ID, PDFSHA256: sha,
	}); err != nil {
		s.logger.Warn("insert archive log failed", "error", err.Error())
	}
	if s.audit != nil {
		s.writeAudit(ctx, audit.ActionPrint, "biz_document", itoa64(pd.ID), map[string]any{
			"archive": true, "template_id": templateID, "template_version": version, "page_count": pageCount,
		})
	}
	return nil
}

// ListPrintLogs lists print logs.
func (s *Service) ListPrintLogs(ctx context.Context, documentID int64, offset, limit int) ([]PrintLogDTO, int64, error) {
	items, total, err := s.store.ListPrintLogs(ctx, documentID, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询打印记录失败").WithCause(err)
	}
	return items, total, nil
}

// GetPrintLog returns one log row.
func (s *Service) GetPrintLog(ctx context.Context, id int64) (*PrintLogDTO, error) {
	log, err := s.store.GetPrintLog(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("打印记录不存在")
		}
		return nil, apperr.Internal("查询打印记录失败").WithCause(err)
	}
	return log, nil
}

// ReadPrintLogFile returns the PDF stored for a print log.
func (s *Service) ReadPrintLogFile(ctx context.Context, id int64) ([]byte, string, error) {
	log, err := s.GetPrintLog(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if log.FileID == "" {
		return nil, "", apperr.NotFound("该记录没有可下载的文件")
	}
	fileID, err := parseID64(log.FileID)
	if err != nil {
		return nil, "", apperr.NotFound("文件不存在")
	}
	rec, data, err := s.files.Read(ctx, fileID)
	if err != nil {
		return nil, "", err
	}
	return data, rec.FileName, nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// RunCacheJanitor trims the render cache to cacheMaxBytes (oldest files first).
func (s *Service) RunCacheJanitor(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	s.trimCache()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.trimCache()
		}
	}
}

func (s *Service) trimCache() {
	if s.cacheStore == nil || s.cacheMaxBytes <= 0 {
		return
	}
	type entry struct {
		path string
		size int64
		mod  time.Time
	}
	var entries []entry
	var total int64
	root := s.cacheStore.Root()
	_ = walkFiles(root, func(path string, size int64, mod time.Time) {
		entries = append(entries, entry{path: path, size: size, mod: mod})
		total += size
	})
	if total <= s.cacheMaxBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].mod.Before(entries[j].mod) })
	target := s.cacheMaxBytes * 4 / 5
	for _, e := range entries {
		if total <= target {
			break
		}
		if err := removeFile(e.path); err == nil {
			total -= e.size
		}
	}
}
