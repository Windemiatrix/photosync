-- Version 1: the table meta with the state_id of the database, a random value
-- written once, when the database is created; the albums and folders of the
-- library and the pairs of an album with a directory of a remote root; the
-- assets with their files. The tests expect user_version 1, a state_id of 32
-- lowercase hex digits that differs between databases, a cloud key held by
-- one album at most, any number of albums with one path key, and a directory
-- of a root of a remote held by one pair at most.
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
INSERT INTO meta (key, value) VALUES ('state_id', lower(hex(randomblob(16))));

CREATE TABLE albums (
  album_id INTEGER PRIMARY KEY,
  uuid TEXT NOT NULL,
  key TEXT NOT NULL,
  key_source TEXT NOT NULL,
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  in_trash INTEGER NOT NULL,
  parent_id INTEGER REFERENCES albums
) STRICT;
CREATE UNIQUE INDEX albums_key ON albums (key) WHERE key_source <> 'path';

CREATE TABLE album_map (
  album_id INTEGER NOT NULL REFERENCES albums,
  remote TEXT NOT NULL,
  root TEXT NOT NULL,
  dir_path TEXT NOT NULL,
  created_by TEXT NOT NULL,
  named_after TEXT NOT NULL,
  PRIMARY KEY (album_id, remote, root),
  UNIQUE (remote, root, dir_path)
) STRICT;

CREATE TABLE assets (
  asset_id INTEGER PRIMARY KEY,
  cloud_asset_guid TEXT NOT NULL,
  uuid TEXT NOT NULL,
  library TEXT NOT NULL,
  target_library TEXT NOT NULL,
  original_name TEXT NOT NULL,
  taken TEXT NOT NULL,
  tz_offset INTEGER,
  subsec TEXT NOT NULL,
  date_source TEXT NOT NULL,
  width INTEGER NOT NULL,
  height INTEGER NOT NULL,
  is_video INTEGER NOT NULL,
  hidden INTEGER NOT NULL,
  burst_unselected INTEGER NOT NULL,
  in_trash INTEGER NOT NULL,
  missing INTEGER NOT NULL,
  in_cloud INTEGER,
  has_caption_or_keywords INTEGER NOT NULL
) STRICT;

CREATE TABLE asset_resources (
  asset_id INTEGER NOT NULL REFERENCES assets,
  pos INTEGER NOT NULL,
  role TEXT NOT NULL,
  filename TEXT NOT NULL,
  size INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  md5 TEXT NOT NULL,
  PRIMARY KEY (asset_id, pos)
) STRICT;
