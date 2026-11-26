package safefetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"1.1.1.1":              true,
		"2606:4700:4700::1111": true,
		"127.0.0.1":            false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false, // cloud metadata
		"100.64.0.1":           false,
		"0.0.0.0":              false,
		"::1":                  false,
		"fd00::1":              false, // Railway's private network is ULA
		"fe80::1":              false,
		"::ffff:127.0.0.1":     false,
		"::ffff:10.0.0.1":      false,
		"64:ff9b::a00:1":       false,
		"224.0.0.1":            false,
		"255.255.255.255":      false,
	} {
		if got := Public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Public(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestGetRefusesPrivateAndPlainHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()
	c := New()
	if _, err := c.Get(context.Background(), srv.URL, 100); !errors.Is(err, ErrNotPublic) {
		t.Errorf("loopback https: %v, want ErrNotPublic", err)
	}
	if _, err := c.Get(context.Background(), strings.Replace(srv.URL, "https", "http", 1), 100); err == nil {
		t.Error("plain http was fetched")
	}
}

func TestGetLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte(strings.Repeat("x", 200)))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client()} // the test server is on loopback
	if _, err := c.Get(context.Background(), srv.URL, 100); !errors.Is(err, ErrTooBig) {
		t.Errorf("over the limit: %v, want ErrTooBig", err)
	}
	res, err := c.Get(context.Background(), srv.URL, 200)
	if err != nil || len(res.Body) != 200 || res.ContentType != "image/png" {
		t.Errorf("at the limit: %d bytes, %q, %v", len(res.Body), res.ContentType, err)
	}
}
