package mcpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"github.com/shreyam1008/dbterm/internal/readsql"
	_ "modernc.org/sqlite"
)

func TestSQLiteInspectionQueryAndFollow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent-test.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`PRAGMA foreign_keys=ON;
CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE visits (id INTEGER PRIMARY KEY, person_id INTEGER NOT NULL, note TEXT, FOREIGN KEY(person_id) REFERENCES people);
INSERT INTO people(id,name) VALUES (1,'Shreyam');
INSERT INTO visits(id,person_id,note) VALUES (10,1,'first'),(11,1,'second');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	cfg := config.ConnectionConfig{ID: "local", Name: "Local", Type: config.SQLite, FilePath: path, ReadOnly: true, Active: true}
	var audit bytes.Buffer
	service := newService(Options{
		ConnectionScope: "active", AuditWriter: &audit,
		StoreLoader: func() (*config.Store, error) { return &config.Store{Connections: []config.ConnectionConfig{cfg}}, nil },
	})

	metadata, err := service.inspectTable(context.Background(), inspectTableInput{Table: "visits"})
	if err != nil {
		t.Fatal(err)
	}
	if len(metadata.Columns) != 3 || len(metadata.ForeignKeys) != 1 {
		t.Fatalf("metadata = %#v", metadata)
	}

	query, err := service.queryReadOnly(context.Background(), readQueryInput{SQL: "SELECT id, name FROM people", MaxRows: 5})
	if err != nil {
		t.Fatal(err)
	}
	if query.RowCount != 1 || query.Rows[0]["name"] != "Shreyam" {
		t.Fatalf("query = %#v", query)
	}
	duplicates, err := service.queryReadOnly(context.Background(), readQueryInput{SQL: `SELECT 11 AS id, 22 AS id, 33 AS id_2, 44 AS id`})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"id", "id_3", "id_2", "id_4"}; !slices.Equal(duplicates.Columns, want) {
		t.Fatalf("duplicate result keys = %q, want %q", duplicates.Columns, want)
	}
	for i, key := range duplicates.Columns {
		if got := duplicates.Rows[0][key]; got != int64(11*(i+1)) {
			t.Errorf("result key %q has value %v", key, got)
		}
	}
	explanation, err := service.explainQuery(context.Background(), explainQueryInput{SQL: "SELECT name FROM people WHERE id = 1;\n"})
	if err != nil || !explanation.Valid || !slices.Contains(explanation.Plan.Columns, "detail") {
		t.Fatalf("expected SQLite query plan, got %#v, %v", explanation, err)
	}

	followed, err := service.followRecord(context.Background(), followRecordInput{Table: "people", Key: map[string]any{"id": 1}, RowsPerLink: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(followed.Related) != 1 || followed.Related[0].Direction != "incoming" || len(followed.Related[0].Rows) != 2 {
		t.Fatalf("followed = %#v", followed)
	}
	short, err := service.followRecord(t.Context(), followRecordInput{Table: "people", Key: map[string]any{"id": 1}, RowsPerLink: 1})
	if err != nil || len(short.Related) != 1 || len(short.Related[0].Rows) != 1 || !short.Related[0].Truncated || !short.Truncated {
		t.Fatalf("expected one partial link: %+v, %v", short, err)
	}
	if _, err := service.followRecord(t.Context(), followRecordInput{Table: "visits", Key: map[string]any{"person_id": 1}}); err == nil {
		t.Fatal("ambiguous source key was accepted")
	}
	if !bytes.Contains(audit.Bytes(), []byte(`"tool":"query_read_only"`)) {
		t.Fatalf("missing query audit: %s", audit.String())
	}
}

func TestFollowUsesDatabaseKeysInsteadOfDisplayValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA foreign_keys=ON;
		CREATE TABLE parents(id INTEGER UNIQUE, code BLOB, name TEXT COLLATE NOCASE, stamp DATETIME,
			PRIMARY KEY(code, name, stamp));
		CREATE TABLE children(id INTEGER PRIMARY KEY, ref BLOB, name TEXT, stamp DATETIME,
			FOREIGN KEY(REF, name, stamp) REFERENCES PARENTS);
		INSERT INTO parents VALUES
			(1,x'3031','AbC','2026-01-02 03:04:05.000'),
			(2,'01','AbC','2026-01-02 03:04:05.000'),
			(3,x'3031',printf('%05000d', 1),'2026-01-02 03:04:05.000'),
			(4,x'3031',printf('%05000d', 2),'2026-01-02 03:04:05.000');
		INSERT INTO children SELECT 10+id, code, lower(name), stamp FROM parents;
		INSERT INTO children VALUES(15,x'3031',NULL,'2026-01-02 03:04:05.000');
		CREATE TABLE codes(id INTEGER PRIMARY KEY, k TEXT UNIQUE);
		CREATE TABLE mixed(id INTEGER PRIMARY KEY, k BLOB REFERENCES codes(K));
		INSERT INTO codes VALUES(6,'123');
		INSERT INTO mixed VALUES(16,123);
		CREATE TABLE large_ids(id INTEGER PRIMARY KEY, label TEXT);
		INSERT INTO large_ids VALUES(9007199254740992,'even'),(9007199254740993,'odd');`); err != nil {
		t.Fatal(err)
	}
	cfg := config.ConnectionConfig{ID: "local", Type: config.SQLite, FilePath: path, ReadOnly: true}
	s := newService(Options{
		ConnectionScope: "local", AuditWriter: io.Discard,
		StoreLoader: func() (*config.Store, error) { return &config.Store{Connections: []config.ConnectionConfig{cfg}}, nil },
	})
	for _, tc := range []struct {
		table string
		id    int64
		want  int64
	}{
		{"main.parents", 1, 11}, {"children", 11, 1},
		{"parents", 2, 12}, {"children", 12, 2},
		{"parents", 3, 13}, {"children", 14, 4},
		{"children", 15, 0}, {"codes", 6, 16}, {"mixed", 16, 6},
	} {
		got, err := s.followRecord(t.Context(), followRecordInput{Table: tc.table, Key: map[string]any{"id": tc.id}})
		if err != nil {
			t.Fatalf("%s %d: %v", tc.table, tc.id, err)
		}
		if tc.want == 0 && len(got.Related) == 0 {
			continue
		}
		if len(got.Related) != 1 || len(got.Related[0].Rows) != 1 || got.Related[0].Rows[0]["id"] != tc.want {
			t.Errorf("%s %d: expected only %d, got %.200v", tc.table, tc.id, tc.want, got.Related)
		}
	}
	var input followRecordInput
	if err := json.Unmarshal([]byte(`{"table":"large_ids","key":{"id":9007199254740993}}`), &input); err != nil {
		t.Fatal(err)
	}
	if _, err := s.followRecord(t.Context(), input); err == nil {
		t.Fatal("a rounded numeric input selected the neighboring record")
	}
	input.Key["id"] = "9007199254740993"
	if got, err := s.followRecord(t.Context(), input); err != nil || got.Source["label"] != "odd" {
		t.Fatalf("exact decimal key: %+v, %v", got, err)
	}
}

