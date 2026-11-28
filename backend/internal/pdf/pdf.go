// Package pdf prints a web page to PDF: through Cloudflare Browser
// Rendering in production, or a local Chrome while developing. The resume
// (internal/resume) prints /resume with it each time it's published.
package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// Printer prints the page at url to PDF.
type Printer interface {
	Print(ctx context.Context, url string) ([]byte, error)
}

// MaxBytes caps a printed PDF; a one-page resume is about 200 KB.
const MaxBytes = 10 << 20

var pageRE = regexp.MustCompile(`/Type\s*/Page[^s]`)

// Pages counts a PDF's pages. Chrome writes one /Type /Page object per page
// (and one /Type /Pages for the tree, which the pattern skips).
func Pages(pdf []byte) int { return len(pageRE.FindAll(pdf, -1)) }

func checkPDF(b []byte) error {
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		return errors.New("the printer didn't return a PDF")
	}
	if Pages(b) == 0 {
		return errors.New("the PDF has no pages")
	}
	return nil
}

// Cloudflare prints with Cloudflare Browser Rendering's REST API, with a
// token that has the "Browser Rendering Write" permission.
// https://developers.cloudflare.com/api/resources/browser_rendering/subresources/pdf/methods/create/
type Cloudflare struct {
	AccountID string
	Token     string
	// BaseURL is Cloudflare's API root; tests point it at a fake server.
	BaseURL string
	HTTP    *http.Client
}

// NewCloudflare returns a printer for the real API.
func NewCloudflare(accountID, token string) *Cloudflare {
	return &Cloudflare{
		AccountID: accountID,
		Token:     token,
		BaseURL:   "https://api.cloudflare.com/client/v4",
		HTTP:      &http.Client{Timeout: 90 * time.Second},
	}
}

func (c *Cloudflare) Print(ctx context.Context, url string) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{
		"url": url,
		// Web fonts must finish loading before the page is printed.
		"gotoOptions": map[string]any{"waitUntil": "networkidle0", "timeout": 30000},
		// The page sets A4 and its margins with @page (global.css).
		"pdfOptions": map[string]any{"preferCSSPageSize": true, "printBackground": true, "displayHeaderFooter": false},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		// cacheTTL is a query parameter, not part of the body (which rejects
		// unknown keys). Cloudflare otherwise keeps a result for 5 s, and a
		// quick second publish would get the first one's PDF.
		fmt.Sprintf("%s/accounts/%s/browser-rendering/pdf?cacheTTL=0", c.BaseURL, c.AccountID), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloudflare print: %w", err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cloudflare print: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloudflare print: %s: %s", res.Status, CloudflareError(out))
	}
	if len(out) > MaxBytes {
		return nil, fmt.Errorf("cloudflare print: PDF over %d MB", MaxBytes>>20)
	}
	if err := checkPDF(out); err != nil {
		return nil, fmt.Errorf("cloudflare print: %w", err)
	}
	return out, nil
}

// CloudflareError pulls the message out of a Browser Rendering error body
// (internal/browser uses it too).
func CloudflareError(body []byte) string {
	var e struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &e) == nil && len(e.Errors) > 0 {
		return e.Errors[0].Message
	}
	if len(body) > 200 {
		body = body[:200]
	}
	return string(body)
}

// Chrome prints with a local Chrome or Chromium, for development.
type Chrome struct{ Path string }

// FindChrome returns a printer for the first Chrome found: CHROME_PATH, then
// the usual install locations. ok is false if there is none.
func FindChrome() (*Chrome, bool) {
	for _, p := range []string{
		os.Getenv("CHROME_PATH"),
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
	} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return &Chrome{Path: p}, true
		}
	}
	return nil, false
}

func (c *Chrome) Print(ctx context.Context, url string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "resume-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out.pdf")
	cmd := exec.CommandContext(ctx, c.Path,
		"--headless=new", "--disable-gpu", "--no-pdf-header-footer",
		"--user-data-dir="+filepath.Join(dir, "profile"),
		"--virtual-time-budget=5000", // let web fonts finish loading
		"--print-to-pdf="+out, url)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("chrome print: %w: %s", err, bytes.TrimSpace(msg))
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("chrome print: %w", err)
	}
	if err := checkPDF(b); err != nil {
		return nil, fmt.Errorf("chrome print: %w", err)
	}
	return b, nil
}
