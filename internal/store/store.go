package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/setbap/ToMcP/internal/note"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound       = errors.New("note not found")
	ErrAmbiguousTitle = errors.New("title matches multiple notes; use an id")
	ErrInvalidTitle   = errors.New("title must not be empty")
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if path != ":memory:" {
		path = filepath.Clean(path)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS notes (
 id TEXT PRIMARY KEY, title TEXT NOT NULL, content TEXT NOT NULL DEFAULT '',
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notes_updated_at ON notes(updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_notes_title ON notes(title COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_notes_content ON notes(content COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
-- Earlier ToMcP versions stored Unix seconds. Convert
-- those values once so existing notes retain their correct dates.
UPDATE notes SET created_at = created_at * 1000000000 WHERE created_at > 0 AND created_at < 1000000000000;
UPDATE notes SET updated_at = updated_at * 1000000000 WHERE updated_at > 0 AND updated_at < 1000000000000;`)
	return err
}

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", ErrInvalidTitle
	}
	return title, nil
}

func (s *Store) Create(ctx context.Context, title, content string) (note.Note, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return note.Note{}, err
	}
	now := time.Now().UTC()
	n := note.Note{ID: uuid.NewString(), Title: title, Content: content, CreatedAt: now, UpdatedAt: now}
	_, err = s.db.ExecContext(ctx, `INSERT INTO notes(id,title,content,created_at,updated_at) VALUES(?,?,?,?,?)`, n.ID, n.Title, n.Content, n.CreatedAt.UnixNano(), n.UpdatedAt.UnixNano())
	return n, err
}

func scan(row interface{ Scan(...any) error }) (note.Note, error) {
	var n note.Note
	var created, updated int64
	err := row.Scan(&n.ID, &n.Title, &n.Content, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	n.CreatedAt, n.UpdatedAt = time.Unix(0, created).UTC(), time.Unix(0, updated).UTC()
	return n, nil
}

func (s *Store) Get(ctx context.Context, id string) (note.Note, error) {
	return scan(s.db.QueryRowContext(ctx, `SELECT id,title,content,created_at,updated_at FROM notes WHERE id=?`, id))
}

func (s *Store) List(ctx context.Context) ([]note.Note, error) {
	return s.query(ctx, `SELECT id,title,content,created_at,updated_at FROM notes ORDER BY updated_at DESC, id DESC`)
}

func (s *Store) Search(ctx context.Context, text string, limit int) ([]note.Note, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	q := "%" + strings.ToLower(strings.TrimSpace(text)) + "%"
	return s.query(ctx, `SELECT id,title,content,created_at,updated_at FROM notes WHERE lower(title) LIKE ? OR lower(content) LIKE ? ORDER BY updated_at DESC, id DESC LIMIT ?`, q, q, limit)
}

func (s *Store) query(ctx context.Context, query string, args ...any) ([]note.Note, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []note.Note
	for rows.Next() {
		n, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) Update(ctx context.Context, id string, change note.Update) (note.Note, error) {
	if change.Title == nil && change.Content == nil {
		return note.Note{}, errors.New("provide title or content")
	}
	n, err := s.Get(ctx, id)
	if err != nil {
		return n, err
	}
	if change.Title != nil {
		n.Title, err = cleanTitle(*change.Title)
		if err != nil {
			return n, err
		}
	}
	if change.Content != nil {
		n.Content = *change.Content
	}
	n.UpdatedAt = time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `UPDATE notes SET title=?,content=?,updated_at=? WHERE id=?`, n.Title, n.Content, n.UpdatedAt.UnixNano(), id)
	return n, err
}

func (s *Store) Delete(ctx context.Context, id string) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := r.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteByTitle(ctx context.Context, title string) error {
	rows, err := s.query(ctx, `SELECT id,title,content,created_at,updated_at FROM notes WHERE title = ? COLLATE NOCASE`, title)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return ErrNotFound
	}
	if len(rows) > 1 {
		return ErrAmbiguousTitle
	}
	return s.Delete(ctx, rows[0].ID)
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func Preview(content string) string {
	content = strings.Join(strings.Fields(content), " ")
	if len(content) > 160 {
		return content[:157] + "..."
	}
	return content
}
func ErrorMessage(err error) string {
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrAmbiguousTitle) || errors.Is(err, ErrInvalidTitle) {
		return err.Error()
	}
	return fmt.Sprintf("database error: %v", err)
}
