// Package backup creates and restores ZIP archives containing a mysqldump of
// the database plus every uploaded file under the storage directory.
package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
)

// Options configures the backup service.
type Options struct {
	Dir           string
	StorageDir    string
	DSN           string
	Version       string
	Enabled       bool
	IntervalHours int
	RetentionDays int
	MysqldumpPath string
	MysqlPath     string
	Logger        *slog.Logger
	Audit         *audit.Writer
}

// Info describes one archive file.
type Info struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

// Service creates, lists, downloads and restores backups.
type Service struct {
	opts Options
	mu   sync.Mutex
}

// New builds the backup service.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.IntervalHours <= 0 {
		opts.IntervalHours = 24
	}
	if opts.RetentionDays <= 0 {
		opts.RetentionDays = 30
	}
	return &Service{opts: opts}
}

var archiveNameRE = regexp.MustCompile(`^docforge-\d{8}-\d{6}(-\d+)?\.zip$`)

type manifest struct {
	App        string `json:"app"`
	Version    string `json:"version"`
	Database   string `json:"database"`
	CreatedAt  string `json:"created_at"`
	FilesCount int    `json:"files_count"`
	FilesBytes int64  `json:"files_bytes"`
}

type dbConn struct {
	user, pass, host, port, name string
}

func (s *Service) parseDB() (dbConn, error) {
	cfg, err := mysql.ParseDSN(s.opts.DSN)
	if err != nil {
		return dbConn{}, fmt.Errorf("解析数据库连接串失败: %w", err)
	}
	host, port := "127.0.0.1", "3306"
	if cfg.Addr != "" {
		if h, p, err := splitHostPort(cfg.Addr); err == nil {
			host, port = h, p
		} else {
			host = cfg.Addr
		}
	}
	name := cfg.DBName
	if name == "" {
		return dbConn{}, errors.New("数据库连接串缺少数据库名")
	}
	return dbConn{user: cfg.User, pass: cfg.Passwd, host: host, port: port, name: name}, nil
}

func splitHostPort(addr string) (string, string, error) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return addr, "3306", nil
	}
	return addr[:i], addr[i+1:], nil
}

