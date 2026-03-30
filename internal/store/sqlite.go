package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MattMacGregor/jot/internal/note"
	_ "modernc.org/sqlite"
)

// Store manages the SQLite database for note indexing.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at the given path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS notes (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		content    TEXT NOT NULL,
		bucket     TEXT NOT NULL,
		sub_bucket TEXT NOT NULL DEFAULT '',
		file_path  TEXT NOT NULL UNIQUE,
		done       INTEGER NOT NULL DEFAULT 0,
		linear_url TEXT NOT NULL DEFAULT '',
		pr_url     TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	CREATE VIRTUAL TABLE IF NOT EXISTS notes_fts USING fts5(
		content, bucket, sub_bucket, content='notes', content_rowid='id'
	);

	CREATE TRIGGER IF NOT EXISTS notes_ai AFTER INSERT ON notes BEGIN
		INSERT INTO notes_fts(rowid, content, bucket, sub_bucket)
		VALUES (new.id, new.content, new.bucket, new.sub_bucket);
	END;

	CREATE TRIGGER IF NOT EXISTS notes_ad AFTER DELETE ON notes BEGIN
		INSERT INTO notes_fts(notes_fts, rowid, content, bucket, sub_bucket)
		VALUES ('delete', old.id, old.content, old.bucket, old.sub_bucket);
	END;

	CREATE TRIGGER IF NOT EXISTS notes_au AFTER UPDATE ON notes BEGIN
		INSERT INTO notes_fts(notes_fts, rowid, content, bucket, sub_bucket)
		VALUES ('delete', old.id, old.content, old.bucket, old.sub_bucket);
		INSERT INTO notes_fts(rowid, content, bucket, sub_bucket)
		VALUES (new.id, new.content, new.bucket, new.sub_bucket);
	END;
	`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	// Add columns for existing databases (safe to call repeatedly).
	migrations := []string{
		`ALTER TABLE notes ADD COLUMN done INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE notes ADD COLUMN linear_url TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE notes ADD COLUMN pr_url TEXT NOT NULL DEFAULT ''`,
	}
	for _, m := range migrations {
		s.db.Exec(m) // ignore "duplicate column" errors
	}

	return nil
}

const noteCols = `id, content, bucket, sub_bucket, file_path, done, linear_url, pr_url, created_at, updated_at`
const noteColsJoin = `n.id, n.content, n.bucket, n.sub_bucket, n.file_path, n.done, n.linear_url, n.pr_url, n.created_at, n.updated_at`

// Insert adds a note to the database and returns its ID.
func (s *Store) Insert(n *note.Note) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	created := n.CreatedAt.UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`INSERT INTO notes (content, bucket, sub_bucket, file_path, done, linear_url, pr_url, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Content, n.Bucket, n.SubBucket, n.FilePath, boolToInt(n.Done), n.LinearURL, n.PRURL, created, now,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Search performs a full-text search and returns matching notes.
// Falls back to LIKE-based substring search when FTS yields no results.
func (s *Store) Search(query string, limit int, includeAll bool) ([]note.Note, error) {
	if limit <= 0 {
		limit = 20
	}

	doneFilter := "AND n.done = 0"
	if includeAll {
		doneFilter = ""
	}

	// FTS with AND (exact match — all terms present) first, then OR (any term).
	// Deduplicate and return AND matches ranked first.
	seen := make(map[int64]bool)
	var results []note.Note

	// Pass 1: AND query — notes matching ALL terms rank highest.
	ftsAnd := buildFTSQuery(query, " ")
	if rows, err := s.db.Query(
		fmt.Sprintf(`SELECT %s FROM notes_fts f JOIN notes n ON n.id = f.rowid
		 WHERE notes_fts MATCH ? %s ORDER BY rank LIMIT ?`, noteColsJoin, doneFilter),
		ftsAnd, limit,
	); err == nil {
		notes, _ := scanNotes(rows)
		rows.Close()
		for _, n := range notes {
			seen[n.ID] = true
			results = append(results, n)
		}
	}

	// Pass 2: OR query — notes matching ANY term fill remaining slots.
	remaining := limit - len(results)
	if remaining > 0 {
		ftsOr := buildFTSQuery(query, " OR ")
		if rows, err := s.db.Query(
			fmt.Sprintf(`SELECT %s FROM notes_fts f JOIN notes n ON n.id = f.rowid
			 WHERE notes_fts MATCH ? %s ORDER BY rank LIMIT ?`, noteColsJoin, doneFilter),
			ftsOr, remaining*2, // fetch extra since we dedupe
		); err == nil {
			notes, _ := scanNotes(rows)
			rows.Close()
			for _, n := range notes {
				if !seen[n.ID] {
					seen[n.ID] = true
					results = append(results, n)
					if len(results) >= limit {
						break
					}
				}
			}
		}
	}

	if len(results) > 0 {
		return results, nil
	}

	// Pass 3: LIKE fallback for each word with OR (handles substrings FTS misses).
	doneFilterSimple := "AND done = 0"
	if includeAll {
		doneFilterSimple = ""
	}
	words := strings.Fields(query)
	var conditions []string
	var args []any
	for _, w := range words {
		pattern := "%" + w + "%"
		conditions = append(conditions, "(content LIKE ? OR bucket LIKE ? OR sub_bucket LIKE ?)")
		args = append(args, pattern, pattern, pattern)
	}
	where := strings.Join(conditions, " OR ")
	args = append(args, limit)
	rows, err := s.db.Query(
		fmt.Sprintf(`SELECT %s FROM notes
		 WHERE (%s) %s
		 ORDER BY created_at DESC
		 LIMIT ?`, noteCols, where, doneFilterSimple),
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotes(rows)
}

// buildFTSQuery quotes each term and appends * for prefix matching.
// sep controls how terms are joined: " " for AND, " OR " for OR.
func buildFTSQuery(query string, sep string) string {
	terms := strings.Fields(query)
	quoted := make([]string, len(terms))
	for i, t := range terms {
		t = strings.ReplaceAll(t, `"`, `""`)
		quoted[i] = `"` + t + `"` + "*"
	}
	return strings.Join(quoted, sep)
}

// Recent returns the most recent notes.
func (s *Store) Recent(limit int, includeAll bool) ([]note.Note, error) {
	if limit <= 0 {
		limit = 20
	}
	doneFilter := "WHERE done = 0"
	if includeAll {
		doneFilter = ""
	}
	rows, err := s.db.Query(
		fmt.Sprintf(`SELECT %s FROM notes %s ORDER BY created_at DESC LIMIT ?`, noteCols, doneFilter),
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotes(rows)
}

// List returns notes filtered by bucket and optional sub-bucket.
func (s *Store) List(bucket, subBucket string, limit int, includeAll bool) ([]note.Note, error) {
	if limit <= 0 {
		limit = 100
	}

	doneFilter := "done = 0"
	if includeAll {
		doneFilter = "1=1"
	}

	var rows *sql.Rows
	var err error

	switch {
	case bucket == "":
		rows, err = s.db.Query(
			fmt.Sprintf(`SELECT %s FROM notes WHERE %s ORDER BY created_at DESC LIMIT ?`, noteCols, doneFilter),
			limit)
	case subBucket != "":
		rows, err = s.db.Query(
			fmt.Sprintf(`SELECT %s FROM notes WHERE bucket = ? AND sub_bucket = ? AND %s ORDER BY created_at DESC LIMIT ?`, noteCols, doneFilter),
			bucket, subBucket, limit)
	default:
		rows, err = s.db.Query(
			fmt.Sprintf(`SELECT %s FROM notes WHERE bucket = ? AND %s ORDER BY created_at DESC LIMIT ?`, noteCols, doneFilter),
			bucket, limit)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotes(rows)
}

// GetByID returns a single note by ID.
func (s *Store) GetByID(id int64) (*note.Note, error) {
	row := s.db.QueryRow(
		fmt.Sprintf(`SELECT %s FROM notes WHERE id = ?`, noteCols), id)

	var n note.Note
	var created, updated string
	var done int
	if err := row.Scan(&n.ID, &n.Content, &n.Bucket, &n.SubBucket, &n.FilePath, &done, &n.LinearURL, &n.PRURL, &created, &updated); err != nil {
		return nil, err
	}
	n.Done = done != 0
	n.CreatedAt, _ = time.Parse(time.RFC3339, created)
	n.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return &n, nil
}

// ToggleDone flips the done flag on a note. Returns the new state.
func (s *Store) ToggleDone(id int64) (bool, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE notes SET done = CASE WHEN done = 0 THEN 1 ELSE 0 END, updated_at = ? WHERE id = ?`,
		now, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, fmt.Errorf("note %d not found", id)
	}
	// Read back the new state.
	var done int
	s.db.QueryRow(`SELECT done FROM notes WHERE id = ?`, id).Scan(&done)
	return done != 0, nil
}

// UpdateContent changes a note's content.
func (s *Store) UpdateContent(id int64, content string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE notes SET content = ?, updated_at = ? WHERE id = ?`,
		content, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("note %d not found", id)
	}
	return nil
}

// UpdateBucket changes a note's bucket, sub-bucket, and file path.
func (s *Store) UpdateBucket(id int64, bucket, subBucket, filePath string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE notes SET bucket = ?, sub_bucket = ?, file_path = ?, updated_at = ? WHERE id = ?`,
		bucket, subBucket, filePath, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("note %d not found", id)
	}
	return nil
}

// MarkDone sets the done flag on a note.
func (s *Store) MarkDone(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE notes SET done = 1, updated_at = ? WHERE id = ?`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("note %d not found", id)
	}
	return nil
}

// SetLinks updates the linear and/or PR URLs on a note.
func (s *Store) SetLinks(id int64, linearURL, prURL string) error {
	now := time.Now().UTC().Format(time.RFC3339)

	sets := []string{"updated_at = ?"}
	args := []any{now}

	if linearURL != "" {
		sets = append(sets, "linear_url = ?")
		args = append(args, linearURL)
	}
	if prURL != "" {
		sets = append(sets, "pr_url = ?")
		args = append(args, prURL)
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE notes SET %s WHERE id = ?`, strings.Join(sets, ", "))
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("note %d not found", id)
	}
	return nil
}

// Delete removes a note by ID.
func (s *Store) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM notes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("note %d not found", id)
	}
	return nil
}

func scanNotes(rows *sql.Rows) ([]note.Note, error) {
	var notes []note.Note
	for rows.Next() {
		var n note.Note
		var created, updated string
		var done int
		if err := rows.Scan(&n.ID, &n.Content, &n.Bucket, &n.SubBucket, &n.FilePath, &done, &n.LinearURL, &n.PRURL, &created, &updated); err != nil {
			return nil, err
		}
		n.Done = done != 0
		n.CreatedAt, _ = time.Parse(time.RFC3339, created)
		n.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// All returns every note in the database.
func (s *Store) All() ([]note.Note, error) {
	rows, err := s.db.Query(
		fmt.Sprintf(`SELECT %s FROM notes ORDER BY created_at ASC`, noteCols))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotes(rows)
}

// Upsert inserts or updates a note, matching on file_path.
func (s *Store) Upsert(n *note.Note) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	created := n.CreatedAt.UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`INSERT INTO notes (content, bucket, sub_bucket, file_path, done, linear_url, pr_url, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(file_path) DO UPDATE SET
		   content = excluded.content,
		   bucket = excluded.bucket,
		   sub_bucket = excluded.sub_bucket,
		   done = excluded.done,
		   linear_url = excluded.linear_url,
		   pr_url = excluded.pr_url,
		   updated_at = excluded.updated_at`,
		n.Content, n.Bucket, n.SubBucket, n.FilePath, boolToInt(n.Done), n.LinearURL, n.PRURL, created, now,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
