package database

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestD1LargeValuesUnderSQLiteLengthLimit(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, 2_000_000); err != nil {
		t.Fatal(err)
	}
	// A single extra byte can put hex(value) plus its tag over D1's
	// per-value limit. Neither a lossy JSON string nor a second SELECT is
	// an adequate substitute for the bytes in this row.
	query := `SELECT ` + SQLiteValueSQL(config.CloudflareD1, "s", "v") + ` FROM (SELECT %s AS v) AS s`
	for _, tc := range []struct {
		name, expr, tail string
		size             int
		blob             bool
	}{
		{"below", "CAST(? AS TEXT)", "\xff", 999_999, false},
		{"boundary", "CAST(? AS TEXT)", "\xfe", 1_000_000, false},
		{"multiline", "CAST(? AS TEXT)", "\n", 1_100_001, false},
		{"unicode", "CAST(? AS TEXT)", "नेपाल", 1_999_970, false},
		{"malformed", "CAST(? AS TEXT)", "\x00\xff", 1_999_971, false},
		{"binary", "?", "\x00\xff", 1_999_971, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := bytes.Repeat([]byte{'t'}, tc.size)
			copy(want[len(want)-len(tc.tail):], tc.tail)
			if strings.Contains(tc.tail, "\x00") {
				// Split at an odd byte count and include a NUL at the join.
				want[len(want)/2] = 0
			}
			var raw any
			if err := conn.QueryRowContext(t.Context(), strings.Replace(query, "%s", tc.expr, 1), want).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			got := []any{raw}
			if err := DecodeRemoteSQLiteValues(config.CloudflareD1, got); err != nil {
				t.Fatal(err)
			}
			if tc.blob {
				if b, ok := got[0].([]byte); !ok || !bytes.Equal(b, want) {
					t.Fatalf("lost %d-byte BLOB, got %T", len(want), got[0])
				}
			} else if got[0] != string(want) {
				t.Fatalf("lost %d-byte TEXT, got %T", len(want), got[0])
			}
			param, args := AppendRemoteSQLiteParameter([]any{want}, config.CloudflareD1, got[0])
			var matches bool
			if err := conn.QueryRowContext(t.Context(), "SELECT "+tc.expr+" = "+param, args...).Scan(&matches); err != nil || !matches {
				t.Fatalf("could not match the original key: %t %v", matches, err)
			}
		})
	}
}