func (s *Service) findBinary(configured, name string) (string, error) {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	if p, err := exec.LookPath(name); err == nil {
		candidates = append(candidates, p)
	}
	if name == "mysqldump" && s.opts.MysqldumpPath == "" && s.opts.MysqlPath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(s.opts.MysqlPath), exeName("mysqldump")))
	}
	if name == "mysql" && s.opts.MysqlPath == "" && s.opts.MysqldumpPath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(s.opts.MysqldumpPath), exeName("mysql")))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, exeName(name)), filepath.Join(dir, "tools", exeName(name)))
	}
	if runtime.GOOS == "windows" {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if root == "" {
				continue
			}
			candidates = append(candidates, filepath.Join(root, "DocForge", "mysql", "bin", exeName(name)))
		}
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("未找到 %s，请在配置 backup.mysqldump_path / backup.mysql_path 中指定", name)
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (s *Service) dumpCommand(ctx context.Context, db dbConn, out io.Writer) error {
	bin, err := s.findBinary(s.opts.MysqldumpPath, "mysqldump")
	if err != nil {
		return err
	}
	args := []string{
		"--single-transaction", "--quick", "--default-character-set=utf8mb4",
		"--skip-add-locks", "--set-gtid-purged=OFF",
		"-h", db.host, "-P", db.port, "-u", db.user, "--databases", db.name,
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+db.pass)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("mysqldump 失败: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Create writes a new backup archive synchronously.
func (s *Service) Create(ctx context.Context) (*Info, error) {
	if !s.mu.TryLock() {
		return nil, apperr.Conflict("备份或还原正在进行中，请稍后再试")
	}
	defer s.mu.Unlock()
	return s.createLocked(ctx)
}

func (s *Service) createLocked(ctx context.Context) (*Info, error) {
	db, err := s.parseDB()
	if err != nil {
		return nil, apperr.Internal(err.Error())
	}
	if err := os.MkdirAll(s.opts.Dir, 0o755); err != nil {
		return nil, apperr.Internal("创建备份目录失败").WithCause(err)
	}
	now := time.Now()
	base := "docforge-" + now.Format("20060102-150405")
	finalName := base + ".zip"
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(s.opts.Dir, finalName)); os.IsNotExist(err) {
			break
		}
		finalName = fmt.Sprintf("%s-%d.zip", base, i)
	}
	finalPath := filepath.Join(s.opts.Dir, finalName)
	tmpPath := finalPath + ".tmp"
	tmp, err := os.Create(tmpPath)
	if err != nil {
		return nil, apperr.Internal("创建备份文件失败").WithCause(err)
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	zw := zip.NewWriter(tmp)

	// 1. database.sql
	sqlW, err := zw.Create("database.sql")
	if err != nil {
		cleanup()
		return nil, apperr.Internal("写入备份失败").WithCause(err)
	}
	if err := s.dumpCommand(ctx, db, sqlW); err != nil {
		_ = zw.Close()
		cleanup()
		return nil, apperr.Internal("导出数据库失败：" + err.Error())
	}

	// 2. files/...
	filesCount := 0
	var filesBytes int64
	if s.opts.StorageDir != "" {
		root := filepath.Clean(s.opts.StorageDir)
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, werr error) error {
			if werr != nil || d == nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				return nil
			}
			f, oerr := os.Open(path)
			if oerr != nil {
				return nil
			}
			defer f.Close()
			hdr := &zip.FileHeader{Name: "files/" + filepath.ToSlash(rel), Method: zip.Deflate, Modified: now}
			w, cerr := zw.CreateHeader(hdr)
			if cerr != nil {
				return nil
			}
			n, _ := io.Copy(w, f)
			filesCount++
			filesBytes += n
			return nil
		})
	}

	// 3. manifest.json
	mf := manifest{
		App: "docforge", Version: s.opts.Version, Database: db.name,
		CreatedAt: now.Format(time.RFC3339), FilesCount: filesCount, FilesBytes: filesBytes,
	}
	mw, err := zw.Create("manifest.json")
	if err == nil {
		enc := json.NewEncoder(mw)
		enc.SetIndent("", "  ")
		_ = enc.Encode(mf)
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return nil, apperr.Internal("写入备份失败").WithCause(err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return nil, apperr.Internal("写入备份失败").WithCause(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, apperr.Internal("写入备份失败").WithCause(err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, apperr.Internal("保存备份失败").WithCause(err)
	}
	s.prune()
	st, _ := os.Stat(finalPath)
	info := &Info{Name: finalName, SizeBytes: st.Size(), CreatedAt: st.ModTime().Format(time.RFC3339)}
	if s.opts.Audit != nil {
		_ = s.opts.Audit.Write(ctx, nil, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionBackup, Resource: "sys_backup", ResourceID: finalName,
			Detail: map[string]any{"size_bytes": info.SizeBytes, "files_count": filesCount},
		})
	}
	s.opts.Logger.Info("backup created", "name", finalName, "size_bytes", info.SizeBytes, "files", filesCount)
	return info, nil
}

func (s *Service) prune() {
	cutoff := time.Now().AddDate(0, 0, -s.opts.RetentionDays)
	entries, err := os.ReadDir(s.opts.Dir)
	if err != nil {
		return
	}
	var archives []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && archiveNameRE.MatchString(e.Name()) {
			archives = append(archives, e)
		}
	}
	sort.Slice(archives, func(i, j int) bool { return archives[i].Name() > archives[j].Name() })
	for i, e := range archives {
		if i == 0 {
			continue // always keep newest
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(s.opts.Dir, e.Name()))
		}
	}
}

