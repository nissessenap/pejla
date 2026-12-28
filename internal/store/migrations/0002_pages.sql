-- What the first page shows. It comes from each repo's latest report, and can be worked out again from that.
ALTER TABLE repos
    ADD COLUMN computed  int,         -- the version of the formulas. NULL if the rest is missing
    ADD COLUMN time      timestamptz, -- of the commit
    ADD COLUMN functions int,
    ADD COLUMN costs     jsonb;       -- for each category that was measured

-- The files with something to fix, without tests.
CREATE TABLE files (
    repo_id bigint           NOT NULL REFERENCES repos ON DELETE CASCADE,
    name    text             NOT NULL,
    cost    double precision NOT NULL, -- of the problems that nobody accepted
    commits jsonb            NOT NULL, -- for each month, as 2026-12
    PRIMARY KEY (repo_id, name)
);
