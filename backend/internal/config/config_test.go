package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEnvFiles(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.env")
	b := filepath.Join(dir, "b.env")
	os.WriteFile(a, []byte("# comment\nCFG_ONE=from-a\nexport CFG_TWO=\"quoted\"\n\nCFG_SHELL=from-file\n"), 0o600)
	os.WriteFile(b, []byte("CFG_ONE=from-b\n"), 0o600)

	t.Setenv("CFG_SHELL", "from-shell")
	for _, k := range []string{"CFG_ONE", "CFG_TWO"} {
		t.Setenv(k, "") // registers cleanup
		os.Unsetenv(k)
	}

	if err := LoadEnvFiles(false, a, b, filepath.Join(dir, "missing.env")); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("CFG_ONE"); got != "from-a" {
		t.Errorf("CFG_ONE = %q; first file should win when not overriding", got)
	}
	if got := os.Getenv("CFG_TWO"); got != "quoted" {
		t.Errorf("CFG_TWO = %q; quotes should be stripped", got)
	}
	if got := os.Getenv("CFG_SHELL"); got != "from-shell" {
		t.Errorf("CFG_SHELL = %q; shell should win when not overriding", got)
	}

	if err := LoadEnvFiles(true, a); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("CFG_SHELL"); got != "from-file" {
		t.Errorf("CFG_SHELL = %q; file should win when overriding", got)
	}
}

func TestLoadEnvFilesRejectsGarbage(t *testing.T) {
	f := filepath.Join(t.TempDir(), "bad.env")
	os.WriteFile(f, []byte("NOT_A_PAIR\n"), 0o600)
	if err := LoadEnvFiles(false, f); err == nil {
		t.Error("expected an error for a line without =")
	}
}

func TestFromEnvReportsAllMissing(t *testing.T) {
	for _, k := range []string{"DATABASE_URL", "R2_ENDPOINT", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"} {
		t.Setenv(k, "")
	}
	_, err := FromEnv()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, k := range []string{"DATABASE_URL", "R2_BUCKET", "R2_SECRET_ACCESS_KEY"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q does not name %s", err, k)
		}
	}
}

func TestFromEnvMCP(t *testing.T) {
	for k, v := range map[string]string{
		"DATABASE_URL": "x", "R2_ENDPOINT": "x", "R2_BUCKET": "x", "R2_ACCESS_KEY_ID": "x", "R2_SECRET_ACCESS_KEY": "x",
		"PORT": "8080", "ADMIN_API_TOKEN": "", "MCP_PORT": "8090", "MCP_URL": "https://mcp.example.dev/", "SITE_URL": "https://example.dev",
	} {
		t.Setenv(k, v)
	}
	if _, err := FromEnv(); err == nil || !strings.Contains(err.Error(), "MCP_PORT needs") {
		t.Errorf("MCP without the admin token: %v", err)
	}
	t.Setenv("ADMIN_API_TOKEN", strings.Repeat("t", 32))
	cfg, err := FromEnv()
	if err != nil || cfg.MCPURL != "https://mcp.example.dev" || cfg.SiteURL != "https://example.dev" {
		t.Errorf("cfg = %+v, %v", cfg, err)
	}
	t.Setenv("MCP_PORT", "8080")
	if _, err := FromEnv(); err == nil {
		t.Error("MCP_PORT equal to PORT was accepted")
	}
}

func TestBadBrowserSettingsTurnItOffWithoutStoppingTheAPI(t *testing.T) {
	for _, k := range []string{"DATABASE_URL", "R2_ENDPOINT", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"} {
		t.Setenv(k, "x")
	}
	t.Setenv("BROWSER_URL", "https://browser.example")
	token := "0123456789abcdef0123456789abcdef"
	for name, c := range map[string]struct{ token, id, secret, want string }{
		"all set":           {token, "id", "secret", "https://browser.example"},
		"no access (local)": {token, "", "", "https://browser.example"},
		"no token":          {"", "id", "secret", ""},
		"secret lost":       {token, "id", "", ""},
	} {
		t.Setenv("BROWSER_TOKEN", c.token)
		t.Setenv("CF_ACCESS_CLIENT_ID", c.id)
		t.Setenv("CF_ACCESS_CLIENT_SECRET", c.secret)
		cfg, err := FromEnv()
		if err != nil || cfg.BrowserURL != c.want {
			t.Errorf("%s: BrowserURL = %q, %v; want %q", name, cfg.BrowserURL, err, c.want)
		}
	}
}
