package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

func openDatabase(filename string) (*sql.DB, error) {
	if filename != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(filename), 0750); err != nil {
			return nil, err
		}
	}
	dsn := filename
	if filename != ":memory:" {
		dsn += "?_busy_timeout=5000&_journal_mode=WAL&_synchronous=FULL&_foreign_keys=on&_txlock=immediate"
	} else {
		dsn = "file:our-space-test?mode=memory&cache=shared&_foreign_keys=on&_txlock=immediate"
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	// Startup migration only, before serving requests; rebuild nullable WeChat identity atomically.
	if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer db.Exec("PRAGMA foreign_keys=ON")
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 9 {
		return fmt.Errorf("database schema is newer than this server")
	}
	if version == 9 {
		return tx.Commit()
	}
	if version == 8 {
		return migratePluginPreferences(tx)
	}
	if version == 0 {
		_, err := tx.Exec(`
CREATE TABLE users(id TEXT PRIMARY KEY, openid TEXT NOT NULL UNIQUE, created_at INTEGER NOT NULL);
CREATE TABLE spaces(id TEXT PRIMARY KEY, type TEXT NOT NULL CHECK(type IN ('personal','couple')), owner_id TEXT NOT NULL REFERENCES users(id), created_at INTEGER NOT NULL, UNIQUE(id,type));
CREATE TABLE space_members(space_id TEXT NOT NULL, user_id TEXT NOT NULL REFERENCES users(id), type TEXT NOT NULL CHECK(type IN ('personal','couple')), position INTEGER NOT NULL CHECK(position IN (1,2)), CHECK(type='couple' OR position=1), FOREIGN KEY(space_id,type) REFERENCES spaces(id,type), PRIMARY KEY(space_id,user_id), UNIQUE(user_id,type), UNIQUE(space_id,position));
CREATE TABLE invites(code TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES users(id), status TEXT NOT NULL CHECK(status IN ('pending','cancelled','accepted')), created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, accepted_by TEXT REFERENCES users(id), accepted_at INTEGER);
CREATE UNIQUE INDEX one_pending_invite ON invites(owner_id) WHERE status='pending';
CREATE INDEX invite_owner_created ON invites(owner_id,created_at DESC);
CREATE TABLE sessions(token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL);
CREATE INDEX session_expiry ON sessions(expires_at);
CREATE TABLE rate_limits(key TEXT PRIMARY KEY, count INTEGER NOT NULL, expires_at INTEGER NOT NULL);
`)
		if err != nil {
			return err
		}
	}
	if version == 1 {
		if _, err := tx.Exec("CREATE TABLE rate_limits(key TEXT PRIMARY KEY, count INTEGER NOT NULL, expires_at INTEGER NOT NULL)"); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err := tx.Exec(`
CREATE TABLE user_emails(email TEXT PRIMARY KEY NOT NULL, user_id TEXT NOT NULL UNIQUE REFERENCES users(id));
CREATE TABLE email_codes(email TEXT NOT NULL, purpose TEXT NOT NULL, requester TEXT NOT NULL, nonce TEXT NOT NULL, digest BLOB NOT NULL, expires_at INTEGER NOT NULL, attempts INTEGER NOT NULL, PRIMARY KEY(email,purpose,requester));
CREATE INDEX email_codes_expiry ON email_codes(expires_at);
PRAGMA user_version=3;`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS content(id INTEGER PRIMARY KEY AUTOINCREMENT, space_id TEXT NOT NULL REFERENCES spaces(id), kind TEXT NOT NULL CHECK(kind IN ('records','todos','notes')), author_id TEXT NOT NULL REFERENCES users(id), text TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0 CHECK(done IN (0,1)), version INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS content_space_kind_id ON content(space_id,kind,id DESC);
PRAGMA user_version=4;`); err != nil {
		return err
	}
	if version < 5 {
		if _, err := tx.Exec(`CREATE TABLE users_v5(id TEXT PRIMARY KEY, openid TEXT UNIQUE, created_at INTEGER NOT NULL);
INSERT INTO users_v5 SELECT id,openid,created_at FROM users;
DROP TABLE users;
ALTER TABLE users_v5 RENAME TO users;
PRAGMA user_version=5;`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS password_accounts(username TEXT PRIMARY KEY, user_id TEXT NOT NULL UNIQUE REFERENCES users(id), password_hash BLOB NOT NULL, created_at INTEGER NOT NULL);PRAGMA user_version=6;`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS couple_entries(id INTEGER PRIMARY KEY AUTOINCREMENT,space_id TEXT NOT NULL REFERENCES spaces(id),kind TEXT NOT NULL CHECK(kind IN ('todos','anniversaries','moods')),author_id TEXT NOT NULL REFERENCES users(id),text TEXT NOT NULL,done INTEGER NOT NULL DEFAULT 0 CHECK(done IN (0,1)),date TEXT NOT NULL DEFAULT '',version INTEGER NOT NULL DEFAULT 1,created_at INTEGER NOT NULL,updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS couple_entry_page ON couple_entries(space_id,kind,id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS couple_daily_mood ON couple_entries(space_id,author_id,date) WHERE kind='moods';PRAGMA user_version=7;`); err != nil {
		return err
	}
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS profiles(user_id TEXT PRIMARY KEY REFERENCES users(id),gender TEXT NOT NULL DEFAULT 'unspecified',version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS plugin_preferences(user_id TEXT PRIMARY KEY REFERENCES users(id),data TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS module_entries(id INTEGER PRIMARY KEY AUTOINCREMENT,space_id TEXT NOT NULL REFERENCES spaces(id),kind TEXT NOT NULL CHECK(kind IN ('inventory','memories','meals','periods')),author_id TEXT NOT NULL REFERENCES users(id),data TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1,created_at INTEGER NOT NULL,updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS module_page ON module_entries(space_id,kind,id DESC);
CREATE TABLE IF NOT EXISTS cycle_settings(user_id TEXT PRIMARY KEY REFERENCES users(id),days INTEGER NOT NULL DEFAULT 28,version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS media(id TEXT PRIMARY KEY,owner_id TEXT NOT NULL REFERENCES users(id),space_id TEXT NOT NULL REFERENCES spaces(id),kind TEXT NOT NULL,key TEXT NOT NULL,digest TEXT NOT NULL,state TEXT NOT NULL CHECK(state IN ('pending','attached','garbage')),entry_id INTEGER REFERENCES module_entries(id) ON DELETE SET NULL,created_at INTEGER NOT NULL,UNIQUE(owner_id,key));
PRAGMA user_version=8;`); err != nil {
		return err
	}
	return migratePluginPreferences(tx)
}

func migratePluginPreferences(tx *sql.Tx) error {
	// Preserve every existing v8 personal preference and its optimistic-lock version.
	if _, err := tx.Exec(`
CREATE TABLE plugin_preferences_v9(user_id TEXT NOT NULL REFERENCES users(id),scope TEXT NOT NULL CHECK(scope IN ('personal','couple')),data TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1,PRIMARY KEY(user_id,scope));
INSERT INTO plugin_preferences_v9(user_id,scope,data,version)
SELECT user_id,'personal',data,version FROM plugin_preferences;
DROP TABLE plugin_preferences;
ALTER TABLE plugin_preferences_v9 RENAME TO plugin_preferences;
PRAGMA user_version=9;`); err != nil {
		return err
	}
	rows, err := tx.Query("PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	invalid := rows.Next()
	rows.Close()
	if invalid {
		return fmt.Errorf("foreign key violation during identity migration")
	}
	return tx.Commit()
}