func TestReadOnlyQueryerDoesNotFallBackAfterTransactionFailure(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, engine := range []config.DBType{config.PostgreSQL, config.MySQL, config.SQLite} {
		cfg := config.ConnectionConfig{Type: engine, ID: "test", ReadOnly: true}
		if q, _, err := readsql.Begin(context.Background(), db, cfg); q != nil || err == nil {
			t.Errorf("%s went around transaction failure: %T, %v", engine, q, err)
		}
	}
	for _, engine := range []config.DBType{config.Turso, config.CloudflareD1} {
		cfg := config.ConnectionConfig{Type: engine, ID: "test"}
		if q, _, err := readsql.Begin(context.Background(), db, cfg); q != nil || err == nil {
			t.Errorf("%s ran without profile opt-in", engine)
		}
		cfg.ReadOnly = true
		if q, done, err := readsql.Begin(context.Background(), db, cfg); q != db || err != nil {
			t.Errorf("%s refused an opted-in remote profile: %T, %v", engine, q, err)
		} else {
			done()
		}
	}
}

func TestMCPConnectHonorsRequestContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := newService(Options{Connector: func(ctx context.Context, _ *config.ConnectionConfig) (*sql.DB, error) {
		return nil, ctx.Err()
	}})
	db, _, _, err := service.connect(ctx, config.ConnectionConfig{ID: "test", Type: config.PostgreSQL})
	if db != nil || err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Fatalf("connection ignored cancellation: %v, %v", db, err)
	}
}

