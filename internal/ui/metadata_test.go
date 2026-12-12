package ui

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestSQLiteMetadataRendersLiteralNamesAndTypes(t *testing.T) {
	db := openRelationshipSQLite(t, `
CREATE TABLE "owners[green]" ("key[red]" INTEGER PRIMARY KEY);
CREATE TABLE "[blue]books" ("id[gray]" INTEGER PRIMARY KEY, "name[-]" TEXT NOT NULL DEFAULT '[green]',
  "owner[red]" INTEGER REFERENCES "owners[green]"("key[red]"));
CREATE INDEX "idx[yellow]" ON "[blue]books" ("name[-]");`)
	a := &App{
		db: db, dbType: config.SQLite, app: tview.NewApplication(), pages: tview.NewPages(),
		activeConn: &config.ConnectionConfig{Type: config.SQLite, FilePath: "sample[blue].db"},
	}
	const table = "[blue]books"
	source := a.metadataSource()
	a.db, a.dbType, a.activeConn.FilePath = nil, config.MySQL, "other.db"
	summary, err := source.buildSelectedTableMetadata(t.Context(), table)
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetScreen(screen).SetRoot(a.pages, true)
	t.Cleanup(screen.Fini)
	screen.SetSize(180, 36)
	a.showMetadataModal(table, summary)
	a.app.ForceDraw()
	visible := backupSimulationScreenText(screen)
	for _, want := range []string{
		"Structure: [blue]books", "File: sample[blue].db", "id[gray]  [INTEGER] pk#1",
		"name[-]  [TEXT] not null default='[green]'", "owner[red] -> owners[green](key[red])", "idx[yellow]",
	} {
		if !strings.Contains(visible, want) {
			t.Fatalf("missing literal %q in schema:\n%s", want, visible)
		}
	}
	if strings.Count(visible, table) != 2 {
		t.Fatalf("expected the literal table name in both title and body:\n%s", visible)
	}
}

func TestPostgresMetadataPairsColumnsWithinEachForeignKey(t *testing.T) {
	dsn := os.Getenv("DBTERM_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set DBTERM_TEST_POSTGRES_DSN to run PostgreSQL metadata integration tests")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // All temporary tables belong to this session.
	if _, err := db.Exec(`
CREATE TEMP TABLE "people[blue]" (id integer, tenant integer, PRIMARY KEY (tenant, id));
CREATE TEMP TABLE visits (org integer, "person[red]" integer,
  CONSTRAINT "same[green]" FOREIGN KEY (org, "person[red]") REFERENCES "people[blue]" (tenant, id));
CREATE TEMP TABLE unrelated (other integer, unit integer,
  CONSTRAINT "same[green]" FOREIGN KEY (other, unit) REFERENCES "people[blue]" (id, tenant));`); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.QueryRow(`SELECT nspname FROM pg_catalog.pg_namespace WHERE oid = pg_my_temp_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, dbType: config.PostgreSQL}
	summary, err := a.metadataSource().buildSelectedTableMetadata(t.Context(), schema+".visits")
	if err != nil {
		t.Fatal(err)
	}
	visible := tview.NewTextView().SetDynamicColors(true).SetText(summary).GetText(true)
	parent := schema + ".people[blue]"
	if strings.Count(visible, " -> ") != 2 ||
		!strings.Contains(visible, "same[green]: org -> "+parent+"(tenant)") ||
		!strings.Contains(visible, "same[green]: person[red] -> "+parent+"(id)") ||
		!strings.Contains(visible, "person[red]  [integer]") {
		t.Fatalf("incorrect PostgreSQL metadata:\n%s", visible)
	}
}
