package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"anuragpradhan.dev/backend/migrations"
)

func oauthStore(t *testing.T) *Store {
	t.Helper()
	s := testStore(t)
	if _, err := s.pool.Exec(context.Background(), "TRUNCATE oauth_secrets, oauth_clients"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEditedViaMCP(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if _, err := s.Save(ctx, Post{Slug: "via-mcp", Title: "x", R2Key: "k", Status: "draft", EditedVia: "mcp"}, 0); err != nil {
		t.Fatalf("saving with edited_via mcp: %v", err)
	}
	p, err := s.GetAny(ctx, "via-mcp")
	if err != nil || p.EditedVia != "mcp" {
		t.Fatalf("got %q, %v", p.EditedVia, err)
	}
	if _, err := s.Save(ctx, Post{Slug: "via-x", Title: "x", R2Key: "k", Status: "draft", EditedVia: "fax"}, 0); err == nil {
		t.Error("an unknown edited_via was accepted")
	}
}

func TestSecrets(t *testing.T) {
	s := oauthStore(t)
	ctx := context.Background()
	hash := []byte("hash-of-a-code")
	exp := time.Now().Add(time.Minute)
	if err := s.PutSecret(ctx, hash, Secret{Kind: SecretCode, Family: "f1", ClientID: "c", RedirectURI: "r", CodeChallenge: "ch", Resource: "res", ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSecret(ctx, hash, SecretAccess); !errors.Is(err, ErrNotFound) {
		t.Errorf("wrong kind: %v, want ErrNotFound", err)
	}
	got, err := s.UseSecret(ctx, hash, SecretCode)
	if err != nil || got.Family != "f1" || got.CodeChallenge != "ch" || got.UsedAt == nil || !got.ExpiresAt.Equal(exp.Truncate(time.Microsecond)) {
		t.Fatalf("first use = %+v, %v", got, err)
	}
	if again, err := s.UseSecret(ctx, hash, SecretCode); !errors.Is(err, ErrSecretUsed) || again.Family != "f1" {
		t.Errorf("second use = %+v, %v; want ErrSecretUsed with the family", again, err)
	}

	expired := []byte("expired")
	s.PutSecret(ctx, expired, Secret{Kind: SecretRefresh, Family: "f1", ExpiresAt: time.Now().Add(-time.Second)})
	if _, err := s.UseSecret(ctx, expired, SecretRefresh); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired: %v, want ErrNotFound", err)
	}

	other := []byte("other family")
	s.PutSecret(ctx, other, Secret{Kind: SecretAccess, Family: "f2", ExpiresAt: exp})
	if err := s.RevokeFamily(ctx, "f1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSecret(ctx, hash, SecretCode); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked family's code still there: %v", err)
	}
	if _, err := s.GetSecret(ctx, other, SecretAccess); err != nil {
		t.Errorf("another family was revoked too: %v", err)
	}

	s.PutSecret(ctx, []byte("long gone"), Secret{Kind: SecretAccess, ExpiresAt: time.Now().Add(-48 * time.Hour)})
	if err := s.PruneSecrets(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	s.pool.QueryRow(ctx, `SELECT count(*) FROM oauth_secrets`).Scan(&n)
	if n != 1 { // "other": f1's went with its family, "long gone" with the prune
		t.Errorf("%d secrets after pruning, want 1", n)
	}
	recent := []byte("expired an hour ago")
	s.PutSecret(ctx, recent, Secret{Kind: SecretRefresh, ExpiresAt: time.Now().Add(-time.Hour)})
	s.PruneSecrets(ctx)
	if _, err := s.UseSecret(ctx, recent, SecretRefresh); !errors.Is(err, ErrNotFound) {
		t.Errorf("recently expired: %v, want ErrNotFound", err)
	}
	s.pool.QueryRow(ctx, `SELECT count(*) FROM oauth_secrets`).Scan(&n)
	if n != 2 {
		t.Errorf("a secret that expired within the day was pruned (%d left, want 2)", n)
	}
}

func TestUploadLinks(t *testing.T) {
	s := oauthStore(t)
	ctx := context.Background()
	hash := []byte("upload")
	s.PutSecret(ctx, hash, Secret{Kind: SecretUpload, Slug: "post", ExpiresAt: time.Now().Add(time.Minute)})
	if err := s.FinishUpload(ctx, hash, "img.12345678.png?w=1&h=1"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishUpload(ctx, hash, "again"); !errors.Is(err, ErrSecretUsed) {
		t.Errorf("second finish: %v, want ErrSecretUsed", err)
	}
	got, err := s.GetSecret(ctx, hash, SecretUpload)
	if err != nil || got.Result != "img.12345678.png?w=1&h=1" || got.UsedAt == nil || time.Until(got.ExpiresAt) < 23*time.Hour {
		t.Errorf("finished link = %+v, %v; want its result kept for a day", got, err)
	}

	stale := []byte("stale upload")
	s.PutSecret(ctx, stale, Secret{Kind: SecretUpload, Slug: "post", ExpiresAt: time.Now().Add(-time.Second)})
	if err := s.FinishUpload(ctx, stale, "late"); !errors.Is(err, ErrSecretUsed) {
		t.Errorf("finishing an expired link: %v, want ErrSecretUsed", err)
	}
}

func TestClients(t *testing.T) {
	s := oauthStore(t)
	ctx := context.Background()
	if _, err := s.GetClient(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown client: %v", err)
	}
	c := Client{ID: "dcr_1", Name: "Claude", RedirectURIs: []string{"https://claude.ai/api/mcp/auth_callback"}}
	if err := s.PutClient(ctx, c); err != nil {
		t.Fatal(err)
	}
	c.Name = "Claude again"
	if err := s.PutClient(ctx, c); err != nil {
		t.Fatalf("re-registering: %v", err)
	}
	got, err := s.GetClient(ctx, "dcr_1")
	if err != nil || got.Name != "Claude again" || len(got.RedirectURIs) != 1 {
		t.Errorf("got %+v, %v", got, err)
	}

	for i := range maxClients + 5 {
		s.PutClient(ctx, Client{ID: fmt.Sprintf("spam_%d", i), RedirectURIs: []string{"http://localhost/cb"}})
	}
	var n int
	s.pool.QueryRow(ctx, `SELECT count(*) FROM oauth_clients`).Scan(&n)
	if n != maxClients {
		t.Errorf("%d clients, want the cap of %d", n, maxClients)
	}
	if _, err := s.GetClient(ctx, fmt.Sprintf("spam_%d", maxClients+4)); err != nil {
		t.Errorf("the newest client was dropped: %v", err)
	}
}

func TestMigrationsGoDown(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	s.Save(ctx, Post{Slug: "down", Title: "x", R2Key: "k", Status: "draft", EditedVia: "mcp"}, 0)
	for _, f := range []string{"0005_oauth.down.sql", "0004_edited_via_mcp.down.sql"} {
		sql, err := readMigration(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	p, _ := s.GetAny(ctx, "down")
	if p.EditedVia != "web" {
		t.Errorf("after going down, edited_via = %q, want web", p.EditedVia)
	}
	// Back up again, for the other tests.
	for _, f := range []string{"0004_edited_via_mcp.up.sql", "0005_oauth.up.sql"} {
		sql, _ := readMigration(f)
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
}

func readMigration(name string) (string, error) {
	b, err := fs.ReadFile(migrations.FS, name)
	return string(b), err
}
