-- The limits that were used, with pejla's own next to them. NULL in what an older version stored.
ALTER TABLE reports ADD COLUMN limits jsonb;
ALTER TABLE repos ADD COLUMN limits jsonb; -- in the latest report
