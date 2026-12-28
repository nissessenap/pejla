-- What the trends show. It comes from the document, and can be worked out again from that.
ALTER TABLE reports
    ADD COLUMN computed  int,   -- the version of the formulas. NULL if the rest is missing
    ADD COLUMN functions int,
    ADD COLUMN costs     jsonb, -- for each category that was measured
    ADD COLUMN linters   jsonb; -- what measured it, as another version can give other numbers
