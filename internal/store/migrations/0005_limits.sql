-- The limits that the repo had instead of pejla's own. NULL in what an older version stored.
ALTER TABLE reports ADD COLUMN limits jsonb;
ALTER TABLE repos ADD COLUMN limits jsonb; -- in the latest report
