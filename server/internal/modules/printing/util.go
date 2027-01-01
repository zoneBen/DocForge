package printing

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"docforge/server/internal/core/apperr"
)

func parseID64(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("无效的 ID")
	}
	return id, nil
}

func walkFiles(root string, fn func(path string, size int64, mod time.Time)) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		fn(path, info.Size(), info.ModTime())
		return nil
	})
}

func removeFile(path string) error { return os.Remove(path) }

// CustomerExists checks a live customer row (used by template binding validation).
func (s *Store) CustomerExists(ctx context.Context, id int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM md_customer WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// LatestArchiveFileID returns the newest archived PDF file id for a document.
func (s *Store) LatestArchiveFileID(ctx context.Context, docID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		SELECT f.id FROM doc_print_log l
		JOIN sys_file f ON f.id = l.file_id AND f.kind = 'PDF_ARCHIVE'
		WHERE l.document_id = ? AND l.result = 'SUCCESS'
		ORDER BY l.id DESC LIMIT 1`, docID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// DocTypeHasDefaultTemplate reports whether the doc type has a default template.
func (s *Store) DocTypeHasDefaultTemplate(ctx context.Context, docTypeID int64) (bool, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_template WHERE doc_type_id = ? AND is_default = 1 AND deleted_at IS NULL`, docTypeID).Scan(&n)
	return n > 0, err
}

// EnsureDefaultTemplateBinding inserts a default-slot binding when none exists.
func (s *Store) EnsureDefaultTemplateBinding(ctx context.Context, docTypeID, templateID int64) error {
	var n int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_template_binding WHERE doc_type_id = ? AND customer_id IS NULL`, docTypeID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_template_binding (template_id, doc_type_id, customer_id, priority, is_default)
		VALUES (?, ?, NULL, 100, 1)`, templateID, docTypeID)
	return err
}
