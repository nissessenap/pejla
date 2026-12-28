-- Who changed each file, from the latest report only. It is taken out of the documents, so that older names aren't kept.
CREATE TABLE people (
    repo_id bigint NOT NULL REFERENCES repos ON DELETE CASCADE,
    file    text   NOT NULL,
    name    text   NOT NULL,
    commits bigint NOT NULL,
    PRIMARY KEY (repo_id, file, name)
);
