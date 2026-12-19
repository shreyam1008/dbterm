package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"github.com/shreyam1008/dbterm/internal/readsql"
)

const (
	querySQLBytes    = 32 << 10
	queryCellBytes   = 64 << 10
	queryOutputBytes = 2 << 20
)

const queryUsage = `Usage: dbterm query (--sqlite FILE | --connection ID) [--limit N] [--timeout DURATION] [SQL]

Run one read-only statement. Omit SQL to read it from standard input.
Put -- before a SQL argument that begins with a dash.
Find saved connection IDs with dbterm connections list.
  dbterm query --sqlite shop.db 'SELECT * FROM orders ORDER BY id LIMIT 10'
  dbterm query --connection my-profile-id --limit 20 < report.sql

JSON output: columns, rows, row_count, truncated. Defaults: 100 rows, 8s.
Limits: 200 rows, 30s, 32 KiB SQL, 128 columns, 64 KiB per cell, 2 MiB JSON.
Tagged values: integer (large), base64 (binary), text_base64 (invalid UTF-8),
time (driver-parsed). For exact SQLite date text, select +placed AS placed.
Use LIMIT in SQL to bound server work. Use read-only credentials for remote databases.
`

func runQueryCommand(args []string, input io.Reader, output io.Writer) error {
	if len(args) == 0 || isHelpArg(args[0]) {
		_, err := io.WriteString(output, queryUsage)
		return err
	}
	flags := flag.NewFlagSet("dbterm query", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("sqlite", "", "existing database file")
	id := flags.String("connection", "", "saved connection ID")
	limit := flags.Int("limit", 100, "maximum rows")
	timeout := flags.Duration("timeout", 8*time.Second, "database deadline")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("invalid flags; see dbterm query --help")
	}
	if (*path == "") == (*id == "") || flags.NArg() > 1 {
		return fmt.Errorf("provide exactly one --sqlite FILE or --connection ID and at most one SQL argument")
	}
	if *limit < 1 || *limit > 200 || *timeout <= 0 || *timeout > 30*time.Second {
		return fmt.Errorf("use --limit 1 to 200 and a positive --timeout up to 30s")
	}
	query := flags.Arg(0)
	if flags.NArg() == 0 {
		data, err := io.ReadAll(io.LimitReader(input, querySQLBytes+1))
		if err != nil {
			return fmt.Errorf("read SQL: %w", err)
		}
		query = string(data)
	}
	if len(query) > querySQLBytes {
		return fmt.Errorf("SQL exceeds the 32 KiB limit")
	}
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) {
		return fmt.Errorf("SQL must be valid UTF-8 without NUL bytes")
	}
	cfg, err := queryTarget(*path, *id)
	if err != nil {
		return err
	}
	if err := readsql.Validate(query, querySQLBytes, cfg.Type, false); err != nil {
		return fmt.Errorf("read-only policy: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	db, err := database.ConnectContext(ctx, &cfg)
	if err != nil {
		return queryDatabaseError(ctx, cfg, "connect", err)
	}
	defer db.Close()
	rows, finish, err := readsql.Query(ctx, db, cfg, query)
	if err != nil {
		return queryDatabaseError(ctx, cfg, "read", err)
	}
	defer finish()
	defer rows.Close()
	data, err := queryJSON(ctx, cfg, rows, *limit)
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return queryDatabaseError(ctx, cfg, "finish read", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = output.Write(data)
	return err
}

func queryTarget(path, id string) (config.ConnectionConfig, error) {
	if path != "" {
		// Treat the entire argument as a filesystem path, never as a DSN.
		absolute, err := filepath.Abs(path)
		if err != nil {
			return config.ConnectionConfig{}, err
		}
		return config.ConnectionConfig{Type: config.SQLite, FilePath: absolute, ReadOnly: true}, nil
	}
	store, err := config.LoadStore()
	if err != nil {
		return config.ConnectionConfig{}, fmt.Errorf("could not load saved profiles")
	}
	index := store.ConnectionIndex(id)
	if index < 0 {
		return config.ConnectionConfig{}, fmt.Errorf("no saved profile with that connection ID")
	}
	cfg := store.Connections[index]
	switch cfg.Type {
	case config.SQLite:
		cfg.ReadOnly = true
		if strings.HasPrefix(cfg.FilePath, "file:") && strings.ContainsAny(strings.TrimSuffix(cfg.FilePath, "?mode=ro"), "?#") {
			return config.ConnectionConfig{}, fmt.Errorf("use --sqlite with a file path instead of a SQLite URI with options")
		}
	case config.PostgreSQL, config.MySQL:
		// readsql.Query requires an engine-enforced read-only transaction.
	case config.CloudflareD1, config.Turso:
		if cfg.Type == config.Turso && strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Host)), "file:") {
			return config.ConnectionConfig{}, fmt.Errorf("use --sqlite with an existing local file")
		}
		if !cfg.ReadOnly {
			return config.ConnectionConfig{}, fmt.Errorf("use read-only credentials and mark the profile read-only")
		}
	default:
		return config.ConnectionConfig{}, fmt.Errorf("unsupported query profile; use SQLite, PostgreSQL, MySQL, Turso or D1")
	}
	return cfg, nil
}