func TestD1ProjectionSurvivesJSONNumbers(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Mimic cfd1 decoding raw rows into []any. Directly scanning SQLite
	// would hide the loss of int64 values to float64 at this boundary.
	query := `WITH "p.q"("k""1") AS (VALUES (-9223372036854775808),(9223372036854775807),
		(9007199254740992),(9007199254740993),(42),(42.0),(1.0000000000000002),
		(NULL),(''),('i123'),('t'),('नेपाल'||char(0)||'x'),(CAST(X'80' AS TEXT)),
		(CAST(X'61FF' AS TEXT)),(1e999),(-1e999),('+'),('x61'),('z'),(0.0),(-0.0)) SELECT ` +
		SQLiteValueSQL(config.CloudflareD1, "p.q", `k"1`) + ` FROM "p.q"`
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var raw []any
	for rows.Next() {
		var v any
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		if n, ok := v.(float64); ok && n == 0 {
			// The D1 binding serializes a numeric -0 as JSON 0.
			v = float64(0)
		}
		raw = append(raw, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var got []any
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	want := []any{int64(math.MinInt64), int64(math.MaxInt64), int64(9007199254740992), int64(9007199254740993),
		int64(42), 42.0, math.Nextafter(1, 2), nil, "", "i123", "t", "नेपाल\x00x",
		"\x80", "a\xff", math.Inf(1), math.Inf(-1), "+", "x61", "z", 0.0, math.Copysign(0, -1)}
	if err := DecodeRemoteSQLiteValues(config.CloudflareD1, got); err != nil || !slices.Equal(got, want) {
		t.Fatalf("decoded %#v; want %#v (%v)", got, want, err)
	}
	if math.Signbit(got[len(got)-2].(float64)) || !math.Signbit(got[len(got)-1].(float64)) {
		t.Fatalf("lost the sign of REAL zero: %v", got[len(got)-2:])
	}
	for _, bad := range []any{"i9223372036854775808", "i-9223372036854775809", "xAB0", "xGG", "b0", "bgg", []byte{}, []byte("unknown"), "untagged", "", true, int64(23)} {
		if err := DecodeRemoteSQLiteValues(config.CloudflareD1, []any{nil, bad}); err == nil || !strings.Contains(err.Error(), "column 2") {
			t.Fatalf("expected a projection error at column 2 for %#v: %v", bad, err)
		}
	}
}

func TestSQLiteTableDiscoveryKeepsUserNamesBeginningWithSQLite(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE sqliteledger(id INTEGER PRIMARY KEY AUTOINCREMENT); CREATE TABLE normal(id INTEGER);`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(ListTablesQuery(config.SQLite))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "normal,sqliteledger" {
		t.Fatalf("discovered tables = %q, want normal,sqliteledger without sqlite_sequence", got)
	}
}

func TestCheckpointJournalNamespaceIsExact(t *testing.T) {
	for _, test := range []struct {
		engine config.DBType
		name   string
		owned  bool
	}{
		{config.SQLite, "__dbterm_cp_0123456789abcdef01234567", true},
		{config.Turso, "__dbterm_cp_0123456789abcdef01234567", true},
		{config.MySQL, "_dbterm_cp_0123456789abcdef01234567_events", true},
		{config.PostgreSQL, "dbterm_cp_0123456789abcdef01234567.events", true},
		{config.SQLite, "__dbterm_cp_user_data", false},
		{config.SQLite, "__dbterm_cp_0123456789abcdef01234567_archive", false},
		{config.MySQL, "_dbterm_cp_0123456789abcdef01234567_data", false},
		{config.PostgreSQL, "public.dbterm_cp_0123456789abcdef01234567", false},
		{config.PostgreSQL, "dbterm_cp_user.events", false},
	} {
		if got := IsCheckpointJournalTable(test.engine, test.name); got != test.owned {
			t.Errorf("journal namespace %s/%q = %v, want %v", test.engine, test.name, got, test.owned)
		}
	}
}

func TestMySQLMetadataQueriesStayInCurrentDatabase(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		namespace string
	}{
		{name: "tables", query: ListTablesQuery(config.MySQL), namespace: "table_schema"},
		{name: "views", query: ListObjectsQuery(config.MySQL, ObjViews), namespace: "table_schema"},
		{name: "functions", query: ListObjectsQuery(config.MySQL, ObjFunctions), namespace: "routine_schema"},
		{name: "triggers", query: ListObjectsQuery(config.MySQL, ObjTriggers), namespace: "trigger_schema"},
		{name: "procedures", query: ListObjectsQuery(config.MySQL, ObjStoredProcedures), namespace: "routine_schema"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := strings.ToLower(tt.query)
			want := tt.namespace + " = database()"
			if !strings.Contains(query, want) {
				t.Fatalf("query does not scope to the connected database with %q:\n%s", want, tt.query)
			}
			if strings.Contains(query, " not in ") {
				t.Fatalf("query still enumerates other non-system databases:\n%s", tt.query)
			}
		})
	}
}

func TestMySQLMetadataQueriesReturnUnqualifiedNames(t *testing.T) {
	queries := map[string]string{
		"tables":     ListTablesQuery(config.MySQL),
		"views":      ListObjectsQuery(config.MySQL, ObjViews),
		"functions":  ListObjectsQuery(config.MySQL, ObjFunctions),
		"triggers":   ListObjectsQuery(config.MySQL, ObjTriggers),
		"procedures": ListObjectsQuery(config.MySQL, ObjStoredProcedures),
	}

	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			if strings.Contains(strings.ToLower(query), "concat(") {
				t.Fatalf("query still prefixes the object with its database:\n%s", query)
			}
		})
	}
}

func TestMySQLDatabaseDiscoveryHidesSystemSchemas(t *testing.T) {
	query := strings.ToLower(ListDatabasesQuery(config.MySQL))
	if !strings.Contains(query, "from information_schema.schemata") {
		t.Fatalf("discovery query does not read visible schemas:\n%s", query)
	}
	for _, systemSchema := range []string{"information_schema", "mysql", "performance_schema", "sys"} {
		if !strings.Contains(query, "'"+systemSchema+"'") {
			t.Fatalf("discovery query does not exclude %q:\n%s", systemSchema, query)
		}
	}
}

func TestPostgreSQLDatabaseDiscoveryRequiresConnectPrivilege(t *testing.T) {
	query := strings.ToLower(ListDatabasesQuery(config.PostgreSQL))
	if !strings.Contains(query, "has_database_privilege(datname, 'connect')") {
		t.Fatalf("discovery query does not filter inaccessible databases:\n%s", query)
	}
}
