package labs

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
)

var createdAt = time.Date(2026, 12, 23, 10, 15, 0, 0, time.UTC)

func writes(text string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	}
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestLogStoreSavesAndReplacesOneContainersLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lab-logs") // created on first save
	store := NewLogStore(dir, time.Hour, zap.NewNop())

	for _, text := range []string{"first\n", "first\nsecond\n"} {
		if err := store.Save("cyberspace-lab-7", createdAt, writes(text)); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}
	got := files(t, dir)
	if len(got) != 1 || got[0] != "lab-7-20261223T101500Z.log.gz" {
		t.Fatalf("files = %v", got)
	}
	if text := readLog(t, filepath.Join(dir, got[0])); text != "first\nsecond\n" {
		t.Fatalf("log = %q", text)
	}

	// A retry's container reuses the name but was created later.
	if err := store.Save("cyberspace-lab-7", createdAt.Add(5*time.Second), writes("retry\n")); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); len(got) != 2 {
		t.Fatalf("files = %v; want one per container", got)
	}
}

func TestLogStoreKeepsNothingForFailedOrEmptyLogs(t *testing.T) {
	dir := t.TempDir()
	store := NewLogStore(dir, time.Hour, zap.NewNop())

	broken := errors.New("stream broke")
	err := store.Save("cyberspace-lab-7", createdAt, func(w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		return broken
	})
	if !errors.Is(err, broken) {
		t.Fatalf("Save() error = %v; want %v", err, broken)
	}
	if err := store.Save("cyberspace-lab-8", createdAt, writes("")); err != nil {
		t.Fatalf("Save(empty) error = %v", err)
	}
	if got := files(t, dir); len(got) != 0 {
		t.Fatalf("files = %v; want none", got)
	}
}

func TestDeleteExpiredRemovesOnlyOldLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	store := NewLogStore(dir, 30*24*time.Hour, zap.NewNop())
	for name, age := range map[string]time.Duration{
		"lab-1-20261101T000000Z.log.gz": 31 * 24 * time.Hour,
		"lab-2-20261220T000000Z.log.gz": 29 * 24 * time.Hour,
		".lab-log-crashed":              2 * time.Hour,
		".lab-log-saving":               time.Second,
		"notes.txt":                     90 * 24 * time.Hour,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := store.DeleteExpired(now)
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteExpired() = %d, %v; want 2, nil", deleted, err)
	}
	got := files(t, dir)
	if len(got) != 3 || got[0] != ".lab-log-saving" || got[1] != "lab-2-20261220T000000Z.log.gz" || got[2] != "notes.txt" {
		t.Fatalf("files left = %v", got)
	}

	missing := NewLogStore(filepath.Join(dir, "missing"), time.Hour, zap.NewNop())
	if _, err := missing.DeleteExpired(now); err != nil {
		t.Fatalf("DeleteExpired() without a directory error = %v", err)
	}
}
