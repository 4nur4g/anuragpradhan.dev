-- Curation: the managed tag list, series and the homepage's "Start here"
-- (internal/curation). Additive: posts.tags stays an array of slugs, and
-- nothing here changes how a post is stored.

-- The managed tag list. A post may only be given a tag on this list (see
-- store.CheckTags); while the list is empty nothing is enforced.
CREATE TABLE tags (
    slug        TEXT PRIMARY KEY CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    label       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A series is an ordered group of posts. A post is in at most one.
CREATE TABLE series (
    id          BIGSERIAL PRIMARY KEY,
    slug        TEXT UNIQUE NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    position    INT NOT NULL DEFAULT 0,          -- order on the homepage
    revision    INT NOT NULL DEFAULT 1,          -- optimistic lock, as posts.revision
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE series_posts (
    series_id BIGINT NOT NULL REFERENCES series(id) ON DELETE CASCADE,
    post_id   BIGINT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    position  INT NOT NULL,                      -- the part number, from 1
    PRIMARY KEY (series_id, position),
    UNIQUE (post_id)                             -- one series per post
);

-- The homepage's "Start here" list, in order.
CREATE TABLE start_here (
    post_id  BIGINT PRIMARY KEY REFERENCES posts(id) ON DELETE CASCADE,
    position INT NOT NULL UNIQUE
);

-- Revisions of the lists that aren't rows of their own, so two editors
-- changing the same list can't silently overwrite each other.
CREATE TABLE list_revisions (
    name     TEXT PRIMARY KEY,
    revision INT NOT NULL DEFAULT 1
);
INSERT INTO list_revisions VALUES ('start_here', 1), ('tags', 1);