func queryDatabaseError(ctx context.Context, cfg config.ConnectionConfig, action string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A remote driver can include a credential-bearing endpoint in errors.
	// Include the server error code without echoing SQL, endpoints or tokens.
	if cfg.Type != config.SQLite {
		var pg *pq.Error
		var my *mysql.MySQLError
		switch {
		case errors.As(err, &pg):
			return fmt.Errorf("%s failed (PostgreSQL %s: %s)", action, pg.Code, pg.Code.Name())
		case errors.As(err, &my):
			return fmt.Errorf("%s failed (MySQL error %d)", action, my.Number)
		}
		return fmt.Errorf("%s failed; check the profile, SQL and read permissions", action)
	}
	return fmt.Errorf("%s failed: %w", action, err)
}

// Assemble one bounded document before emitting anything. Do not rewrite
// arbitrary SQL to add LIMIT; one row of lookahead distinguishes an exact fit.
func queryJSON(ctx context.Context, cfg config.ConnectionConfig, rows *sql.Rows, limit int) ([]byte, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, queryDatabaseError(ctx, cfg, "read columns", err)
	}
	if len(columns) > 128 || len(columns) == 0 {
		return nil, fmt.Errorf("select between 1 and 128 columns")
	}
	columns = database.UniqueColumnNames(columns)
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, queryDatabaseError(ctx, cfg, "read types", err)
	}
	// Encode labels once. Build in SELECT order and check the byte budget
	// per cell: escaping a single wide row can otherwise cost tens of MiB.
	labels := make([][]byte, len(columns))
	data := []byte(`{"columns":[`)
	tooLarge := fmt.Errorf("JSON exceeds 2 MiB; select fewer rows or columns")
	for i, name := range columns {
		if len(name) > queryCellBytes || !utf8.ValidString(name) {
			return nil, fmt.Errorf("use valid UTF-8 aliases up to 64 KiB")
		}
		labels[i], _ = json.Marshal(name)
		if len(data)+len(labels[i])+1 > queryOutputBytes {
			return nil, tooLarge
		}
		if i > 0 {
			data = append(data, ',')
		}
		data = append(data, labels[i]...)
	}
	data = append(data, `],"rows":[`...)
	values, pointers := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	count, truncated := 0, false
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if count == limit {
			truncated = true
			break
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, queryDatabaseError(ctx, cfg, "scan", err)
		}
		if count != 0 {
			data = append(data, ',')
		}
		data = append(data, '{')
		for i, label := range labels {
			value, err := queryValue(cfg.Type, types[i].DatabaseTypeName(), values[i])
			if err != nil {
				return nil, fmt.Errorf("row %d, column %d: %w", count+1, i+1, err)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, fmt.Errorf("row %d, column %d cannot be represented in JSON", count+1, i+1)
			}
			if len(data)+len(label)+len(encoded)+2 > queryOutputBytes {
				return nil, tooLarge
			}
			if i > 0 {
				data = append(data, ',')
			}
			data = append(data, label...)
			data = append(data, ':')
			data = append(data, encoded...)
		}
		data = append(data, '}')
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, queryDatabaseError(ctx, cfg, "read rows", err)
	}
	data = fmt.Appendf(data, "],\"row_count\":%d,\"truncated\":%t}\n", count, truncated)
	if len(data) > queryOutputBytes {
		return nil, tooLarge
	}
	return data, nil
}

func queryValue(engine config.DBType, typ string, value any) (any, error) {
	const d1Precision = "D1 may have rounded this number; CAST it AS TEXT in SQL"
	switch v := value.(type) {
	case nil, bool, float32: // MySQL FLOAT is delivered as a float32.
	case time.Time:
		// Distinguish a parsed timestamp from the original database text.
		return map[string]time.Time{"time": v}, nil
	case float64:
		if engine == config.CloudflareD1 && math.Abs(v) >= 1<<53 {
			return nil, errors.New(d1Precision)
		}
	case int64:
		if v <= -(1<<53) || v >= 1<<53 {
			if engine == config.CloudflareD1 {
				return nil, errors.New(d1Precision)
			}
			return map[string]string{"integer": strconv.FormatInt(v, 10)}, nil
		}
	case uint64:
		if v >= 1<<53 {
			return map[string]string{"integer": strconv.FormatUint(v, 10)}, nil
		}
	case []byte:
		if len(v) > queryCellBytes {
			return nil, fmt.Errorf("cell exceeds 64 KiB")
		}
		// The MySQL text protocol returns unsigned values above MaxInt64
		// as decimal bytes. Preserve the same integer tag across protocols.
		if engine == config.MySQL && typ == "UNSIGNED BIGINT" {
			n, err := strconv.ParseUint(string(v), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid unsigned integer")
			}
			return queryValue(engine, typ, n)
		}
		// lib/pq returns BIT as ASCII digits; the MySQL driver packs bits.
		if engine == config.PostgreSQL && typ == "BIT" {
			return queryValue(engine, typ, string(v))
		}
		if engine.IsSQLiteFamily() || !database.BytesAreText(typ) {
			return map[string]string{"base64": base64.StdEncoding.EncodeToString(v)}, nil
		}
		return queryValue(engine, typ, string(v))
	case string:
		if len(v) > queryCellBytes {
			return nil, fmt.Errorf("cell exceeds 64 KiB")
		}
		if !utf8.ValidString(v) {
			return map[string]string{"text_base64": base64.StdEncoding.EncodeToString([]byte(v))}, nil
		}
	default:
		return nil, fmt.Errorf("unsupported driver value; CAST it AS TEXT in SQL")
	}
	return value, nil
}
