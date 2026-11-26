UPDATE posts SET edited_via = 'web' WHERE edited_via = 'mcp';
ALTER TABLE posts
    DROP CONSTRAINT posts_edited_via_check,
    ADD CONSTRAINT posts_edited_via_check CHECK (edited_via IN ('cli', 'web'));
