package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

func TestProfilerProtectsCatalogAndOperationLock(t *testing.T) {
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	path, err := profiler.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{path, path + ".journal.lock"} {
		if err := os.WriteFile(f, nil, 0600); err != nil {
			t.Fatal(err)
		}
		makeBackupPathBroad(t, f, false)
	}
	makeBackupPathBroad(t, dir, true)
	store, err := profiler.OpenDefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	assertBackupPrivateDirectory(t, dir)
	for _, suffix := range []string{"", "-wal", "-shm", ".journal.lock"} {
		assertBackupPrivateFile(t, path+suffix)
	}
}

func TestProfilerRejectsLinkedStateBeforeOpen(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		state := t.TempDir()
		t.Setenv("DBTERM_STATE_DIR", state)
		target := t.TempDir()
		if err := os.Symlink(target, filepath.Join(state, "change-profiler")); err != nil {
			t.Skip(err)
		}
		if store, err := profiler.OpenDefaultStore(); err == nil {
			store.Close()
			t.Fatal("opened linked directory")
		} else if !strings.Contains(err.Error(), "DBTERM_STATE_DIR") {
			t.Fatalf("missing relocation guidance: %v", err)
		}
		if files, err := os.ReadDir(target); err != nil || len(files) != 0 {
			t.Fatalf("wrote through directory link: %v %v", files, err)
		}
	})
	for _, suffix := range []string{"", "-wal", "-shm", "-journal", ".journal.lock"} {
		t.Run("catalog"+suffix, func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("DBTERM_STATE_DIR", state)
			path, err := profiler.DefaultPath()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(state, "unchanged")
			if err := os.WriteFile(target, []byte("fixture"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path+suffix); err != nil {
				t.Skip(err)
			}
			if store, err := profiler.OpenDefaultStore(); err == nil {
				store.Close()
				t.Fatal("followed a linked catalog file")
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != "fixture" {
				t.Fatalf("changed target: %q %v", data, err)
			}
			if suffix != "" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("opened SQLite before rejecting a linked sidecar")
				}
			}
		})
	}
}

func TestProducerIDFileIsPrivate(t *testing.T) {
	state := t.TempDir()
	t.Setenv("DBTERM_STATE_DIR", state)

	if _, err := resolveProducerID(""); err != nil {
		t.Fatal(err)
	}
	assertBackupPrivateFile(t, filepath.Join(state, "backup", producerIDFilename))
}

func TestOpenDefaultStoreProtectsCatalogDirectoryAndSidecars(t *testing.T) {
	state := t.TempDir()
	t.Setenv("DBTERM_STATE_DIR", state)
	directory := filepath.Join(state, "backup")
	if err := os.MkdirAll(directory, 0o777); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "backups.db")
	if err := os.WriteFile(path, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	makeBackupPathBroad(t, path, false)
	makeBackupPathBroad(t, directory, true)

	store, err := OpenDefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetMeta(context.Background(), "privacy-test", "secret"); err != nil {
		t.Fatal(err)
	}

	assertBackupPrivateDirectory(t, directory)
	assertBackupPrivateFile(t, path)
	for _, suffix := range []string{"-wal", "-shm"} {
		sidecar := path + suffix
		if _, err := os.Stat(sidecar); err != nil {
			t.Fatalf("SQLite %s sidecar was not present for its privacy check: %v", suffix, err)
		}
		assertBackupPrivateFile(t, sidecar)
	}
}

func TestPrivateNativeStageDirectoriesArePrivate(t *testing.T) {
	state := t.TempDir()
	t.Setenv("DBTERM_STATE_DIR", state)

	root, err := privateNativeStageRoot()
	if err != nil {
		t.Fatal(err)
	}
	assertBackupPrivateDirectory(t, root)
	directory, err := newPrivateNativeStage(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	assertBackupPrivateDirectory(t, directory)
}
