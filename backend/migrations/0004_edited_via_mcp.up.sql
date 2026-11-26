-- Posts can now also be saved through the MCP server (internal/mcpserver).
-- 0003 added the check inline, so Postgres named it posts_edited_via_check.
ALTER TABLE posts
    DROP CONSTRAINT posts_edited_via_check,
    ADD CONSTRAINT posts_edited_via_check CHECK (edited_via IN ('cli', 'web', 'mcp'));
