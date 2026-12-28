CREATE TABLE repos (
    id   bigint PRIMARY KEY, -- GitHub's
    name text UNIQUE         -- with the owner. NULL if another repo has it now
);

CREATE TABLE reports (
    repo_id     bigint      NOT NULL REFERENCES repos ON DELETE CASCADE,
    commit      text        NOT NULL,
    run_id      bigint      NOT NULL, -- the highest is the latest, and then the highest attempt
    run_attempt bigint      NOT NULL,
    time        timestamptz NOT NULL, -- of the commit
    document    jsonb       NOT NULL, -- all that was sent
    PRIMARY KEY (repo_id, commit)
);

CREATE INDEX ON reports (repo_id, run_id DESC, run_attempt DESC);
