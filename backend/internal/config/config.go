// Package config loads settings from the environment, optionally seeded from
// dotenv files.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

// LoadEnvFiles reads KEY=VALUE lines from each file that exists, in order.
// With override false, variables already set in the process environment win,
// so a value set on Railway is never shadowed by a stray file. With override
// true, the files win — used by the publisher, where the chosen --env file
// must be the single source of truth.
func LoadEnvFiles(override bool, files ...string) error {
	for _, name := range files {
		f, err := os.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		err = loadEnvFile(f, override)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func loadEnvFile(f *os.File, override bool) error {
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimPrefix(text, "export "), "=")
		if !ok {
			return fmt.Errorf("line %d: expected KEY=VALUE", line)
		}
		key = strings.TrimSpace(key)
		value = unquote(strings.TrimSpace(value))
		if _, set := os.LookupEnv(key); set && !override {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return sc.Err()
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

// R2 holds the S3-compatible connection settings for one bucket.
type R2 struct {
	Endpoint        string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// Config is everything the API and publisher read from the environment.
type Config struct {
	Port        string
	DatabaseURL string
	R2          R2
	// TimeZone is the author's IANA time zone: a post dated 2026-10-06 goes
	// live at midnight on Oct 6 there.
	TimeZone string
	// AssetBase is the URL prefix post images are linked under:
	// https://cdn.anuragpradhan.dev in production; locally "/assets", which
	// the site serves from its own origin (the staging bucket is private).
	AssetBase string
	// AdminToken turns on the API's admin routes, which the site's editor
	// calls with it; "" leaves them off. ADMIN_API_TOKEN.
	AdminToken string
	// CFZoneID and CFPurgeToken let a save purge Cloudflare's cached pages.
	// Unset outside production.
	CFZoneID, CFPurgeToken string
	// CFAccountID and CFBrowserToken print the resume to PDF with
	// Cloudflare Browser Rendering. Unset, the API prints with a local
	// Chrome if it finds one (development), or not at all.
	// CF_ACCOUNT_ID, CF_BROWSER_TOKEN.
	CFAccountID, CFBrowserToken string
	// BrowserURL is our own browser service on the Mac Mini
	// (internal/browserd), tried before Cloudflare for diagrams and the
	// resume's PDF. "" leaves it out. BROWSER_URL.
	BrowserURL string
	// BrowserToken is that service's secret. BROWSER_TOKEN.
	BrowserToken string
	// CFAccessClientID and CFAccessClientSecret are the Cloudflare Access
	// service token in front of the service's tunnel. Unset for a service
	// on this machine. CF_ACCESS_CLIENT_ID, CF_ACCESS_CLIENT_SECRET.
	CFAccessClientID, CFAccessClientSecret string
	// MCPPort turns on the MCP server (internal/mcpserver), on a port of its
	// own: the only one that's public. "" leaves it off. MCP_PORT.
	MCPPort string
	// MCPURL is the MCP server's public address, e.g.
	// https://mcp.anuragpradhan.dev; locally http://localhost:8090. MCP_URL.
	MCPURL string
	// SiteURL is the site's public address: its sign-in page is where Claude
	// sends the admin to sign in, and post links point there. SITE_URL.
	SiteURL string
}

// FromEnv builds a Config, reporting every missing required variable at once.
func FromEnv() (Config, error) {
	var missing []string
	need := func(key string) string {
		v := os.Getenv(key)
		if v == "" {
			missing = append(missing, key)
		}
		return v
	}

	cfg := Config{
		Port:        envOr("PORT", "8080"),
		DatabaseURL: need("DATABASE_URL"),
		R2: R2{
			Endpoint:        need("R2_ENDPOINT"),
			Bucket:          need("R2_BUCKET"),
			AccessKeyID:     need("R2_ACCESS_KEY_ID"),
			SecretAccessKey: need("R2_SECRET_ACCESS_KEY"),
		},
		TimeZone:             envOr("SITE_TIMEZONE", "Asia/Kolkata"),
		AssetBase:            strings.TrimSuffix(envOr("ASSET_BASE", "/assets"), "/"),
		AdminToken:           os.Getenv("ADMIN_API_TOKEN"),
		CFZoneID:             os.Getenv("CF_ZONE_ID"),
		CFPurgeToken:         os.Getenv("CF_PURGE_TOKEN"),
		CFAccountID:          os.Getenv("CF_ACCOUNT_ID"),
		CFBrowserToken:       os.Getenv("CF_BROWSER_TOKEN"),
		BrowserURL:           strings.TrimSuffix(os.Getenv("BROWSER_URL"), "/"),
		BrowserToken:         os.Getenv("BROWSER_TOKEN"),
		CFAccessClientID:     os.Getenv("CF_ACCESS_CLIENT_ID"),
		CFAccessClientSecret: os.Getenv("CF_ACCESS_CLIENT_SECRET"),
		MCPPort:              os.Getenv("MCP_PORT"),
		MCPURL:               strings.TrimSuffix(os.Getenv("MCP_URL"), "/"),
		SiteURL:              strings.TrimSuffix(os.Getenv("SITE_URL"), "/"),
	}
	// The Mac Mini's browser is an extra: the API has Cloudflare's to fall
	// back on. So settings for it that can't work turn it off, with a
	// warning, rather than stop the API from starting.
	if cfg.BrowserURL != "" {
		problem := ""
		switch {
		case len(cfg.BrowserToken) < 32:
			problem = "BROWSER_TOKEN is missing or under 32 characters"
		case (cfg.CFAccessClientID == "") != (cfg.CFAccessClientSecret == ""):
			problem = "only one of CF_ACCESS_CLIENT_ID and CF_ACCESS_CLIENT_SECRET is set"
		}
		if problem != "" {
			slog.Warn("ignoring BROWSER_URL: "+problem, "url", cfg.BrowserURL)
			cfg.BrowserURL = ""
		}
	}
	if cfg.AdminToken != "" && len(cfg.AdminToken) < 32 {
		return Config{}, fmt.Errorf("ADMIN_API_TOKEN must be at least 32 characters")
	}
	if cfg.MCPPort != "" {
		// Signing in goes through the site's sign-in page, which reaches this
		// service with the admin token.
		if cfg.AdminToken == "" || cfg.MCPURL == "" || cfg.SiteURL == "" {
			return Config{}, fmt.Errorf("MCP_PORT needs ADMIN_API_TOKEN, MCP_URL and SITE_URL")
		}
		if cfg.MCPPort == cfg.Port {
			return Config{}, fmt.Errorf("MCP_PORT must differ from PORT: the MCP port is public, PORT is not")
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
