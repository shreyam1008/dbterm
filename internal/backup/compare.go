package backup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
)

// CompareImages compares sealed database images, never SQL scripts. Reuse
// restore's hash-checked private staging and wrapper limits without opening
// any live target or executing restore commands.
func CompareImages(ctx context.Context, store *profiler.Store, before, after string, opts InspectOptions, progress profiler.ProgressFunc) (profiler.Anchor, error) {
	var images [2]*sql.DB
	var engine config.DBType
	var names, hashes [2]string
	for i, path := range []string{before, after} {
		side := []string{"before", "after"}[i]
		if progress != nil {
			progress(profiler.Progress{Phase: "checking " + side + " backup"})
		}
		image, inspection, cleanup, err := stageComparisonImage(ctx, path, opts)
		if err != nil {
			return profiler.Anchor{}, fmt.Errorf("%s backup: %w", side, err)
		}
		defer cleanup()
		if i == 1 && engine != inspection.Engine {
			return profiler.Anchor{}, fmt.Errorf("cannot compare %s with %s; use two images of the same engine", engine, inspection.Engine)
		}
		engine = inspection.Engine
		images[i] = image
		names[i], hashes[i] = filepath.Base(inspection.Path), inspection.SHA256
	}
	return store.CompareBackups(ctx, images[0], images[1], engine, fmt.Sprintf("%q → %q", names[0], names[1]),
		fmt.Sprintf("SHA-256 before: %s · after: %s", hashes[0], hashes[1]), progress)
}

func stageComparisonImage(ctx context.Context, path string, opts InspectOptions) (*sql.DB, *Inspection, func(), error) {
	inspection, err := Inspect(ctx, path, opts)
	if err != nil {
		return nil, nil, nil, err
	}
	if inspection.Locked {
		return nil, nil, nil, fmt.Errorf("provide an age identity to compare encrypted backups")
	}
	format, err := databaseRestoreFormat(inspection)
	sqlite := format == FormatSQLiteDatabase && inspection.Engine == config.SQLite
	duck := format == FormatDuckDB && inspection.Engine == config.DuckDB
	if err != nil || (!sqlite && !duck) {
		return nil, nil, nil, fmt.Errorf("comparison requires a database image, found %s", format)
	}
	checkSource := func() error {
		if len(inspection.Wrappers) != 0 || inspection.Format == FormatDBTermBundle {
			return nil
		}
		if duck {
			if _, err := os.Lstat(inspection.Path + ".wal"); !os.IsNotExist(err) {
				return fmt.Errorf("DuckDB snapshot has a .wal sidecar or its absence cannot be verified")
			}
			return nil
		}
		return ensureNoSQLiteSidecars(inspection.Path)
	}
	if err := checkSource(); err != nil {
		return nil, nil, nil, err
	}
	payload, err := materializeRestorePayload(ctx, inspection, RestoreOptions{
		AgeIdentityPath: opts.AgeIdentityPath, MaxDecodedBytes: opts.MaxDecodedBytes,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	var db *sql.DB
	cleanup := func() {
		if db != nil {
			_ = db.Close()
		}
		payload.cleanup()
		// Reading a standalone image in WAL mode can create sidecars next
		// to the private copy, even when the database itself is read-only.
		for _, suffix := range []string{"-shm", "-wal"} {
			_ = os.Remove(payload.path + suffix)
		}
	}
	if err = checkSource(); err == nil && duck {
		db, err = database.ConnectContext(ctx, &config.ConnectionConfig{Type: config.DuckDB, FilePath: payload.path, ReadOnly: true})
		if err == nil {
			return db, inspection, cleanup, nil
		}
		err = fmt.Errorf("open staged DuckDB image in the temporary directory: %w", err)
	}
	if err == nil {
		err = validateSQLiteDatabaseFile(ctx, payload.path)
	}
	if err == nil {
		db, err = sql.Open("sqlite", sqliteFileDSN(payload.path, "ro"))
	}
	if err == nil {
		db.SetMaxOpenConns(1)
		err = checkBackupSourceJournals(ctx, db, config.SQLite)
	}
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	return db, inspection, cleanup, nil
}
