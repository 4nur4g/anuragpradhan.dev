-- The queue of posts whose mermaid diagrams a browser still has to draw
-- (internal/drawqueue). Saves made with no editor open, over MCP or with
-- the publisher CLI, put a row here; the API's worker draws it.
--
-- One row per post: a post saved again while it waits keeps its one row,
-- and generation goes up, so a draw that was running for the older save
-- doesn't mark the newer one finished.
--
-- state:
--   queued   waiting for a browser; not before not_before
--   running  claimed until locked_until; past that, the instance that
--            claimed it is taken to have died, and it can be claimed again
--   done     drawn, but some diagrams didn't parse (failures); a post whose
--            diagrams all drew has no row at all
--   failed   given up after repeated errors (error says why)
CREATE TABLE diagram_jobs (
    slug         TEXT PRIMARY KEY,
    state        TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed')),
    generation   INTEGER NOT NULL DEFAULT 1,
    attempts     INTEGER NOT NULL DEFAULT 0,
    not_before   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until TIMESTAMPTZ,
    error        TEXT NOT NULL DEFAULT '',
    -- [{"source": "...", "error": "..."}]: diagrams that didn't draw.
    failures     JSONB NOT NULL DEFAULT '[]',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX diagram_jobs_waiting ON diagram_jobs (not_before) WHERE state IN ('queued', 'running');
