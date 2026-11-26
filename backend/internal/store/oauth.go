package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The MCP server's sign-in state (migrations/0005_oauth.up.sql). Secrets are
// looked up by the SHA-256 of their value; the value itself is never stored.

// ErrSecretUsed is returned for a one-time secret that was already used.
var ErrSecretUsed = errors.New("secret already used")

// Secret kinds.
const (
	SecretCode    = "code"
	SecretAccess  = "access"
	SecretRefresh = "refresh"
	SecretUpload  = "upload"
)

// Secret is one row of oauth_secrets. Fields a kind doesn't use stay "".
type Secret struct {
	Kind          string
	Family        string
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Resource      string
	Slug          string // upload links: the post the image is for
	Result        string // upload links: the uploaded image's reference
	ExpiresAt     time.Time
	UsedAt        *time.Time
}

const secretColumns = `kind, family, client_id, redirect_uri, code_challenge, resource, slug, result, expires_at, used_at`

func scanSecret(row pgx.Row) (Secret, error) {
	var s Secret
	err := row.Scan(&s.Kind, &s.Family, &s.ClientID, &s.RedirectURI, &s.CodeChallenge,
		&s.Resource, &s.Slug, &s.Result, &s.ExpiresAt, &s.UsedAt)
	return s, err
}

// PutSecret stores a new secret under its hash.
func (s *Store) PutSecret(ctx context.Context, hash []byte, sec Secret) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oauth_secrets (hash, kind, family, client_id, redirect_uri, code_challenge, resource, slug, result, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		hash, sec.Kind, sec.Family, sec.ClientID, sec.RedirectURI, sec.CodeChallenge, sec.Resource, sec.Slug, sec.Result, sec.ExpiresAt)
	if err != nil {
		return fmt.Errorf("put secret: %w", err)
	}
	return nil
}

// GetSecret returns an unexpired secret of the given kind, used or not.
// A missing or expired one is ErrNotFound.
func (s *Store) GetSecret(ctx context.Context, hash []byte, kind string) (Secret, error) {
	sec, err := scanSecret(s.pool.QueryRow(ctx,
		`SELECT `+secretColumns+` FROM oauth_secrets WHERE hash = $1 AND kind = $2 AND expires_at > now()`, hash, kind))
	if errors.Is(err, pgx.ErrNoRows) {
		return Secret{}, ErrNotFound
	}
	return sec, err
}

// UseSecret marks a one-time secret used and returns it. A missing or
// expired one is ErrNotFound; one used before is ErrSecretUsed, returned
// with the secret so the caller can revoke its family.
func (s *Store) UseSecret(ctx context.Context, hash []byte, kind string) (Secret, error) {
	sec, err := scanSecret(s.pool.QueryRow(ctx, `
		UPDATE oauth_secrets SET used_at = now()
		WHERE hash = $1 AND kind = $2 AND expires_at > now() AND used_at IS NULL
		RETURNING `+secretColumns, hash, kind))
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return sec, err
	}
	sec, err = s.GetSecret(ctx, hash, kind)
	if err != nil {
		return Secret{}, err
	}
	return sec, ErrSecretUsed
}

// FinishUpload records an upload link's result and uses it up. The row is
// kept for a day after, so the result can still be read once the link
// itself has run out. A link used in the meantime is ErrSecretUsed.
func (s *Store) FinishUpload(ctx context.Context, hash []byte, result string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE oauth_secrets SET used_at = now(), result = $2, expires_at = now() + interval '1 day'
		WHERE hash = $1 AND kind = 'upload' AND used_at IS NULL AND expires_at > now()`, hash, result)
	if err != nil {
		return fmt.Errorf("finish upload: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSecretUsed
	}
	return nil
}

// RevokeFamily deletes a sign-in's code and every token issued from it.
func (s *Store) RevokeFamily(ctx context.Context, family string) error {
	if family == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM oauth_secrets WHERE family = $1`, family)
	return err
}

// PruneSecrets deletes secrets that expired more than a day ago. Used ones
// are kept until then so a replay can still be recognised as one.
func (s *Store) PruneSecrets(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM oauth_secrets WHERE expires_at < now() - interval '1 day'`)
	return err
}

// Client is a self-registered OAuth client (oauth_clients).
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// maxClients bounds oauth_clients: registration is open to anyone, so
// without a cap it could be filled up. The oldest go first.
const maxClients = 500

// PutClient stores a registered client, replacing one with the same id.
func (s *Store) PutClient(ctx context.Context, c Client) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oauth_clients (client_id, client_name, redirect_uris) VALUES ($1, $2, $3)
		ON CONFLICT (client_id) DO UPDATE SET client_name = $2, redirect_uris = $3, created_at = now()`,
		c.ID, c.Name, c.RedirectURIs)
	if err != nil {
		return fmt.Errorf("put client: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM oauth_clients WHERE client_id IN (
			SELECT client_id FROM oauth_clients ORDER BY created_at DESC OFFSET $1)`, maxClients)
	return err
}

// GetClient returns a registered client, or ErrNotFound.
func (s *Store) GetClient(ctx context.Context, id string) (Client, error) {
	var c Client
	err := s.pool.QueryRow(ctx, `SELECT client_id, client_name, redirect_uris FROM oauth_clients WHERE client_id = $1`, id).
		Scan(&c.ID, &c.Name, &c.RedirectURIs)
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, ErrNotFound
	}
	return c, err
}
