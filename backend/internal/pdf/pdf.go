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
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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
	// RetryWait is how long to wait after a 429 that doesn't say.
	RetryWait time.Duration
}

// NewCloudflare returns a printer for the real API.
func NewCloudflare(accountID, token string) *Cloudflare {
	return &Cloudflare{
		AccountID: accountID,
		Token:     token,
		BaseURL:   "https://api.cloudflare.com/client/v4",
		HTTP:      &http.Client{Timeout: 90 * time.Second},
		RetryWait: 10 * time.Second,
	}
}

// printTries is how often a print is sent while Cloudflare answers that
// it's rate-limited: the browser is shared with the diagrams drawn for
// posts (internal/drawqueue), and the free plan takes about one page every
// ten seconds.
const printTries = 4

// Print prints url, waiting and trying again while Cloudflare is
// rate-limited.
func (c *Cloudflare) Print(ctx context.Context, url string) ([]byte, error) {
	for try := 1; ; try++ {
		out, wait, err := c.print(ctx, url)
		if wait == 0 || try == printTries {
			return out, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
	}
}

// print is one request. wait is how long to leave it before another, when
// the answer was 429; 0 otherwise.
func (c *Cloudflare) print(ctx context.Context, url string) (pdf []byte, wait time.Duration, err error) {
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
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("cloudflare print: %w", err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, MaxBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("cloudflare print: %w", err)
	}
	if res.StatusCode == http.StatusTooManyRequests {
		wait = c.RetryWait
		if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 && n <= 60 {
			wait = time.Duration(n) * time.Second
		}
		return nil, wait, fmt.Errorf("cloudflare print: %s: %s", res.Status, CloudflareError(out))
	}
	if res.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("cloudflare print: %s: %s", res.Status, CloudflareError(out))
	}
	if len(out) > MaxBytes {
		return nil, 0, fmt.Errorf("cloudflare print: PDF over %d MB", MaxBytes>>20)
	}
	if err := checkPDF(out); err != nil {
		return nil, 0, fmt.Errorf("cloudflare print: %w", err)
	}
	return out, 0, nil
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

// Remote prints with our own browser service on the Mac Mini
// (internal/browserd), and with Fallback when that can't be reached,
// fails, or stays busy.
type Remote struct {
	// Do sends a request to the service (browser.Remote.Do).
	Do       func(ctx context.Context, path string, body any, max int64) ([]byte, error)
	Fallback Printer
}

func (r *Remote) Print(ctx context.Context, url string) ([]byte, error) {
	b, err := r.Do(ctx, "/pdf", map[string]string{"url": url}, MaxBytes)
	if err == nil {
		if err = checkPDF(b); err == nil {
			return b, nil
		}
	}
	if r.Fallback == nil || ctx.Err() != nil {
		return nil, err
	}
	// A print isn't queued like a diagram, so busy falls back too.
	slog.Warn("mac mini print failed; trying the fallback", "err", err)
	return r.Fallback.Print(ctx, url)
}
