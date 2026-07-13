// Package store persists transcripts in SQLite and exposes full-text search
// backed by an FTS5 index. The driver is pure-Go (modernc.org/sqlite), so the
// binary builds and cross-compiles without cgo.
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Record is a stored transcript.
type Record struct {
	ID         int64
	SourcePath string
	Language   string
	Text       string
	Summary    string
	CreatedAt  time.Time
}

// Result is a single full-text search hit with a highlighted snippet.
type Result struct {
	ID         int64
	SourcePath string
	Language   string
	Snippet    string
	CreatedAt  time.Time
}

// Store wraps the SQLite connection.
type Store struct {
	db *sql.DB
}

// Open opens (and if needed creates) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS transcripts (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	source_path TEXT NOT NULL,
	language    TEXT,
	text        TEXT NOT NULL,
	summary     TEXT,
	created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE VIRTUAL TABLE IF NOT EXISTS transcripts_fts USING fts5(
	text, source_path,
	content='transcripts', content_rowid='id'
);

-- Keep the FTS index in sync with the content table.
CREATE TRIGGER IF NOT EXISTS transcripts_ai AFTER INSERT ON transcripts BEGIN
	INSERT INTO transcripts_fts(rowid, text, source_path)
	VALUES (new.id, new.text, new.source_path);
END;
CREATE TRIGGER IF NOT EXISTS transcripts_ad AFTER DELETE ON transcripts BEGIN
	INSERT INTO transcripts_fts(transcripts_fts, rowid, text, source_path)
	VALUES ('delete', old.id, old.text, old.source_path);
END;
CREATE TRIGGER IF NOT EXISTS transcripts_au AFTER UPDATE ON transcripts BEGIN
	INSERT INTO transcripts_fts(transcripts_fts, rowid, text, source_path)
	VALUES ('delete', old.id, old.text, old.source_path);
	INSERT INTO transcripts_fts(rowid, text, source_path)
	VALUES (new.id, new.text, new.source_path);
END;
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// Save inserts a transcript and returns its new id.
func (s *Store) Save(r Record) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO transcripts (source_path, language, text, summary) VALUES (?, ?, ?, ?)`,
		r.SourcePath, r.Language, r.Text, r.Summary,
	)
	if err != nil {
		return 0, fmt.Errorf("save transcript: %w", err)
	}
	return res.LastInsertId()
}

// Search runs an FTS5 MATCH query, returning ranked snippets (best first).
func (s *Store) Search(query string, limit int) ([]Result, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`
SELECT t.id, t.source_path, t.language,
       snippet(transcripts_fts, 0, '[', ']', ' … ', 12) AS snip,
       t.created_at
FROM transcripts_fts f
JOIN transcripts t ON t.id = f.rowid
WHERE transcripts_fts MATCH ?
ORDER BY rank
LIMIT ?`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()

	var out []Result
	for rows.Next() {
		var r Result
		if err := rows.Scan(&r.ID, &r.SourcePath, &r.Language, &r.Snippet, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// List returns the most recent transcripts, newest first.
func (s *Store) List(limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, source_path, language, text, summary, created_at
		 FROM transcripts ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		var r Record
		var lang, summary sql.NullString
		if err := rows.Scan(&r.ID, &r.SourcePath, &lang, &r.Text, &summary, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Language, r.Summary = lang.String, summary.String
		out = append(out, r)
	}
	return out, rows.Err()
}
