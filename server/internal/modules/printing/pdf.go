package printing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// ErrRendererUnavailable is returned when no browser is configured/found.
var ErrRendererUnavailable = errors.New("print renderer unavailable")

// RendererConfig configures the headless Chromium PDF renderer.
type RendererConfig struct {
	Enabled     bool
	BrowserPath string
	BrowserURL  string
	Timeout     time.Duration
	Concurrency int
	NoSandbox   bool
}

// PrintOptions describes the physical paper for one render.
type PrintOptions struct {
	PaperWidthMM   float64
	PaperHeightMM  float64
	MarginTopMM    float64
	MarginRightMM  float64
	MarginBottomMM float64
	MarginLeftMM   float64
	FooterHTML     string
}

// PDFRenderer renders HTML to PDF via chromedp (local Chrome/Edge or a remote
// headless Chromium such as the Docker sidecar).
type PDFRenderer struct {
	cfg         RendererConfig
	browserPath string
	sem         chan struct{}
	logger      *slog.Logger
}

// NewPDFRenderer builds a renderer. When no browser is found the renderer
// stays unavailable and Render returns ErrRendererUnavailable.
func NewPDFRenderer(cfg RendererConfig, logger *slog.Logger) *PDFRenderer {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 2
	}
	if cfg.Concurrency > 8 {
		cfg.Concurrency = 8
	}
	if logger == nil {
		logger = slog.Default()
	}
	r := &PDFRenderer{cfg: cfg, sem: make(chan struct{}, cfg.Concurrency), logger: logger}
	if cfg.Enabled && strings.TrimSpace(cfg.BrowserURL) == "" {
		if p := strings.TrimSpace(cfg.BrowserPath); p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				r.browserPath = p
			} else {
				logger.Warn("configured PDF browser path not found", "path", p)
			}
		} else {
			r.browserPath = detectBrowser()
		}
		if r.browserPath == "" {
			logger.Warn("no Chrome/Edge browser found for PDF rendering; set DOCFORGE_PRINT_BROWSER_PATH or install Chrome/Edge")
		}
	}
	return r
}

// Available reports whether rendering can be attempted.
func (r *PDFRenderer) Available() bool {
	return r != nil && r.cfg.Enabled && (r.browserPath != "" || strings.TrimSpace(r.cfg.BrowserURL) != "")
}

// BrowserPath returns the detected local browser path (empty for remote mode).
func (r *PDFRenderer) BrowserPath() string {
	if r == nil {
		return ""
	}
	return r.browserPath
}

// RemoteURL returns the configured remote browser websocket URL.
func (r *PDFRenderer) RemoteURL() string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.cfg.BrowserURL)
}

func browserExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// detectBrowser searches common Chrome/Edge install locations.
func detectBrowser() string {
	if env := strings.TrimSpace(os.Getenv("DOCFORGE_PDF_BROWSER")); env != "" {
		if browserExists(env) {
			return env
		}
	}
	switch runtime.GOOS {
	case "windows":
		roots := []string{
			os.Getenv("ProgramFiles"),
			os.Getenv("ProgramFiles(x86)"),
			os.Getenv("LOCALAPPDATA"),
		}
		for _, root := range roots {
			if root == "" {
				continue
			}
			for _, rel := range []string{
				filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
			} {
				p := filepath.Join(root, rel)
				if browserExists(p) {
					return p
				}
			}
		}
	case "darwin":
		for _, p := range []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		} {
			if browserExists(p) {
				return p
			}
		}
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
		for _, p := range []string{"/usr/bin/google-chrome", "/usr/bin/chromium", "/snap/bin/chromium"} {
			if browserExists(p) {
				return p
			}
		}
	}
	return ""
}

