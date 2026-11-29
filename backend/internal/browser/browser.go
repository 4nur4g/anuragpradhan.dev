// Package browser loads a web page in a real browser, lets its script run,
// and returns the HTML it ends up with: through Cloudflare Browser
// Rendering in production, or a local Chrome while developing. Posts saved
// over MCP or with the publisher CLI have their mermaid diagrams drawn
// this way (publishing.Drawing), since there's no editor open to draw them.
package browser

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
	"strconv"
	"strings"
	"time"

	"anuragpradhan.dev/backend/internal/pdf"
)

// Loader returns a page's HTML once the element matching done is in it.
type Loader interface {
	Content(ctx context.Context, url, done string) (string, error)
}

// BusyError is a browser that can't take the page right now: rate-limited,
// or at its limit of pages. The page wasn't loaded; trying again later is
// expected to work.
type BusyError struct {
	// After is how long the browser asked us to wait; 0 if it didn't say.
	After time.Duration
	Err   error
}

func (e *BusyError) Error() string { return e.Err.Error() }
func (e *BusyError) Unwrap() error { return e.Err }

// retryAfter reads a Retry-After header given in seconds; 0 if there's
// none, or it's a date or nonsense.
func retryAfter(h http.Header) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || n <= 0 || n > 3600 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// MaxBytes caps the HTML a page may come back as.
const MaxBytes = 8 << 20

// Cloudflare loads pages with Browser Rendering's /content endpoint, with a
// token that has the "Browser Rendering Write" permission (the one the
// resume's printer uses).
// https://developers.cloudflare.com/api/resources/browser_rendering/subresources/content/methods/create/
type Cloudflare struct {
	AccountID string
	Token     string
	// BaseURL is Cloudflare's API root; tests point it at a fake server.
	BaseURL string
	HTTP    *http.Client
}

// NewCloudflare returns a loader for the real API.
func NewCloudflare(accountID, token string) *Cloudflare {
	return &Cloudflare{
		AccountID: accountID,
		Token:     token,
		BaseURL:   "https://api.cloudflare.com/client/v4",
		HTTP:      &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Cloudflare) Content(ctx context.Context, url, done string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"url":             url,
		"gotoOptions":     map[string]any{"waitUntil": "load", "timeout": 20000},
		"waitForSelector": map[string]any{"selector": done, "timeout": 30000},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		// cacheTTL=0: a page loaded again soon after must be loaded afresh.
		fmt.Sprintf("%s/accounts/%s/browser-rendering/content?cacheTTL=0", c.BaseURL, c.AccountID), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("cloudflare browser: %w", err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 2*MaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("cloudflare browser: %w", err)
	}
	if res.StatusCode == http.StatusTooManyRequests {
		// The free plan allows about one request every ten seconds.
		return "", &BusyError{After: retryAfter(res.Header), Err: fmt.Errorf("cloudflare browser: %s: %s", res.Status, pdf.CloudflareError(out))}
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cloudflare browser: %s: %s", res.Status, pdf.CloudflareError(out))
	}
	var env struct {
		Success bool   `json:"success"`
		Result  string `json:"result"`
	}
	if err := json.Unmarshal(out, &env); err != nil || !env.Success {
		return "", fmt.Errorf("cloudflare browser: %s", pdf.CloudflareError(out))
	}
	if len(env.Result) > MaxBytes {
		return "", fmt.Errorf("cloudflare browser: page over %d MB", MaxBytes>>20)
	}
	return env.Result, nil
}

// Chrome loads pages with a local Chrome or Chromium, for development.
// --dump-dom has no way to wait for an element, so the page gets a fixed
// budget of virtual time (which doesn't run while requests are pending)
// and the caller checks that done made it in.
type Chrome struct{ Path string }

// FindChrome returns a loader for the first Chrome found (pdf.FindChrome).
func FindChrome() (*Chrome, bool) {
	c, ok := pdf.FindChrome()
	if !ok {
		return nil, false
	}
	return &Chrome{Path: c.Path}, true
}

func (c *Chrome) Content(ctx context.Context, url, _ string) (string, error) {
	dir, err := os.MkdirTemp("", "browser-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Path,
		"--headless=new", "--disable-gpu",
		"--user-data-dir="+filepath.Join(dir, "profile"),
		"--virtual-time-budget=30000",
		"--dump-dom", url)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("chrome: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	if out.Len() == 0 {
		return "", errors.New("chrome: the page came back empty")
	}
	if out.Len() > MaxBytes {
		return "", fmt.Errorf("chrome: page over %d MB", MaxBytes>>20)
	}
	return out.String(), nil
}