func TestSQLiteDriverReadOnlyTransactionBlocksWrites(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "readonly.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE guarded(id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	service := newService(Options{AuditWriter: &bytes.Buffer{}})
	readonlyDB, queryCtx, closeFn, err := service.connect(context.Background(), config.ConnectionConfig{ID: "sqlite", Type: config.SQLite, FilePath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	tx, err := readonlyDB.BeginTx(queryCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO guarded(id) VALUES (1)`); err == nil {
		t.Fatal("MCP SQLite connection accepted a write")
	}
}

func TestSQLiteReadOnlyDSNUsesPortableFileURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "folder with spaces", "db.sqlite3")
	dsn, err := database.SQLiteReadOnlyDSN(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "file" || parsed.Query().Get("mode") != "ro" {
		t.Fatalf("sqliteReadOnlyDSN() = %q", dsn)
	}
	if strings.Contains(parsed.Path, `\`) {
		t.Fatalf("SQLite file URL contains Windows separators: %q", dsn)
	}
}

func TestListConnectionsNeverReturnsSecrets(t *testing.T) {
	t.Parallel()
	secret := "do-not-return-password"
	token := "do-not-return-token"
	service := newService(Options{
		ConnectionScope: "all", AuditWriter: &bytes.Buffer{},
		StoreLoader: func() (*config.Store, error) {
			return &config.Store{Connections: []config.ConnectionConfig{{
				ID: "one", Name: "prod", Type: config.PostgreSQL, Host: "db.example", Port: "5432",
				User: "agent", Password: secret, AuthToken: token,
			}}}, nil
		},
	})
	result, err := service.listConnections()
	if err != nil {
		t.Fatal(err)
	}
	text := result.Connections[0].Endpoint + result.Connections[0].Name + result.Connections[0].Database
	if bytes.Contains([]byte(text), []byte(secret)) || bytes.Contains([]byte(text), []byte(token)) {
		t.Fatalf("secret leaked in %#v", result)
	}
	if result.Connections[0].Endpoint != "db.example:5432" {
		t.Fatalf("unexpected summary: %#v", result)
	}
}

func TestListConnectionsSanitizesURLCredentials(t *testing.T) {
	t.Parallel()
	service := newService(Options{
		ConnectionScope: "all", AuditWriter: &bytes.Buffer{},
		StoreLoader: func() (*config.Store, error) {
			return &config.Store{Connections: []config.ConnectionConfig{{
				ID: "remote", Name: "remote", Type: config.Turso,
				Host: "libsql://user:password@db.example/private?authToken=secret#fragment",
			}}}, nil
		},
	})
	result, err := service.listConnections()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := result.Connections[0].Endpoint
	if endpoint != "libsql://db.example" || strings.Contains(endpoint, "password") || strings.Contains(endpoint, "secret") {
		t.Fatalf("unsafe endpoint %q", endpoint)
	}
}

func TestCollectRowsEnforcesTotalOutputBudget(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE large_rows(value TEXT); INSERT INTO large_rows VALUES (printf('%0500d', 1)), (printf('%0500d', 2));`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT value FROM large_rows`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := collectRows(rows, 10, limits{maxColumns: 10, maxCellBytes: 4096, maxOutputBytes: 200})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || len(result.Rows) != 0 {
		t.Fatalf("budget was not enforced: %#v", result)
	}
}

func TestBoundedRelationshipEnforcesAggregateBudget(t *testing.T) {
	t.Parallel()
	used := 0
	relation, ok := boundedRelationship(relatedRows{Direction: "incoming", Constraint: "fk", Table: "child", Rows: []map[string]any{{"value": strings.Repeat("x", 200)}}}, &used, 100)
	if !ok || !relation.Truncated || len(relation.Rows) != 0 {
		t.Fatalf("relation = %#v ok=%t used=%d", relation, ok, used)
	}
}

func TestMetadataOutputsEnforceAggregateBudget(t *testing.T) {
	t.Parallel()
	databaseOutput := boundInspectDatabaseOutput(inspectDatabaseOutput{
		Schemas: []string{strings.Repeat("s", 400)},
		Tables:  []string{strings.Repeat("t", 400)},
	}, 256)
	if !databaseOutput.Truncated || encodedSize(databaseOutput) > 256 {
		t.Fatalf("database metadata was not bounded: %#v", databaseOutput)
	}

	tableOutput := boundInspectTableOutput(inspectTableOutput{
		Table:       "people",
		Columns:     []columnInfo{{Name: strings.Repeat("c", 400)}},
		ForeignKeys: []foreignKeyInfo{{Name: strings.Repeat("f", 400)}},
	}, 256)
	if !tableOutput.Truncated || encodedSize(tableOutput) > 256 {
		t.Fatalf("table metadata was not bounded: %#v", tableOutput)
	}
}

func TestSameTablePreservesSchemaIdentity(t *testing.T) {
	t.Parallel()
	postgres := config.ConnectionConfig{Type: config.PostgreSQL}
	if !sameTable(postgres, "public.people", "people") {
		t.Fatal("unqualified PostgreSQL table should resolve to public")
	}
	if sameTable(postgres, "other.people", "people") {
		t.Fatal("different PostgreSQL schemas must not be treated as the same table")
	}
	if sameTable(postgres, "public.People", "people") {
		t.Fatal("quoted PostgreSQL table names are case sensitive")
	}

	mysql := config.ConnectionConfig{Type: config.MySQL, Database: "app"}
	if !sameTable(mysql, "app.people", "people") {
		t.Fatal("unqualified MySQL table should resolve to the saved database")
	}
	if sameTable(mysql, "archive.people", "people") {
		t.Fatal("different MySQL schemas must not be treated as the same table")
	}
}

func TestToolDiscoveryHidesProfileWriterByDefault(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		allow      bool
		wantWriter bool
	}{
		{name: "default", allow: false, wantWriter: false},
		{name: "explicit", allow: true, wantWriter: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			clientTransport, serverTransport := mcp.NewInMemoryTransports()
			server := New(Options{AllowProfileWrites: test.allow, AuditWriter: &bytes.Buffer{}})
			serverSession, err := server.Connect(ctx, serverTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer serverSession.Close()
			client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			clientSession, err := client.Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer clientSession.Close()
			listed, err := clientSession.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			foundWriter := false
			for _, tool := range listed.Tools {
				if tool.Name == "save_connection_profile" {
					foundWriter = true
					if tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
						t.Fatalf("profile replacement tool must be marked destructive: %#v", tool.Annotations)
					}
					if tool.Annotations.IdempotentHint {
						t.Fatalf("profile create without an ID is not idempotent: %#v", tool.Annotations)
					}
				}
			}
			if foundWriter != test.wantWriter {
				t.Fatalf("writer present = %t, want %t", foundWriter, test.wantWriter)
			}
		})
	}
}

func TestNormalizeRunErrorTreatsClientCloseAsClean(t *testing.T) {
	t.Parallel()
	for _, err := range []error{nil, io.EOF, fmt.Errorf("server is closing: %w", io.EOF), errors.New("server is closing: EOF"), context.Canceled} {
		if got := normalizeRunError(err); got != nil {
			t.Fatalf("normalizeRunError(%v) = %v", err, got)
		}
	}
	want := errors.New("transport failed")
	if got := normalizeRunError(want); !errors.Is(got, want) {
		t.Fatalf("unexpected non-close normalization: %v", got)
	}
}

func TestSaveProfileDefaultsReadOnlyAndNeverEchoesSecrets(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	store := &config.Store{}
	service := newService(Options{
		AllowProfileWrites: true, ConnectionScope: "all", AuditWriter: &bytes.Buffer{},
		StoreLoader: func() (*config.Store, error) { return store, nil },
		Connector: func(context.Context, *config.ConnectionConfig) (*sql.DB, error) {
			return sql.Open("sqlite", ":memory:")
		},
	})
	output, err := service.saveProfile(context.Background(), saveProfileInput{
		Name: "agent-created", Type: config.SQLite, FilePath: filepath.Join(t.TempDir(), "db.sqlite"),
		Password: "password-secret", AuthToken: "token-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !output.Created || !output.Connection.ReadOnly || len(store.Connections) != 1 {
		t.Fatalf("output=%#v store=%#v", output, store.Connections)
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("password-secret")) || bytes.Contains(encoded, []byte("token-secret")) {
		t.Fatalf("secret leaked: %s", encoded)
	}
	if store.Connections[0].Password != "" || store.Connections[0].AuthToken != "" {
		t.Fatalf("irrelevant secrets were persisted: %#v", store.Connections[0])
	}
}

func TestSaveSQLiteProfileDoesNotCreateMissingDatabase(t *testing.T) {
	for _, readOnly := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), "missing.sqlite")
		store := &config.Store{}
		service := newService(Options{
			AllowProfileWrites: true, ConnectionScope: "all", AuditWriter: io.Discard,
			StoreLoader: func() (*config.Store, error) { return store, nil },
		})
		_, err := service.saveProfile(t.Context(), saveProfileInput{
			Name: "missing", Type: config.SQLite, FilePath: path, ReadOnly: &readOnly,
		})
		if _, statErr := os.Stat(path); err == nil || !os.IsNotExist(statErr) || len(store.Connections) != 0 {
			t.Fatalf("validating profile (guard=%t): err=%v stat=%v profiles=%d", readOnly, err, statErr, len(store.Connections))
		}
	}
}

func TestSaveD1ProfileDefaultsReadOnlyAndKeepsTokenWriteOnly(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	store := &config.Store{}
	service := newService(Options{
		AllowProfileWrites: true, ConnectionScope: "all", AuditWriter: &bytes.Buffer{},
		StoreLoader: func() (*config.Store, error) { return store, nil },
		Connector: func(context.Context, *config.ConnectionConfig) (*sql.DB, error) {
			return sql.Open("sqlite", ":memory:")
		},
	})
	token := "d1-write-only-token"
	output, err := service.saveProfile(context.Background(), saveProfileInput{
		Name: "agent-d1", Type: config.CloudflareD1,
		AccountID: "account-id", DatabaseID: "database-id", AuthToken: token,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !output.Created || !output.Connection.ReadOnly || len(store.Connections) != 1 || !store.Connections[0].ReadOnly {
		t.Fatalf("output=%#v store=%#v", output, store.Connections)
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte(token)) {
		t.Fatalf("D1 token leaked in MCP output: %s", encoded)
	}
}
