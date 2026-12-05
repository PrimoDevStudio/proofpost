// Package store keeps spaces, testimonials, requests and widgets in SQLite.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

type Store struct {
	db  *sql.DB
	Now func() time.Time
}

func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path
	}
	dsn += sep(dsn) + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		// Every connection to :memory: is a new database.
		db.SetMaxOpenConns(1)
	}
	s := &Store{db: db, Now: time.Now}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func sep(dsn string) string {
	if strings.Contains(dsn, "?") {
		return "&"
	}
	return "?"
}

func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	email TEXT NOT NULL UNIQUE COLLATE NOCASE,
	name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS spaces (
	id INTEGER PRIMARY KEY,
	slug TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	location TEXT NOT NULL DEFAULT '',
	brand_color TEXT NOT NULL DEFAULT '#1f3a5f',
	accent TEXT NOT NULL DEFAULT '#f2b134',
	heading TEXT NOT NULL DEFAULT '',
	intro TEXT NOT NULL DEFAULT '',
	prompt TEXT NOT NULL DEFAULT '',
	location_label TEXT NOT NULL DEFAULT 'Town or neighborhood',
	allow_video INTEGER NOT NULL DEFAULT 1,
	max_video_seconds INTEGER NOT NULL DEFAULT 90,
	thank_you TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS requests (
	id INTEGER PRIMARY KEY,
	space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
	code TEXT NOT NULL UNIQUE,
	label TEXT NOT NULL,
	heading TEXT NOT NULL DEFAULT '',
	views INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS testimonials (
	id INTEGER PRIMARY KEY,
	space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
	request_id INTEGER REFERENCES requests(id) ON DELETE SET NULL,
	status TEXT NOT NULL DEFAULT 'new',
	kind TEXT NOT NULL DEFAULT 'text',
	rating INTEGER NOT NULL DEFAULT 0,
	body TEXT NOT NULL DEFAULT '',
	author_name TEXT NOT NULL,
	author_location TEXT NOT NULL DEFAULT '',
	author_email TEXT NOT NULL DEFAULT '',
	consent_text TEXT NOT NULL,
	consent_at INTEGER NOT NULL,
	source TEXT NOT NULL DEFAULT 'form',
	import_id INTEGER,
	video_file TEXT NOT NULL DEFAULT '',
	poster_file TEXT NOT NULL DEFAULT '',
	video_seconds INTEGER NOT NULL DEFAULT 0,
	video_state TEXT NOT NULL DEFAULT '',
	featured INTEGER NOT NULL DEFAULT 0,
	tags TEXT NOT NULL DEFAULT '',
	ip_hash TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	reviewed_at INTEGER
);
CREATE INDEX IF NOT EXISTS testimonials_space_status ON testimonials(space_id, status, created_at);

CREATE TABLE IF NOT EXISTS imports (
	id INTEGER PRIMARY KEY,
	space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
	filename TEXT NOT NULL,
	rows_added INTEGER NOT NULL,
	rows_skipped INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS widgets (
	id INTEGER PRIMARY KEY,
	space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
	token TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'wall',
	auto_add INTEGER NOT NULL DEFAULT 1,
	settings TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS widget_items (
	widget_id INTEGER NOT NULL REFERENCES widgets(id) ON DELETE CASCADE,
	testimonial_id INTEGER NOT NULL REFERENCES testimonials(id) ON DELETE CASCADE,
	PRIMARY KEY (widget_id, testimonial_id)
);
`

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *Store) now() int64 { return s.Now().Unix() }

// Token returns a random lowercase string, safe for URLs.
func Token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return strings.ToLower(strings.TrimRight(base32.StdEncoding.EncodeToString(b), "="))
}

func unix(v int64) time.Time { return time.Unix(v, 0).UTC() }

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func wrap(op string, err error) error {
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) {
		return err
	}
	return fmt.Errorf("%s: %w", op, err)
}
