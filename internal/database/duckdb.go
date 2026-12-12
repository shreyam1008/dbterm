package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LockDuckDBFile returns the exact descriptor protected by the reader lock.
// Backups must copy from this descriptor, never reopen a replaceable path.
func LockDuckDBFile(path string) (*os.File, os.FileInfo, error) {
	// duckdb-go treats everything after '?' as connection options.
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "?#%") || strings.TrimSpace(path) != path {
		return nil, nil, fmt.Errorf("DuckDB needs an absolute local path without ?, #, %% or surrounding spaces")
	}
	original, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !original.Mode().IsRegular() || original.Size() < 12288 {
		return nil, nil, fmt.Errorf("expected a non-empty DuckDB database file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*os.File, os.FileInfo, error) {
		file.Close()
		return nil, nil, err
	}
	if err := lockDuckReader(file); err != nil {
		return fail(fmt.Errorf("lock DuckDB for reading (close any writer): %w", err))
	}
	info, err := file.Stat()
	if err != nil {
		return fail(err)
	}
	if !os.SameFile(original, info) {
		return fail(fmt.Errorf("DuckDB database replaced while opening"))
	}
	if err := CheckDuckDBFile(path, info); err != nil {
		return fail(err)
	}
	var magic [4]byte
	if _, err := file.ReadAt(magic[:], 8); err != nil || string(magic[:]) != "DUCK" {
		return fail(fmt.Errorf("expected a DuckDB database header"))
	}
	return file, info, nil
}

// CheckDuckDBFile requires a standalone, checkpointed database. A separate
// WAL is not part of the backup and must never be silently omitted.
func CheckDuckDBFile(path string, original os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(original, current) ||
		original.Size() != current.Size() || !original.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("DuckDB database changed or is not a regular file")
	}
	if _, err := os.Lstat(path + ".wal"); !os.IsNotExist(err) {
		return fmt.Errorf("DuckDB requires a standalone file; close the writer and check the .wal sidecar")
	}
	return nil
}