func normalizeRemoteURL(raw string) string {
	u := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(u, "http://"):
		u = "ws://" + strings.TrimPrefix(u, "http://")
	case strings.HasPrefix(u, "https://"):
		u = "wss://" + strings.TrimPrefix(u, "https://")
	case !strings.Contains(u, "://"):
		if strings.HasSuffix(u, ":443") {
			u = "wss://" + u
		} else {
			u = "ws://" + u
		}
	}
	return u
}

func fileURLOf(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// Render converts an HTML document into a PDF.
func (r *PDFRenderer) Render(ctx context.Context, html string, opt PrintOptions) ([]byte, error) {
	if !r.Available() {
		return nil, ErrRendererUnavailable
	}
	select {
	case r.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-r.sem }()

	renderCtx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()

	tmpDir, err := os.MkdirTemp("", "df-render-")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	htmlPath := filepath.Join(tmpDir, "document.html")
	if err := os.WriteFile(htmlPath, []byte(html), 0o600); err != nil {
		return nil, fmt.Errorf("write html: %w", err)
	}

	var tabCtx context.Context
	var tabCancel context.CancelFunc
	if remoteURL := r.RemoteURL(); remoteURL != "" {
		allocCtx, allocCancel := remote.NewAllocator(renderCtx, normalizeRemoteURL(remoteURL))
		defer allocCancel()
		tabCtx, tabCancel = chromedp.NewContext(allocCtx)
	} else {
		opts := []chromedp.ExecAllocatorOption{
			chromedp.ExecPath(r.browserPath),
			chromedp.Flag("headless", true),
			chromedp.Flag("disable-gpu", true),
			chromedp.Flag("no-sandbox", r.cfg.NoSandbox),
			chromedp.Flag("disable-background-networking", true),
			chromedp.Flag("disable-extensions", true),
			chromedp.Flag("disable-dev-shm-usage", true),
			chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND"),
			chromedp.Flag("disable-features", "Translate"),
			chromedp.UserDataDir(filepath.Join(tmpDir, "profile")),
			chromedp.WindowSize(1200, 1600),
		}
		tabCtx, tabCancel = chromedp.NewContext(renderCtx, chromedp.WithAllocatorOptions(opts...))
	}
	defer tabCancel()

	if err := chromedp.Do(tabCtx, chromedp.Navigate(fileURLOf(htmlPath))); err != nil {
		if renderCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("加载模板超时（%s）", r.cfg.Timeout)
		}
		return nil, fmt.Errorf("load document: %w", err)
	}
	pdfOpts := []chromedp.PDFOption{
		chromedp.PDFPaper(chromedp.PaperSize{Width: opt.PaperWidthMM / 25.4, Height: opt.PaperHeightMM / 25.4}),
		chromedp.PDFMargins(opt.MarginTopMM/25.4, opt.MarginRightMM/25.4, opt.MarginBottomMM/25.4, opt.MarginLeftMM/25.4),
		chromedp.PDFPreferCSSPageSize(),
		chromedp.PDFPrintBackground(),
	}
	if opt.FooterHTML != "" {
		pdfOpts = append(pdfOpts, chromedp.PDFHeaderTemplate("<span></span>"), chromedp.PDFFooterTemplate(opt.FooterHTML))
	}
	pdf, err := chromedp.Run(tabCtx, chromedp.PrintToPDF(pdfOpts...))
	if err != nil {
		if renderCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("渲染 PDF 超时（%s）", r.cfg.Timeout)
		}
		return nil, fmt.Errorf("print to pdf: %w", err)
	}
	if len(pdf) == 0 || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return nil, errors.New("渲染输出不是有效的 PDF")
	}
	return pdf, nil
}

// PDFPageCount reads the page count of a PDF.
func PDFPageCount(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, errors.New("empty pdf")
	}
	count, err := api.PageCount(bytes.NewReader(data), model.NewDefaultConfiguration())
	if err != nil {
		return 0, fmt.Errorf("read page count: %w", err)
	}
	if count <= 0 {
		return 0, fmt.Errorf("pdf reports %d pages", count)
	}
	return count, nil
}
