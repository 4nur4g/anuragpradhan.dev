-- revision counts saves, so the web editor and the CLI can tell when a post
-- changed after they loaded it. edited_via records which of them saved last.
ALTER TABLE posts
    ADD COLUMN revision   INT  NOT NULL DEFAULT 1,
    ADD COLUMN edited_via TEXT NOT NULL DEFAULT 'cli'
               CHECK (edited_via IN ('cli', 'web'));