// List returns backup archives newest first.
func (s *Service) List() ([]Info, error) {
	entries, err := os.ReadDir(s.opts.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Info{}, nil
		}
		return nil, apperr.Internal("读取备份目录失败").WithCause(err)
	}
	out := []Info{}
	for _, e := range entries {
		if e.IsDir() || !archiveNameRE.MatchString(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, Info{Name: e.Name(), SizeBytes: info.Size(), CreatedAt: info.ModTime().Format(time.RFC3339)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// ArchivePath validates a backup name and returns its absolute path.
func (s *Service) ArchivePath(name string) (string, error) {
	if !archiveNameRE.MatchString(name) {
		return "", apperr.Validation("备份文件名无效")
	}
	p := filepath.Join(s.opts.Dir, name)
	if _, err := os.Stat(p); err != nil {
		return "", apperr.NotFound("备份文件不存在")
	}
	return p, nil
}

// Restore replaces the database and storage files from an archive.
func (s *Service) Restore(ctx context.Context, name string) error {
	if !s.mu.TryLock() {
		return apperr.Conflict("备份或还原正在进行中，请稍后再试")
	}
	defer s.mu.Unlock()
	archivePath, err := s.ArchivePath(name)
	if err != nil {
		return err
	}
	db, err := s.parseDB()
	if err != nil {
		return apperr.Internal(err.Error())
	}
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return apperr.Validation("无法打开备份文件")
	}
	defer zr.Close()

	workDir, err := os.MkdirTemp(s.opts.Dir, ".restore-")
	if err != nil {
		return apperr.Internal("创建还原临时目录失败").WithCause(err)
	}
	defer os.RemoveAll(workDir)
	filesDir := filepath.Join(workDir, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return apperr.Internal("创建还原临时目录失败").WithCause(err)
	}
	sqlPath := filepath.Join(workDir, "database.sql")
	sqlFile, err := os.Create(sqlPath)
	if err != nil {
		return apperr.Internal("创建还原临时文件失败").WithCause(err)
	}
	haveFiles := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		nm := f.Name
		if strings.Contains(nm, "\\") || strings.HasPrefix(nm, "/") || strings.Contains(nm, "..") {
			_ = sqlFile.Close()
			return apperr.Validation("备份文件包含非法路径")
		}
		switch {
		case nm == "database.sql":
			rc, err := f.Open()
			if err != nil {
				_ = sqlFile.Close()
				return apperr.Validation("读取备份文件失败")
			}
			_, _ = io.Copy(sqlFile, io.LimitReader(rc, 4<<30))
			_ = rc.Close()
		case strings.HasPrefix(nm, "files/"):
			rel := strings.TrimPrefix(nm, "files/")
			target := filepath.Join(filesDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				_ = sqlFile.Close()
				return apperr.Internal("解压备份文件失败").WithCause(err)
			}
			out, err := os.Create(target)
			if err != nil {
				_ = sqlFile.Close()
				return apperr.Internal("解压备份文件失败").WithCause(err)
			}
			rc, err := f.Open()
			if err == nil {
				_, _ = io.Copy(out, rc)
				_ = rc.Close()
			}
			_ = out.Close()
			haveFiles = true
		}
	}
	_ = sqlFile.Close()

	// Restore database via the mysql client.
	bin, err := s.findBinary(s.opts.MysqlPath, "mysql")
	if err != nil {
		return apperr.Internal(err.Error())
	}
	args := []string{"--default-character-set=utf8mb4", "-h", db.host, "-P", db.port, "-u", db.user, db.name}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+db.pass)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	src, err := os.Open(sqlPath)
	if err != nil {
		return apperr.Internal("读取还原 SQL 失败").WithCause(err)
	}
	cmd.Stdin = src
	if err := cmd.Run(); err != nil {
		_ = src.Close()
		return apperr.Internal("还原数据库失败: " + strings.TrimSpace(stderr.String()))
	}
	_ = src.Close()

	// Restore uploaded files by swapping the storage directory.
	if haveFiles && s.opts.StorageDir != "" {
		root := filepath.Clean(s.opts.StorageDir)
		backupOld := root + ".restore-old-" + time.Now().Format("20060102-150405")
		if _, serr := os.Stat(root); serr == nil {
			if rerr := os.Rename(root, backupOld); rerr != nil {
				return apperr.Internal("替换存储目录失败").WithCause(rerr)
			}
		}
		if rerr := os.Rename(filesDir, root); rerr != nil {
			_ = os.Rename(backupOld, root)
			return apperr.Internal("替换存储目录失败").WithCause(rerr)
		}
		_ = os.RemoveAll(backupOld)
	}
	if s.opts.Audit != nil {
		_ = s.opts.Audit.Write(ctx, nil, audit.ActorFrom(ctx), audit.Entry{
			Action: audit.ActionRestore, Resource: "sys_backup", ResourceID: name,
			Detail: map[string]any{"database": db.name},
		})
	}
	s.opts.Logger.Warn("backup restored", "name", name)
	return nil
}

// StartScheduler runs periodic automatic backups until ctx is cancelled.
func (s *Service) StartScheduler(ctx context.Context) {
	if !s.opts.Enabled {
		return
	}
	interval := time.Duration(s.opts.IntervalHours) * time.Hour
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if s.dueForBackup(interval) {
					if _, err := s.Create(ctx); err != nil {
						s.opts.Logger.Warn("scheduled backup failed", "error", err.Error())
					}
				}
			}
		}
	}()
}

func (s *Service) dueForBackup(interval time.Duration) bool {
	items, err := s.List()
	if err != nil {
		return false
	}
	if len(items) == 0 {
		return true
	}
	t, err := time.Parse(time.RFC3339, items[0].CreatedAt)
	if err != nil {
		return false
	}
	return time.Since(t) >= interval
}
