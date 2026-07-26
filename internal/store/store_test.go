package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/setbap/ToMcP/internal/note"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "notes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCRUDAndRecency(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	a, err := s.Create(ctx, "First", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "Second", "bravo")
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != b.ID {
		t.Fatalf("unexpected initial order: %#v", items)
	}
	content := "alpha updated"
	updated, err := s.Update(ctx, a.ID, note.Update{Content: &content})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.UpdatedAt.After(a.UpdatedAt) {
		t.Fatal("update timestamp did not advance")
	}
	items, _ = s.List(ctx)
	if items[0].ID != a.ID {
		t.Fatal("updated note should be first")
	}
	if err := s.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestSearchAndTitleDeletion(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.Create(ctx, "Same", "first body"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "same", "contains Needle"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Search(ctx, "needle", 50)
	if err != nil || len(got) != 1 {
		t.Fatalf("search = %d, %v", len(got), err)
	}
	if err := s.DeleteByTitle(ctx, "same"); !errors.Is(err, ErrAmbiguousTitle) {
		t.Fatalf("want ambiguity, got %v", err)
	}
	if _, err := s.Create(ctx, "  ", ""); !errors.Is(err, ErrInvalidTitle) {
		t.Fatalf("want invalid title, got %v", err)
	}
}

func TestSearchLimitAndSetting(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for i := 0; i < 55; i++ {
		if _, err := s.Create(ctx, "note", "body"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Search(ctx, "note", 100)
	if err != nil || len(got) != 50 {
		t.Fatalf("limit = %d, %v", len(got), err)
	}
	if err := s.SetSetting(ctx, "last_selection", "abc"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Setting(ctx, "last_selection")
	if err != nil || v != "abc" {
		t.Fatalf("setting=%q %v", v, err)
	}
}

func TestMigratesLegacySecondTimestamps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO notes(id,title,content,created_at,updated_at) VALUES('legacy','Legacy','',1700000000,1700000000)`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n, err := s.Get(context.Background(), "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if n.UpdatedAt.Year() != 2023 {
		t.Fatalf("legacy timestamp not migrated: %s", n.UpdatedAt)
	}
}
