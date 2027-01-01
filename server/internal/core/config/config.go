// Package config loads DocForge server configuration.
// Precedence: DOCFORGE_* env > YAML file > built-in defaults.
package config

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const envPrefix = "DOCFORGE_"

// Config is the full server configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Auth     AuthConfig     `yaml:"auth"`
	Log      LogConfig      `yaml:"log"`
	Storage  StorageConfig  `yaml:"storage"`
	Print    PrintConfig    `yaml:"print"`
	Backup   BackupConfig   `yaml:"backup"`
	App      AppConfig      `yaml:"app"`
}

// ServerConfig holds HTTP listener settings.
type ServerConfig struct {
	Bind                   string   `yaml:"bind"`
	PublicURL              string   `yaml:"public_url"`
	AllowedOrigins         []string `yaml:"allowed_origins"`
	ReadTimeoutSeconds     int      `yaml:"read_timeout_seconds"`
	WriteTimeoutSeconds    int      `yaml:"write_timeout_seconds"`
	IdleTimeoutSeconds     int      `yaml:"idle_timeout_seconds"`
	ShutdownTimeoutSeconds int      `yaml:"shutdown_timeout_seconds"`
}

// DatabaseConfig holds MySQL settings.
type DatabaseConfig struct {
	DSN             string `yaml:"dsn"`
	MaxOpen         int    `yaml:"max_open"`
	MaxIdle         int    `yaml:"max_idle"`
	ConnMaxLifetime string `yaml:"conn_max_lifetime"`
}

// AuthConfig holds JWT and token lifetime settings.
type AuthConfig struct {
	JWTSecret        string `yaml:"jwt_secret"`
	Issuer           string `yaml:"issuer"`
	AccessTTLMinutes int    `yaml:"access_ttl_minutes"`
	RefreshTTLDays   int    `yaml:"refresh_ttl_days"`
}

// LogConfig holds logger settings.
type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// StorageConfig holds upload storage settings.
type StorageConfig struct {
	Dir         string `yaml:"dir"`
	MaxUploadMB int    `yaml:"max_upload_mb"`
}

