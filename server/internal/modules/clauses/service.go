package clauses

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/httpx"
)

// Service implements clause library and binding operations.
type Service struct {
	store *Store
	audit *audit.Writer
}

// NewService builds the clause service.
func NewService(store *Store, auditWriter *audit.Writer) *Service {
	return &Service{store: store, audit: auditWriter}
}

func (s *Service) writeAudit(ctx context.Context, action, resource, id string, detail any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
		Action: action, Resource: resource, ResourceID: id, Detail: detail,
	})
}

// ListClauses returns filtered, paged clauses.
func (s *Service) ListClauses(ctx context.Context, q, category string, enabled *bool, offset, limit int) ([]ClauseDTO, int64, error) {
	rows, total, err := s.store.ListClauses(ctx, q, category, enabled, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询条款失败").WithCause(err)
	}
	out := make([]ClauseDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToDTO())
	}
	return out, total, nil
}

// Categories lists clause categories.
func (s *Service) Categories(ctx context.Context) ([]string, error) {
	out, err := s.store.Categories(ctx)
	if err != nil {
		return nil, apperr.Internal("查询条款分类失败").WithCause(err)
	}
	return out, nil
}

// GetClause loads one clause.
func (s *Service) GetClause(ctx context.Context, id int64) (*ClauseDTO, error) {
	row, err := s.store.GetClause(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("条款不存在")
		}
		return nil, apperr.Internal("查询条款失败").WithCause(err)
	}
	dto := row.ToDTO()
	return &dto, nil
}

func validateClauseInput(in *ClauseInput, requireCode bool) error {
	in.Code = strings.TrimSpace(in.Code)
	in.Category = strings.TrimSpace(in.Category)
	in.Title = strings.TrimSpace(in.Title)
	in.Content = strings.TrimSpace(in.Content)
	if requireCode && in.Code == "" {
		return apperr.ValidationField("code", "条款编码不能为空")
	}
	if utf8.RuneCountInString(in.Code) > 64 {
		return apperr.ValidationField("code", "条款编码不能超过 64 个字符")
	}
	if in.Content == "" {
		return apperr.ValidationField("content", "条款正文不能为空")
	}
	if utf8.RuneCountInString(in.Content) > 10000 {
		return apperr.ValidationField("content", "条款正文不能超过 10000 个字符")
	}
	if utf8.RuneCountInString(in.Title) > 128 {
		return apperr.ValidationField("title", "条款标题不能超过 128 个字符")
	}
	if utf8.RuneCountInString(in.Category) > 32 {
		return apperr.ValidationField("category", "分类不能超过 32 个字符")
	}
	return nil
}

// CreateClause creates a clause. Code is auto-generated when empty.
func (s *Service) CreateClause(ctx context.Context, in ClauseInput) (*ClauseDTO, error) {
	code := strings.TrimSpace(in.Code)
	if code == "" {
		for i := 1; i < 100000; i++ {
			cand := fmt.Sprintf("T%04d", i)
			exists, err := s.store.ClauseCodeExists(ctx, cand, 0)
			if err != nil {
				return nil, apperr.Internal("生成条款编码失败").WithCause(err)
			}
			if !exists {
				code = cand
				break
			}
		}
	}
	in.Code = code
	if err := validateClauseInput(&in, true); err != nil {
		return nil, err
	}
	if exists, err := s.store.ClauseCodeExists(ctx, in.Code, 0); err != nil {
		return nil, apperr.Internal("校验条款编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("条款编码已存在").WithField("code", "条款编码已存在")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	sortNo := 0
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	id, err := s.store.InsertClause(ctx, in, in.Code, enabled, sortNo)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("条款编码已存在").WithField("code", "条款编码已存在")
		}
		return nil, apperr.Internal("创建条款失败").WithCause(err)
	}
	dto, err := s.GetClause(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionCreate, "doc_clause", dto.ID, map[string]any{"code": dto.Code, "title": dto.Title})
	return dto, nil
}

// UpdateClause updates a clause.
func (s *Service) UpdateClause(ctx context.Context, id int64, in ClauseInput) (*ClauseDTO, error) {
	existing, err := s.store.GetClause(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("条款不存在")
		}
		return nil, apperr.Internal("查询条款失败").WithCause(err)
	}
	if strings.TrimSpace(in.Code) == "" {
		in.Code = existing.Code
	}
	if err := validateClauseInput(&in, true); err != nil {
		return nil, err
	}
	if in.Code != existing.Code {
		if exists, err := s.store.ClauseCodeExists(ctx, in.Code, id); err != nil {
			return nil, apperr.Internal("校验条款编码失败").WithCause(err)
		} else if exists {
			return nil, apperr.Conflict("条款编码已存在").WithField("code", "条款编码已存在")
		}
	}
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	sortNo := existing.SortNo
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	if err := s.store.UpdateClause(ctx, id, in, in.Code, enabled, sortNo); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("条款编码已存在").WithField("code", "条款编码已存在")
		}
		return nil, apperr.Internal("更新条款失败").WithCause(err)
	}
	dto, err := s.GetClause(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionUpdate, "doc_clause", dto.ID, map[string]any{"code": dto.Code, "title": dto.Title, "enabled": dto.Enabled})
	return dto, nil
}

