//go:build duckdb && cgo && (amd64 || arm64)

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	duckdb "github.com/duckdb/duckdb-go/v2"
	"golang.org/x/sys/unix"
)

const DuckDBAvailable = true

// DuckDB uses process-scoped fcntl locks. Closing *any* descriptor for
// the same inode (e.g. after backup) can drop those locks on Linux. Keep
// an independent shared open-file-description lock for the pool lifetime.
type lockedDuckConnector struct {
	*duckdb.Connector
	file *os.File
}

func (c *lockedDuckConnector) Close() error {
	return errors.Join(c.Connector.Close(), c.file.Close())
}

func openDuckDB(ctx context.Context, path string) (*sql.DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, info, err := LockDuckDBFile(path)
	if err != nil {
		return nil, err
	}
	connector, err := duckdb.NewConnector(path+"?access_mode=read_only&enable_external_access=false&autoload_known_extensions=false&autoinstall_known_extensions=false&allow_community_extensions=false&threads=4&lock_configuration=true", nil)
	if err != nil {
		file.Close()
		return nil, err
	}
	db := sql.OpenDB(&lockedDuckConnector{connector, file})
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	// A literal dot in the schema would alias a different schema.table.
	var dotted bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM duckdb_schemas()
WHERE database_name = current_database() AND contains(schema_name, '.'))`).Scan(&dotted)
	if err == nil && dotted {
		err = fmt.Errorf("DuckDB schema names containing dots are not supported")
	}
	if err == nil {
		err = CheckDuckDBFile(path, info)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func lockDuckReader(file *os.File) error {
	return unix.FcntlFlock(file.Fd(), unix.F_OFD_SETLK, &unix.Flock_t{Type: unix.F_RDLCK})
}
