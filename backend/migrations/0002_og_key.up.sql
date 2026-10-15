-- Bucket key of each post's OpenGraph card, drawn by the publisher.
ALTER TABLE posts ADD COLUMN og_key TEXT NOT NULL DEFAULT '';
