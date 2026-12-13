//go:build unix

package main

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestBackupCompareCleansReportOnBrokenPipe(t *testing.T) {
	// SIGPIPE on fd 1 normally terminates a Go process without running
	// defers. A bytes.Buffer or pipe on a different fd cannot test this.
	if image := os.Getenv("DBTERM_TEST_COMPARE_PIPE_IMAGE"); image != "" {
		err := backupCompareCommand([]string{"--rows", image, image})
		if errors.Is(err, syscall.EPIPE) {
			os.Exit(42) // Avoid the test runner's own write to closed stdout.
		}
		t.Fatalf("expected broken pipe, got %v", err)
	}
	image := filepath.Join(t.TempDir(), "snapshot.db")
	db, err := sql.Open("sqlite", image)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t(id INTEGER PRIMARY KEY); INSERT INTO t VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestBackupCompareCleansReportOnBrokenPipe$")
	cmd.Env = append(os.Environ(), "TMPDIR="+dir, "DBTERM_TEST_COMPARE_PIPE_IMAGE="+image)
	cmd.Stdout, cmd.Stderr = writer, os.Stderr
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 42 {
		t.Fatalf("compare failed to return through cleanup: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("private temporary data remains: %v %v", entries, err)
	}
}
