package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// Remote is our own browser service (internal/browserd) on the Mac Mini,
// reached through a Cloudflare Tunnel guarded by Cloudflare Access.
type Remote struct {
	// URL is the service's address, e.g. https://browser.anuragpradhan.dev.
	URL string
	// Token is the service's own secret (BROWSERD_TOKEN there).
	Token string
	// AccessID and AccessSecret are the Cloudflare Access service token
	// that lets requests through to the tunnel; empty for a service on
	// this machine.
	AccessID, AccessSecret string
	HTTP                   *http.Client
}

// NewRemote returns a client that gives up quickly when the service can't
// be reached, so the fallback isn't kept waiting.
func NewRemote(url, token, accessID, accessSecret string) *Remote {
	return &Remote{
		URL: strings.TrimSuffix(url, "/"), Token: token, AccessID: accessID, AccessSecret: accessSecret,
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
				TLSHandshakeTimeout:   5 * time.Second,
				ResponseHeaderTimeout: 55 * time.Second,
				MaxIdleConnsPerHost:   4,
				IdleConnTimeout:       90 * time.Second,
			},
		},
	}
}

// PageError is a page that loaded but didn't do what was asked (422 from
// the service): another browser would fare no better.
type PageError struct{ Err error }

func (e *PageError) Error() string { return e.Err.Error() }
func (e *PageError) Unwrap() error { return e.Err }

// Do sends one request to the service and returns the body of a 200.
// Busy (503) is a BusyError; 422 is a PageError; anything else, including
// not reaching it, is a plain error, on which callers try elsewhere.
func (r *Remote) Do(ctx context.Context, path string, body any, max int64) ([]byte, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.Token)
	if r.AccessID != "" {
		req.Header.Set("CF-Access-Client-Id", r.AccessID)
		req.Header.Set("CF-Access-Client-Secret", r.AccessSecret)
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mac mini browser: %w", err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, fmt.Errorf("mac mini browser: %w", err)
	}
	if int64(len(out)) > max {
		return nil, fmt.Errorf("mac mini browser: answer over %d MB", max>>20)
	}
	if res.StatusCode == http.StatusOK {
		return out, nil
	}
	var e struct {
		Error string `json:"error"`
	}
	msg := strings.TrimSpace(string(out))
	if json.Unmarshal(out, &e) == nil && e.Error != "" {
		msg = e.Error
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	err = fmt.Errorf("mac mini browser: %s: %s", res.Status, msg)
	switch res.StatusCode {
	case http.StatusServiceUnavailable:
		return nil, &BusyError{After: retryAfter(res.Header), Err: err}
	case http.StatusUnprocessableEntity:
		return nil, &PageError{err}
	}
	return nil, err
}

func (r *Remote) Content(ctx context.Context, url, done string) (string, error) {
	out, err := r.Do(ctx, "/content", map[string]string{"url": url, "wait_for": done}, 2*MaxBytes)
	if err != nil {
		return "", err
	}
	var res struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", fmt.Errorf("mac mini browser: %w", err)
	}
	return res.HTML, nil
}

// Fallback loads with Primary (the Mac Mini), and with Secondary
// (Cloudflare) when Primary can't be reached or fails. Primary being busy
// isn't failing: the job waits for it, as the queue does for any busy
// browser. Nor is a page that loaded and didn't finish: Secondary would
// load the same page.
type Fallback struct {
	Primary, Secondary Loader
}

func (f *Fallback) Content(ctx context.Context, url, done string) (string, error) {
	html, err := f.Primary.Content(ctx, url, done)
	if err == nil || f.Secondary == nil || !ShouldFallBack(err) || ctx.Err() != nil {
		return html, err
	}
	slog.Warn("mac mini browser failed; trying the fallback", "err", err)
	return f.Secondary.Content(ctx, url, done)
}

// ShouldFallBack reports whether an error from the Mac Mini means trying
// the other browser: anything but busy or the page's own fault.
func ShouldFallBack(err error) bool {
	var busy *BusyError
	var page *PageError
	return !errors.As(err, &busy) && !errors.As(err, &page)
}
