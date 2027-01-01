// Package company maintains the single-row company profile (sys_company).
package company

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/httpx"
)

// DTO is the API representation of the company profile.
type DTO struct {
	Name            string `json:"name"`
	ShortName       string `json:"short_name"`
	Address         string `json:"address"`
	Phone           string `json:"phone"`
	Email           string `json:"email"`
	TaxNo           string `json:"tax_no"`
	BankName        string `json:"bank_name"`
	BankAccount     string `json:"bank_account"`
	LogoFileID      string `json:"logo_file_id"`
	SealFileID      string `json:"seal_file_id"`
	SignatureFileID string `json:"signature_file_id"`
	UpdatedAt       string `json:"updated_at"`
}

// Input is the update payload.
type Input struct {
	Name            string `json:"name,omitempty"`
	ShortName       string `json:"short_name,omitempty"`
	Address         string `json:"address,omitempty"`
	Phone           string `json:"phone,omitempty"`
	Email           string `json:"email,omitempty"`
	TaxNo           string `json:"tax_no,omitempty"`
	BankName        string `json:"bank_name,omitempty"`
	BankAccount     string `json:"bank_account,omitempty"`
	LogoFileID      string `json:"logo_file_id,omitempty"`
	SealFileID      string `json:"seal_file_id,omitempty"`
	SignatureFileID string `json:"signature_file_id,omitempty"`
}

// row is the persisted company row.
type row struct {
	Name            string
	ShortName       string
	Address         string
	Phone           string
	Email           string
	TaxNo           string
	BankName        string
	BankAccount     string
	LogoFileID      int64
	SealFileID      int64
	SignatureFileID int64
	UpdatedAt       time.Time
}

func (r row) toDTO() DTO {
	dto := DTO{
		Name:        r.Name,
		ShortName:   r.ShortName,
		Address:     r.Address,
		Phone:       r.Phone,
		Email:       r.Email,
		TaxNo:       r.TaxNo,
		BankName:    r.BankName,
		BankAccount: r.BankAccount,
	}
	if r.LogoFileID > 0 {
		dto.LogoFileID = itoa(r.LogoFileID)
	}
	if r.SealFileID > 0 {
		dto.SealFileID = itoa(r.SealFileID)
	}
	if r.SignatureFileID > 0 {
		dto.SignatureFileID = itoa(r.SignatureFileID)
	}
	dto.UpdatedAt = r.UpdatedAt.UTC().Format(time.RFC3339)
	return dto
}

// Store persists the company row.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the company store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

// Seed ensures the single company row exists.
func (s *Store) Seed(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO sys_company (id, name) VALUES (1, '我的公司')`)
	return err
}

// Get loads the company row.
func (s *Store) Get(ctx context.Context) (*row, error) {
	var r row
	var shortName, address, phone, email, taxNo, bankName, bankAccount sql.NullString
	var logo, seal, sig sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT name, short_name, address, phone, email, tax_no, bank_name, bank_account,
		       logo_file_id, seal_file_id, signature_file_id, updated_at
		FROM sys_company WHERE id = 1`).
		Scan(&r.Name, &shortName, &address, &phone, &email, &taxNo, &bankName, &bankAccount, &logo, &seal, &sig, &r.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &row{Name: "我的公司"}, nil
		}
		return nil, err
	}
	r.ShortName = shortName.String
	r.Address = address.String
	r.Phone = phone.String
	r.Email = email.String
	r.TaxNo = taxNo.String
	r.BankName = bankName.String
	r.BankAccount = bankAccount.String
	r.LogoFileID = logo.Int64
	r.SealFileID = seal.Int64
	r.SignatureFileID = sig.Int64
	return &r, nil
}

// Service implements company profile operations.
type Service struct {
	store *Store
	db    *sql.DB
	audit *audit.Writer
}

// NewService builds the company service.
func NewService(store *Store, auditWriter *audit.Writer) *Service {
	return &Service{store: store, db: store.db, audit: auditWriter}
}

// Get returns the company profile.
func (s *Service) Get(ctx context.Context) (*DTO, error) {
	r, err := s.store.Get(ctx)
	if err != nil {
		return nil, apperr.Internal("读取公司信息失败").WithCause(err)
	}
	dto := r.toDTO()
	return &dto, nil
}

