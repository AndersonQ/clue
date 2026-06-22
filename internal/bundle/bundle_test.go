package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func makeDirWithNdjson(t *testing.T, root, subpath string, ndjson bool) string {
	t.Helper()
	dir := filepath.Join(root, subpath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if ndjson {
		f, err := os.Create(filepath.Join(dir, "elastic-agent.ndjson"))
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	return dir
}

func TestFindLogsDir(t *testing.T) {
	t.Run("elastic-agent-* subdir", func(t *testing.T) {
		root := t.TempDir()
		want := makeDirWithNdjson(t, root, "logs/elastic-agent-9.3.1-2ec835", true)
		got, err := FindLogsDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})

	t.Run("data subdir", func(t *testing.T) {
		root := t.TempDir()
		want := makeDirWithNdjson(t, root, "logs/data", true)
		got, err := FindLogsDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})

	t.Run("events dir ignored even with ndjson", func(t *testing.T) {
		root := t.TempDir()
		makeDirWithNdjson(t, root, "logs/events", true)
		_, err := FindLogsDir(root)
		if err == nil {
			t.Fatal("expected error: events dir should be ignored")
		}
	})

	t.Run("events dir ignored, other dir returned", func(t *testing.T) {
		root := t.TempDir()
		makeDirWithNdjson(t, root, "logs/events", true)
		want := makeDirWithNdjson(t, root, "logs/data", true)
		got, err := FindLogsDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	})

	t.Run("subdir without ndjson skipped", func(t *testing.T) {
		root := t.TempDir()
		makeDirWithNdjson(t, root, "logs/data", false)
		_, err := FindLogsDir(root)
		if err == nil {
			t.Fatal("expected error: dir with no ndjson files should be skipped")
		}
	})

	t.Run("no logs dir", func(t *testing.T) {
		root := t.TempDir()
		_, err := FindLogsDir(root)
		if err == nil {
			t.Fatal("expected error for missing logs dir")
		}
	})
}
