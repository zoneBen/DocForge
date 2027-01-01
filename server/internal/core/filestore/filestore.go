// Package filestore stores uploaded/rendered files on local disk.
package filestore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

// ErrInvalidKey signals a storage key escaping the storage root.
var ErrInvalidKey = errors.New("filestore: invalid storage key")

// Saved describes a stored blob.
type Saved struct {
	StorageKey string
	SizeBytes  int64
	SHA256     string
}

// Store is a root-directory backed blob store. Keys use forward slashes and
// are always relative to Root().
type Store struct {
	root string
}

// New creates the root directory if needed and returns a Store.
func New(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &Store{root: abs}, nil
}

// Root returns the absolute root directory.
func (s *Store) Root() string { return s.root }

// Resolve converts a storage key into a safe absolute path under root.
func (s *Store) Resolve(key string) (string, error) {
	key = strings.ReplaceAll(strings.TrimSpace(key), "\\", "/")
	key = strings.TrimPrefix(key, "/")
	if key == "" || strings.Contains(key, "\x00") {
		return "", ErrInvalidKey
	}
	clean := path.Clean(key)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", ErrInvalidKey
	}
	abs := filepath.Join(s.root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(s.root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalidKey
	}
	return abs, nil
}

// SaveKey streams r into the given storage key atomically, returning size and sha256.
func (s *Store) SaveKey(key string, r io.Reader) (Saved, error) {
	abs, err := s.Resolve(key)
	if err != nil {
		return Saved{}, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Saved{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".tmp-*")
	if err != nil {
		return Saved{}, err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), r)
	if err != nil {
		_ = tmp.Close()
		return Saved{}, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return Saved{}, err
	}
	if err := tmp.Close(); err != nil {
		return Saved{}, err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return Saved{}, err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		return Saved{}, err
	}
	tmpName = ""
	return Saved{
		StorageKey: strings.ReplaceAll(path.Clean(strings.ReplaceAll(key, "\\", "/")), "\\", "/"),
		SizeBytes:  n,
		SHA256:     hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// SaveBytes writes b at the given key.
func (s *Store) SaveBytes(key string, b []byte) (Saved, error) {
	return s.SaveKey(key, strings.NewReader(string(b)))
}

// Open opens a stored blob for reading.
func (s *Store) Open(key string) (*os.File, error) {
	abs, err := s.Resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(abs)
}

// ReadBytes reads a stored blob fully.
func (s *Store) ReadBytes(key string) ([]byte, error) {
	abs, err := s.Resolve(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(abs)
}

// Exists reports whether the blob exists.
func (s *Store) Exists(key string) bool {
	abs, err := s.Resolve(key)
	if err != nil {
		return false
	}
	st, err := os.Stat(abs)
	return err == nil && !st.IsDir()
}

// Remove deletes a blob (missing files are not an error).
func (s *Store) Remove(key string) error {
	abs, err := s.Resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// AbsPath returns the absolute path for a key (for rendering/archiving).
func (s *Store) AbsPath(key string) (string, error) {
	return s.Resolve(key)
}

// FileURL converts an absolute path into a file:// URL usable on Windows too.
func FileURL(abs string) string {
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return "file://" + slashed
}

// SanitizeFilename strips directories and control characters from a client filename.
func SanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 32 || r == 127:
			continue
		case r == '<' || r == '>' || r == ':' || r == '"' || r == '|' || r == '?' || r == '*':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ". ")
	runes := []rune(out)
	if len(runes) > 180 {
		out = string(runes[:180])
	}
	if out == "" {
		return "file"
	}
	return out
}

// Extension returns the lower-case file extension including the dot.
func Extension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	for _, r := range ext {
		if r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return ""
		}
	}
	if len(ext) > 10 {
		return ""
	}
	return ext
}

// NormalizeExtension returns a safe extension (empty string if illegal).
func NormalizeExtension(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	for _, r := range ext[1:] {
		if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') {
			return ""
		}
	}
	if len(ext) > 10 {
		return ""
	}
	return ext
}

// ShardKey builds a content-addressed key "<prefix>/<aa>/<sha256><ext>".
func ShardKey(prefix, sha, ext string) string {
	sum := sha
	if len(sum) >= 2 {
		return fmt.Sprintf("%s/%s/%s%s", prefix, sum[:2], sum, ext)
	}
	return fmt.Sprintf("%s/%s%s", prefix, sum, ext)
}
