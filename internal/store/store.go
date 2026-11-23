package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tokens (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  prefix     TEXT NOT NULL,
  hash       TEXT NOT NULL UNIQUE,
  scope      TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  used_at    INTEGER,
  revoked_at INTEGER
);
CREATE INDEX IF NOT EXISTS idx_tokens_hash ON tokens(hash) WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS servers (
  id                 TEXT PRIMARY KEY,
  name               TEXT NOT NULL,
  template           TEXT NOT NULL,
  image              TEXT NOT NULL,
  data_dir           TEXT NOT NULL,
  memory             TEXT NOT NULL,
  idle_minutes       INTEGER NOT NULL,
  grace_minutes      INTEGER NOT NULL,
  always_on          INTEGER NOT NULL DEFAULT 0,
  game_port          INTEGER NOT NULL DEFAULT 0,
  rcon_port          INTEGER NOT NULL DEFAULT 0,
  rcon_password      TEXT NOT NULL DEFAULT '',
  wake_on_connect    INTEGER NOT NULL DEFAULT 0,
  sleeping_motd      TEXT NOT NULL DEFAULT '',
  login_wait_seconds INTEGER NOT NULL DEFAULT 25,
  whitelist          TEXT NOT NULL DEFAULT '[]',
  env                TEXT NOT NULL DEFAULT '{}',
  demo               TEXT NOT NULL DEFAULT '{}',
  created_at         INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS mods (
  server_id    TEXT NOT NULL,
  slug         TEXT NOT NULL,
  title        TEXT NOT NULL,
  summary      TEXT NOT NULL DEFAULT '',
  project_type TEXT NOT NULL DEFAULT 'mod',
  client_side  TEXT NOT NULL DEFAULT '',
  server_side  TEXT NOT NULL DEFAULT '',
  icon_url     TEXT NOT NULL DEFAULT '',
  source       TEXT NOT NULL DEFAULT 'modrinth',
  added_at     INTEGER NOT NULL,
  PRIMARY KEY (server_id, slug)
);
CREATE INDEX IF NOT EXISTS idx_mods_server ON mods(server_id, slug);

CREATE TABLE IF NOT EXISTS sessions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  server_id  TEXT NOT NULL,
  player     TEXT NOT NULL,
  joined_at  INTEGER NOT NULL,
  left_at    INTEGER,
  duration_s INTEGER,
  end_reason TEXT
);
CREATE INDEX IF NOT EXISTS idx_sessions_open ON sessions(server_id, player) WHERE left_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_joined ON sessions(joined_at DESC);
CREATE INDEX IF NOT EXISTS idx_sessions_player ON sessions(player, joined_at DESC);

CREATE TABLE IF NOT EXISTS events (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  server_id  TEXT,
  kind       TEXT NOT NULL,
  detail     TEXT,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_events_created ON events(created_at DESC);
`

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("criar pasta do banco: %w", err)
		}
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// modernc.org/sqlite does not like concurrent writers: a single connection
	// avoids "database is locked" and is plenty for this workload.
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
