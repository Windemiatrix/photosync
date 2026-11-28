-- Version 1: the table meta with the state_id of the database, a random value
-- written once, when the database is created; the albums and folders of the
-- library and the pairs of an album with a directory of a remote root; the
-- assets with their files and albums, and the links of the files of remotes to
-- the assets; the earlier identities of replaced assets and the conflicts not
-- closed yet; the runs of photosync with the hash of their configuration. The
-- tests expect user_version 1, a state_id of 32 lowercase hex digits that
-- differs between databases, a cloud key held by one album at most, any number
-- of albums with one path key, a directory of a root of a remote held by one
-- pair at most, a path of a root of a remote held by one link at most outside
-- quarantine, one conflict at most for an asset in a remote, and one run for a
-- run ID.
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

CREATE TABLE asset_albums (
  asset_id INTEGER NOT NULL REFERENCES assets,
  album_id INTEGER NOT NULL REFERENCES albums,
  first_seen_run TEXT NOT NULL,
  PRIMARY KEY (asset_id, album_id)
) STRICT;

CREATE TABLE links (
  link_id INTEGER PRIMARY KEY,
  asset_id INTEGER NOT NULL REFERENCES assets,
  remote TEXT NOT NULL,
  root TEXT NOT NULL,
  path TEXT NOT NULL,
  role TEXT NOT NULL,
  album_id INTEGER REFERENCES albums,
  size INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  md5 TEXT NOT NULL,
  etag TEXT NOT NULL,
  mtime TEXT NOT NULL,
  match_level TEXT NOT NULL,
  status TEXT NOT NULL,
  quarantine_path TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX links_path ON links (remote, root, path)
  WHERE status NOT IN ('quarantined_icloud', 'quarantined_remote');

CREATE TABLE asset_history (
  asset_id INTEGER NOT NULL REFERENCES assets,
  cloud_asset_guid TEXT NOT NULL,
  uuid TEXT NOT NULL,
  deleted INTEGER NOT NULL
) STRICT;

CREATE TABLE conflicts (
  asset_id INTEGER NOT NULL REFERENCES assets,
  remote TEXT NOT NULL,
  status TEXT NOT NULL,
  resolution TEXT NOT NULL,
  PRIMARY KEY (asset_id, remote)
) STRICT;

CREATE TABLE runs (
  run_id TEXT PRIMARY KEY,
  command TEXT NOT NULL,
  config_hash TEXT NOT NULL,
  started_at TEXT NOT NULL,
  finished_at TEXT NOT NULL,
  exit_code INTEGER NOT NULL,
  plan_digest TEXT NOT NULL,
  summary_json TEXT NOT NULL
) STRICT;
