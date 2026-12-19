package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestQueryCLIReadOnlyPreview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DBTERM_CONFIG_DIR", dir)
	path := filepath.Join(dir, "sales.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE sales (id INTEGER PRIMARY KEY, placed DATETIME);
		INSERT INTO sales VALUES(1,'2026-01-02 03:04:05.000'),(2,NULL)`); err != nil {
		t.Fatal(err)
	}
	profiles, _ := json.Marshal([]config.ConnectionConfig{{ID: "shop", FilePath: path, Type: config.SQLite}})
	if err := os.WriteFile(filepath.Join(dir, "connections.json"), profiles, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	query := `SELECT 1 AS a, 2 AS a, 3 AS a_2, 9223372036854775807 AS n,
		x'4142' AS raw, x'' AS empty_blob, cast(x'ff' AS TEXT) AS bad,
		NULL AS missing, '' AS blank, +placed AS exact, placed FROM sales ORDER BY id`
	if err := runQueryCommand([]string{"--connection", "shop", "--limit", "1"}, strings.NewReader(query), &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Columns   []string
		Rows      []map[string]json.RawMessage
		Truncated bool
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || !got.Truncated || len(got.Rows) != 1 ||
		!slices.Equal(got.Columns, []string{"a", "a_3", "a_2", "n", "raw", "empty_blob", "bad", "missing", "blank", "exact", "placed"}) {
		t.Fatalf("preview %s: %v", out.String(), err)
	}
	for name, want := range map[string]string{
		"a": "1", "a_3": "2", "a_2": "3", "n": `{"integer":"9223372036854775807"}`,
		"raw": `{"base64":"QUI="}`, "empty_blob": `{"base64":""}`, "bad": `{"text_base64":"/w=="}`,
		"missing": "null", "blank": `""`, "exact": `"2026-01-02 03:04:05.000"`,
		"placed": `{"time":"2026-01-02T03:04:05Z"}`,
	} {
		if string(got.Rows[0][name]) != want {
			t.Errorf("%s = %s, want %s", name, got.Rows[0][name], want)
		}
	}
	out.Reset()
	if err := runQueryCommand([]string{"--sqlite", path, "--limit", "2", "SELECT id FROM sales ORDER BY id"}, nil, &out); err != nil ||
		out.String() != "{\"columns\":[\"id\"],\"rows\":[{\"id\":1},{\"id\":2}],\"row_count\":2,\"truncated\":false}\n" {
		t.Fatalf("exact page: %s, %v", out.String(), err)
	}
	missing := filepath.Join(dir, "missing.db")
	for _, args := range [][]string{
		{"--connection", "shop", "DELETE FROM sales"},
		{"--connection", "unknown", "SELECT 1"},
		{"--sqlite", missing, "SELECT 1"},
		{"--sqlite", path, "--connection", "shop", "SELECT 1"},
		{"--sqlite", path, "PRAGMA query_only=OFF"},
		{"--sqlite", path, "SELECT 1; SELECT 2"},
		{"--sqlite", path, "SELECT 1\x00; DELETE FROM sales"},
		{"--sqlite", path, "--limit", "201", "SELECT 1"},
		{"--sqlite", path, "--timeout", "0s", "SELECT 1"},
		{"--sqlite", path, "--timeout", "31s", "SELECT 1"},
		{"--sqlite", path, "SELECT 1 UNION ALL SELECT 1e999"},
		{"--sqlite", path, "SELECT 1 UNION ALL SELECT zeroblob(65537)"},
		{"--sqlite", path, "WITH RECURSIVE x(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM x WHERE i<40) SELECT zeroblob(60000) FROM x"},
		{"--sqlite", path},
	} {
		out.Reset()
		if err := runQueryCommand(args, strings.NewReader("SELECT 1"+strings.Repeat(" ", querySQLBytes)), &out); err == nil || out.Len() != 0 {
			t.Fatalf("accepted or partially printed %q: %v, %d bytes", args, err, out.Len())
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("created missing database")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sales").Scan(&count); err != nil || count != 2 {
		t.Fatalf("source count = %d, %v", count, err)
	}
}

func TestQueryCLIDeadlineDiscardsPreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deadline.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	// SELECT 1 alone can finish within one Windows clock tick. Return a
	// first row immediately, then let the driver check cancellation between
	// batches of work instead of blocking on a single large aggregate.
	const query = `WITH RECURSIVE numbers(n) AS (
		VALUES(1) UNION ALL SELECT n+1 FROM numbers WHERE n < 1000000
	) SELECT 1 AS n UNION ALL SELECT n FROM numbers WHERE n % 10000 = 0`
	// A short preview proves the same SQL can produce a row and a lookahead
	// even if both deadlines below expire while opening the database.
	var out bytes.Buffer
	if err := runQueryCommand([]string{"--sqlite", path, "--limit", "1", query}, nil, &out); err != nil ||
		out.String() != "{\"columns\":[\"n\"],\"rows\":[{\"n\":1}],\"row_count\":1,\"truncated\":true}\n" {
		t.Fatalf("preview before deadline checks: %s, %v", out.String(), err)
	}
	for _, timeout := range []string{"1ns", "10ms"} {
		out.Reset()
		err := runQueryCommand([]string{"--sqlite", path, "--timeout", timeout, query}, nil, &out)
		if !errors.Is(err, context.DeadlineExceeded) || out.Len() != 0 {
			t.Fatalf("timeout %s: got %v and %d output bytes, want deadline exceeded and no output", timeout, err, out.Len())
		}
	}
}

func TestQueryCLIRejectsUnsafeDriverValuesAndProfiles(t *testing.T) {
	for _, number := range []any{float64(1 << 53), int64(-1 << 53)} {
		if _, err := queryValue(config.CloudflareD1, "", number); err == nil {
			t.Fatal("accepted an ambiguous D1 number")
		}
	}
	if _, err := queryValue(config.SQLite, "", struct{}{}); err == nil {
		t.Fatal("silently serialized an unsupported driver value")
	}
	dir := t.TempDir()
	t.Setenv("DBTERM_CONFIG_DIR", dir)
	missing := filepath.Join(dir, "missing.db")
	profiles, _ := json.Marshal([]config.ConnectionConfig{
		{ID: "local", Type: config.Turso, ReadOnly: true, Host: "file://" + filepath.ToSlash(missing)},
		{ID: "d1", Type: config.CloudflareD1, AuthToken: "fixture-secret"},
		{ID: "turso", Type: config.Turso, ReadOnly: true, Host: "unknown://fixture-secret"},
	})
	if err := os.WriteFile(filepath.Join(dir, "connections.json"), profiles, 0600); err != nil {
		t.Fatal(err)
	}
	var list bytes.Buffer
	if err := listSavedConnections(&list); err != nil || strings.Contains(list.String(), "fixture-secret") ||
		strings.Contains(list.String(), missing) || !strings.Contains(list.String(), `"id":"d1"`) {
		t.Fatalf("unexpected connection listing: %s, %v", list.String(), err)
	}
	for _, id := range []string{"local", "d1", "turso"} {
		var out bytes.Buffer
		err := runQueryCommand([]string{"--connection", id, "SELECT 1"}, nil, &out)
		if err == nil || strings.Contains(err.Error(), "fixture-secret") || out.Len() != 0 {
			t.Fatalf("%s: invalid profile leaked output: %v, %s", id, err, out.String())
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("created a local libSQL file")
	}
}

func TestQueryTextProtocolNumbers(t *testing.T) {
	for _, tc := range []struct {
		engine config.DBType
		typ    string
		raw    any
		want   string
	}{
		{config.MySQL, "FLOAT", float32(1.2), "1.2"},
		{config.MySQL, "UNSIGNED BIGINT", []byte("18446744073709551615"), `{"integer":"18446744073709551615"}`},
		{config.MySQL, "DECIMAL", []byte("18446744073709551615.00"), `"18446744073709551615.00"`},
		{config.MySQL, "BIT", []byte{2}, `{"base64":"Ag=="}`},
		{config.PostgreSQL, "BIT", []byte("1010"), `"1010"`},
		{config.PostgreSQL, "VARBIT", []byte("1010"), `"1010"`},
	} {
		v, err := queryValue(tc.engine, tc.typ, tc.raw)
		data, encodeErr := json.Marshal(v)
		if err != nil || encodeErr != nil || string(data) != tc.want {
			t.Errorf("%s: got %s, want %s: %v %v", tc.typ, data, tc.want, err, encodeErr)
		}
	}
}
