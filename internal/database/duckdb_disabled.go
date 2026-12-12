//go:build !duckdb || !cgo || !linux || (!amd64 && !arm64)

package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

const DuckDBAvailable = false

func lockDuckReader(*os.File) error {
	return fmt.Errorf("DuckDB reader locking is unavailable in this build")
}

func openDuckDB(context.Context, string) (*sql.DB, error) {
	return nil, fmt.Errorf("DuckDB requires a Linux amd64 or arm64 build with CGO_ENABLED=1 and -tags duckdb")
}