// DeleteClause soft-deletes a clause and removes it from bindings.
func (s *Service) DeleteClause(ctx context.Context, id int64) error {
	if err := s.store.SoftDeleteClause(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("条款不存在")
		}
		return apperr.Internal("删除条款失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "doc_clause", fmt.Sprintf("%d", id), nil)
	return nil
}

// GetBinding returns a group configuration plus its resolved effective list.
func (s *Service) GetBinding(ctx context.Context, docTypeID int64, customerID *int64) (*BindingDTO, error) {
	own, err := s.store.OwnBindings(ctx, docTypeID, customerID)
	if err != nil {
		return nil, apperr.Internal("查询条款绑定失败").WithCause(err)
	}
	dto := &BindingDTO{
		DocTypeID: fmt.Sprintf("%d", docTypeID),
		Items:     own,
	}
	if customerID != nil {
		dto.CustomerID = fmt.Sprintf("%d", *customerID)
		var cid int64 = *customerID
		effective, inherited, err := s.store.EffectiveBindings(ctx, docTypeID, cid)
		if err != nil {
			return nil, apperr.Internal("查询条款绑定失败").WithCause(err)
		}
		dto.EffectiveItems = effective
		dto.Inherited = inherited
	} else {
		effective, _, err := s.store.EffectiveBindings(ctx, docTypeID, 0)
		if err != nil {
			return nil, apperr.Internal("查询条款绑定失败").WithCause(err)
		}
		dto.EffectiveItems = effective
	}
	return dto, nil
}

// SetBinding replaces a group (default when customerID is nil).
func (s *Service) SetBinding(ctx context.Context, docTypeID int64, customerID *int64, clauseIDStrs []string) (*BindingDTO, error) {
	if ok, err := s.store.DocTypeExists(ctx, docTypeID); err != nil {
		return nil, apperr.Internal("校验单据类型失败").WithCause(err)
	} else if !ok {
		return nil, apperr.ValidationField("doc_type_id", "单据类型不存在")
	}
	if customerID != nil {
		if ok, err := s.store.CustomerExists(ctx, *customerID); err != nil {
			return nil, apperr.Internal("校验客户失败").WithCause(err)
		} else if !ok {
			return nil, apperr.ValidationField("customer_id", "客户不存在")
		}
	}
	ids := make([]int64, 0, len(clauseIDStrs))
	seen := map[int64]bool{}
	for _, raw := range clauseIDStrs {
		id, err := httpx.ParseID(raw)
		if err != nil {
			return nil, apperr.ValidationField("clause_ids", "条款 ID 无效")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) > 200 {
		return nil, apperr.Validation("条款数量不能超过 200")
	}
	existing, err := s.store.ExistingClauses(ctx, ids)
	if err != nil {
		return nil, apperr.Internal("校验条款失败").WithCause(err)
	}
	for _, id := range ids {
		enabled, ok := existing[id]
		if !ok {
			return nil, apperr.Validation("所选条款不存在或已删除")
		}
		if !enabled {
			return nil, apperr.Validation("所选条款已停用，无法加入绑定")
		}
	}
	if err := s.store.ReplaceBindings(ctx, docTypeID, customerID, ids); err != nil {
		return nil, apperr.Internal("保存条款绑定失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionBindingUpdate, "doc_clause_binding", fmt.Sprintf("%d", docTypeID),
		map[string]any{"customer_id": customerID, "clause_count": len(ids)})
	return s.GetBinding(ctx, docTypeID, customerID)
}

// CopyDefault copies the default clause group to a customer-specific group.
func (s *Service) CopyDefault(ctx context.Context, docTypeID, customerID int64) (*BindingDTO, error) {
	if ok, err := s.store.DocTypeExists(ctx, docTypeID); err != nil {
		return nil, apperr.Internal("校验单据类型失败").WithCause(err)
	} else if !ok {
		return nil, apperr.ValidationField("doc_type_id", "单据类型不存在")
	}
	if ok, err := s.store.CustomerExists(ctx, customerID); err != nil {
		return nil, apperr.Internal("校验客户失败").WithCause(err)
	} else if !ok {
		return nil, apperr.ValidationField("customer_id", "客户不存在")
	}
	if err := s.store.CopyDefaultBindings(ctx, docTypeID, customerID); err != nil {
		return nil, apperr.Internal("复制默认条款失败").WithCause(err)
	}
	cid := customerID
	s.writeAudit(ctx, audit.ActionBindingUpdate, "doc_clause_binding", fmt.Sprintf("%d", docTypeID),
		map[string]any{"customer_id": customerID, "copied_from_default": true})
	return s.GetBinding(ctx, docTypeID, &cid)
}

// ResolveFor returns the clause snapshots a new document should receive.
func (s *Service) ResolveFor(ctx context.Context, docTypeID, customerID int64) ([]ResolvedClause, error) {
	out, err := s.store.ResolveFor(ctx, docTypeID, customerID)
	if err != nil {
		return nil, apperr.Internal("解析默认条款失败").WithCause(err)
	}
	return out, nil
}
