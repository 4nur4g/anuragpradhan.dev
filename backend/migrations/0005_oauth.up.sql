-- The MCP server's sign-in (internal/mcpserver/oauth.go).
--
-- oauth_clients holds clients that registered themselves (OAuth dynamic
-- client registration). Clients identified by a metadata URL aren't stored.
CREATE TABLE oauth_clients (
    client_id     TEXT PRIMARY KEY,
    client_name   TEXT NOT NULL DEFAULT '',
    redirect_uris TEXT[] NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- oauth_secrets holds every secret handed out: authorization codes, access
-- and refresh tokens, and one-time image upload links. Only a SHA-256 of
-- each is kept, so a copy of this table can't be used to sign in.
--
-- family ties a sign-in's code and every token descended from it, so a
-- replayed code or refresh token can revoke them all at once.
CREATE TABLE oauth_secrets (
    hash           BYTEA PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('code', 'access', 'refresh', 'upload')),
    family         TEXT NOT NULL DEFAULT '',
    client_id      TEXT NOT NULL DEFAULT '',
    redirect_uri   TEXT NOT NULL DEFAULT '',
    code_challenge TEXT NOT NULL DEFAULT '',
    resource       TEXT NOT NULL DEFAULT '',
    slug           TEXT NOT NULL DEFAULT '',
    result         TEXT NOT NULL DEFAULT '',
    expires_at     TIMESTAMPTZ NOT NULL,
    used_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX oauth_secrets_family_idx ON oauth_secrets (family) WHERE family <> '';
CREATE INDEX oauth_secrets_expires_idx ON oauth_secrets (expires_at);