// Update validates and saves the company profile.
func (s *Service) Update(ctx context.Context, in Input) (*DTO, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, apperr.ValidationField("name", "公司名称不能为空")
	}
	fields := []struct {
		key, label, val string
		max             int
	}{
		{"name", "公司名称", name, 128},
		{"short_name", "简称", strings.TrimSpace(in.ShortName), 64},
		{"address", "地址", strings.TrimSpace(in.Address), 255},
		{"phone", "电话", strings.TrimSpace(in.Phone), 64},
		{"email", "邮箱", strings.TrimSpace(in.Email), 128},
		{"tax_no", "税号", strings.TrimSpace(in.TaxNo), 64},
		{"bank_name", "开户行", strings.TrimSpace(in.BankName), 128},
		{"bank_account", "银行账号", strings.TrimSpace(in.BankAccount), 64},
	}
	for _, f := range fields {
		if utf8.RuneCountInString(f.val) > f.max {
			return nil, apperr.ValidationField(f.key, f.label+"超过长度限制")
		}
	}
	logoID, err := s.verifyFileID(ctx, in.LogoFileID, "logo_file_id")
	if err != nil {
		return nil, err
	}
	sealID, err := s.verifyFileID(ctx, in.SealFileID, "seal_file_id")
	if err != nil {
		return nil, err
	}
	sigID, err := s.verifyFileID(ctx, in.SignatureFileID, "signature_file_id")
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, apperr.Internal("保存公司信息失败").WithCause(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		UPDATE sys_company SET name = ?, short_name = ?, address = ?, phone = ?, email = ?, tax_no = ?,
		       bank_name = ?, bank_account = ?, logo_file_id = ?, seal_file_id = ?, signature_file_id = ?
		WHERE id = 1`,
		name, nullStr(strings.TrimSpace(in.ShortName)), nullStr(strings.TrimSpace(in.Address)),
		nullStr(strings.TrimSpace(in.Phone)), nullStr(strings.TrimSpace(in.Email)), nullStr(strings.TrimSpace(in.TaxNo)),
		nullStr(strings.TrimSpace(in.BankName)), nullStr(strings.TrimSpace(in.BankAccount)),
		nullID(logoID), nullID(sealID), nullID(sigID))
	if err != nil {
		return nil, apperr.Internal("保存公司信息失败").WithCause(err)
	}
	if s.audit != nil {
		if err := s.audit.Write(ctx, tx, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionUpdate, Resource: "sys_company", ResourceID: "1",
			Detail: map[string]any{"name": name},
		}); err != nil {
			return nil, apperr.Internal("写入审计日志失败").WithCause(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, apperr.Internal("保存公司信息失败").WithCause(err)
	}
	return s.Get(ctx)
}

func (s *Service) verifyFileID(ctx context.Context, raw, field string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	id, err := httpx.ParseID(raw)
	if err != nil {
		return 0, apperr.ValidationField(field, "文件 ID 无效")
	}
	var kind string
	err = s.db.QueryRowContext(ctx, `SELECT kind FROM sys_file WHERE id = ?`, id).Scan(&kind)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, apperr.ValidationField(field, "文件不存在，请重新上传")
		}
		return 0, apperr.Internal("校验文件失败").WithCause(err)
	}
	switch kind {
	case "LOGO", "SEAL", "SIGNATURE", "ASSET":
		return id, nil
	default:
		return 0, apperr.ValidationField(field, "文件类型无效")
	}
}

type getCompanyInput struct{}

type updateCompanyInput struct {
	Body Input
}

// Register mounts the company routes.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "company.get", Method: "GET", Path: "/api/v1/company",
		Summary: "读取公司信息", Tags: []string{"company"},
		Security:    []map[string][]string{{"bearerAuth": {}}},
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCompanyView)},
	}, func(ctx context.Context, _ *getCompanyInput) (*httpx.Out[DTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		dto, err := svc.Get(ctx)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "company.update", Method: "PUT", Path: "/api/v1/company",
		Summary: "更新公司信息", Tags: []string{"company"},
		Security:    []map[string][]string{{"bearerAuth": {}}},
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCompanyManage)},
	}, func(ctx context.Context, in *updateCompanyInput) (*httpx.Out[DTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		dto, err := svc.Update(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