// PrintConfig holds PDF rendering settings.
type PrintConfig struct {
	Enabled        bool   `yaml:"enabled"`
	BrowserPath    string `yaml:"browser_path"`
	BrowserURL     string `yaml:"browser_url"`
	CacheDir       string `yaml:"cache_dir"`
	ArchiveDir     string `yaml:"archive_dir"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	Concurrency    int    `yaml:"concurrency"`
	MaxCacheMB     int    `yaml:"max_cache_mb"`
	NoSandbox      bool   `yaml:"no_sandbox"`
	AllowNetwork   bool   `yaml:"allow_network"`
}

// BackupConfig holds backup settings.
type BackupConfig struct {
	Enabled       bool   `yaml:"enabled"`
	Dir           string `yaml:"dir"`
	IntervalHours int    `yaml:"interval_hours"`
	RetentionDays int    `yaml:"retention_days"`
	MysqldumpPath string `yaml:"mysqldump_path"`
	MysqlPath     string `yaml:"mysql_path"`
}

// AppConfig holds application metadata.
type AppConfig struct {
	ServerVersion string `yaml:"server_version"`
}

// Default returns the built-in defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Bind:                   "127.0.0.1:8080",
			AllowedOrigins:         []string{},
			ReadTimeoutSeconds:     30,
			WriteTimeoutSeconds:    60,
			IdleTimeoutSeconds:     120,
			ShutdownTimeoutSeconds: 15,
		},
		Database: DatabaseConfig{
			MaxOpen:         20,
			MaxIdle:         5,
			ConnMaxLifetime: "30m",
		},
		Auth: AuthConfig{
			Issuer:           "docforge",
			AccessTTLMinutes: 15,
			RefreshTTLDays:   7,
		},
		Log: LogConfig{Level: "info", Format: "json"},
		Storage: StorageConfig{
			Dir:         "./data/files",
			MaxUploadMB: 6,
		},
		Print: PrintConfig{
			Enabled:        true,
			CacheDir:       "./data/pdf-cache",
			ArchiveDir:     "./data/archive",
			TimeoutSeconds: 15,
			Concurrency:    2,
			MaxCacheMB:     1024,
			NoSandbox:      false,
			AllowNetwork:   false,
		},
		Backup: BackupConfig{
			Enabled:       true,
			Dir:           "./data/backups",
			IntervalHours: 24,
			RetentionDays: 30,
		},
		App: AppConfig{ServerVersion: "dev"},
	}
}

// Load reads defaults, overlays the YAML file (when non-empty and present),
// then applies DOCFORGE_* environment overrides.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("read config: %w", err)
			}
		} else if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	applyEnv(reflect.ValueOf(cfg).Elem(), envPrefix)
	return cfg, nil
}

// applyEnv walks the struct and overrides fields from env vars named
// DOCFORGE_<YAML_PATH_UPPER_SNAKE>.
func applyEnv(v reflect.Value, prefix string) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := strings.Split(f.Tag.Get("yaml"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		name := prefix + strings.ToUpper(strings.ReplaceAll(tag, "-", "_"))
		fv := v.Field(i)
		if fv.Kind() == reflect.Struct {
			applyEnv(fv, name+"_")
			continue
		}
		raw, ok := os.LookupEnv(name)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		raw = strings.TrimSpace(raw)
		switch fv.Kind() {
		case reflect.String:
			fv.SetString(raw)
		case reflect.Bool:
			if b, err := strconv.ParseBool(raw); err == nil {
				fv.SetBool(b)
			}
		case reflect.Int:
			if n, err := strconv.Atoi(raw); err == nil {
				fv.SetInt(int64(n))
			}
		case reflect.Int64:
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
				fv.SetInt(n)
			}
		case reflect.Slice:
			if fv.Type().Elem().Kind() == reflect.String {
				parts := []string{}
				for _, p := range strings.Split(raw, ",") {
					if p = strings.TrimSpace(p); p != "" {
						parts = append(parts, p)
					}
				}
				fv.Set(reflect.ValueOf(parts))
			}
		}
	}
}

// ValidateForOpenAPI validates only what is needed to build routes/schemas.
func (c *Config) ValidateForOpenAPI() error {
	if strings.TrimSpace(c.Server.Bind) == "" {
		return fmt.Errorf("server.bind is required")
	}
	return nil
}

// ValidateForServer validates the configuration required to serve traffic.
func (c *Config) ValidateForServer() error {
	if strings.TrimSpace(c.Database.DSN) == "" {
		return fmt.Errorf("database.dsn is required (set DOCFORGE_DATABASE_DSN)")
	}
	if !strings.Contains(c.Database.DSN, "parseTime=true") {
		return fmt.Errorf("database.dsn must contain parseTime=true")
	}
	if c.Database.MaxOpen <= 0 {
		return fmt.Errorf("database.max_open must be > 0")
	}
	if c.Database.MaxIdle < 0 || c.Database.MaxIdle > c.Database.MaxOpen {
		return fmt.Errorf("database.max_idle must be between 0 and max_open")
	}
	if _, err := c.Database.ConnMaxLifetimeDuration(); err != nil {
		return err
	}
	if len(c.Auth.JWTSecret) < 32 {
		return fmt.Errorf("auth.jwt_secret must be at least 32 characters (set DOCFORGE_AUTH_JWT_SECRET)")
	}
	if c.Auth.AccessTTLMinutes <= 0 {
		return fmt.Errorf("auth.access_ttl_minutes must be > 0")
	}
	if c.Auth.RefreshTTLDays <= 0 {
		return fmt.Errorf("auth.refresh_ttl_days must be > 0")
	}
	if c.Auth.Issuer == "" {
		c.Auth.Issuer = "docforge"
	}
	if strings.TrimSpace(c.Storage.Dir) == "" {
		c.Storage.Dir = "./data/files"
	}
	if c.Storage.MaxUploadMB <= 0 {
		c.Storage.MaxUploadMB = 6
	}
	if strings.TrimSpace(c.Print.CacheDir) == "" {
		c.Print.CacheDir = "./data/pdf-cache"
	}
	if strings.TrimSpace(c.Print.ArchiveDir) == "" {
		c.Print.ArchiveDir = "./data/archive"
	}
	if c.Print.TimeoutSeconds <= 0 {
		c.Print.TimeoutSeconds = 15
	}
	if c.Print.Concurrency <= 0 {
		c.Print.Concurrency = 2
	}
	if c.Print.Concurrency > 8 {
		c.Print.Concurrency = 8
	}
	if c.Print.MaxCacheMB <= 0 {
		c.Print.MaxCacheMB = 1024
	}
	if strings.TrimSpace(c.Backup.Dir) == "" {
		c.Backup.Dir = "./data/backups"
	}
	if c.Backup.IntervalHours <= 0 {
		c.Backup.IntervalHours = 24
	}
	if c.Backup.RetentionDays <= 0 {
		c.Backup.RetentionDays = 30
	}
	if c.App.ServerVersion == "" {
		c.App.ServerVersion = "dev"
	}
	return nil
}

// ConnMaxLifetimeDuration parses conn_max_lifetime (default 30m).
func (c *DatabaseConfig) ConnMaxLifetimeDuration() (time.Duration, error) {
	if strings.TrimSpace(c.ConnMaxLifetime) == "" {
		return 30 * time.Minute, nil
	}
	d, err := time.ParseDuration(c.ConnMaxLifetime)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("database.conn_max_lifetime is invalid")
	}
	return d, nil
}

// AccessTTL returns the access token lifetime.
func (c *AuthConfig) AccessTTL() time.Duration {
	return time.Duration(c.AccessTTLMinutes) * time.Minute
}

// RefreshTTL returns the refresh token lifetime.
func (c *AuthConfig) RefreshTTL() time.Duration {
	return time.Duration(c.RefreshTTLDays) * 24 * time.Hour
}
