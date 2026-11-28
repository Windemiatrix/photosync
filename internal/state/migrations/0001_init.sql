-- Version 1: the table meta with the state_id of the database, a random value
-- written once, when the database is created. The tests expect user_version 1
-- and a state_id of 32 lowercase hex digits that differs between databases.
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
INSERT INTO meta (key, value) VALUES ('state_id', lower(hex(randomblob(16))));
