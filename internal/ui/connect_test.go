package ui

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestConnectionActivationDropsPreviousResultState(t *testing.T) {
	a := &App{app: tview.NewApplication(), store: &config.Store{}}
	a.setupUI()
	oldDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = oldDB.Close() })
	newDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = newDB.Close() })
	a.db = oldDB
	a.results.SetCell(0, 0, tview.NewTableCell("OLD"))
	a.results.SetCell(1, 0, tview.NewTableCell("old result"))
	a.pageOffset, a.pageSize = 100, 50
	a.sortColumn, a.sortMode = 0, "server"
	a.profilerAnchorID = "old-report"
	a.profilerTableChanges = map[string]profiler.TableSummary{"items": {Name: "items", Updated: 1}}
	a.toggleExpandResults()

	cfg := &config.ConnectionConfig{Type: config.SQLite, Name: "New", FilePath: "new.db"}
	a.activateConnection(newDB, cfg)
	if a.db != newDB || oldDB.Ping() == nil {
		t.Fatal("the new connection did not replace and close the old one")
	}
	if a.results.GetRowCount() != 0 || a.results.GetColumnCount() != 0 ||
		a.tableExpanded || a.pageOffset != 0 || a.pageSize != 0 || a.sortMode != "" {
		t.Fatal("the prior result grid or navigation survived the connection switch")
	}
	if a.profilerAnchorID != "" || len(a.profilerTableChanges) != 0 {
		t.Fatal("the old connection's report could still highlight the new grid")
	}
	a.activateProfilerReport(profiler.Anchor{ID: "unrelated", ConnectionKey: "different"}, []profiler.TableSummary{{Name: "items"}})
	if a.profilerAnchorID != "" {
		t.Fatal("opening an unrelated saved report activated its highlights")
	}
}

func TestWorkspaceKeysRestoreVisiblePanelFocus(t *testing.T) {
	keymap, err := newActionKeymap(config.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{app: tview.NewApplication(), store: &config.Store{}, keymap: keymap}
	a.setupUI()
	a.setupKeyBindings()
	a.pages.ShowPage("main")
	a.app.SetRoot(a.pages, true)
	a.setFocusWithColor(a.queryInput)
	a.ShowAlert("Could not run query", "main")
	a.pages.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, 0), func(p tview.Primitive) { a.app.SetFocus(p) })
	if a.app.GetFocus() != a.queryInput || a.focusedPanel != a.queryInput {
		t.Fatal("dismissing the alert did not return to the editor")
	}

	for _, test := range []struct {
		key   *tcell.EventKey
		panel tview.Primitive
	}{
		{tcell.NewEventKey(tcell.KeyTab, 0, 0), a.tables},
		{tcell.NewEventKey(tcell.KeyBacktab, 0, 0), a.queryInput},
		{tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModAlt), a.queryInput},
		{tcell.NewEventKey(tcell.KeyEscape, 0, 0), a.results},
	} {
		a.toggleExpandResults()
		a.app.GetInputCapture()(test.key)
		if page, _ := a.pages.GetFrontPage(); a.tableExpanded || page != "main" ||
			a.app.GetFocus() != test.panel || a.focusedPanel != test.panel {
			t.Fatalf("%s did not restore the layout and focus", test.key.Name())
		}
	}
}

func TestReadOnlyConnectionLabelDoesNotPromiseWriteEnforcement(t *testing.T) {
	label := strings.ToLower(connLabelReadOnly)
	if !strings.Contains(label, "guard") || !strings.Contains(label, "not db-enforced") {
		t.Fatalf("read-only connection label must disclose its guard boundary: %q", connLabelReadOnly)
	}
	if strings.Contains(label, "block writes") {
		t.Fatalf("read-only connection label overpromises write enforcement: %q", connLabelReadOnly)
	}
}

func newConnectionTestForm(typeIndex int) *tview.Form {
	dbTypes := []string{"PostgreSQL", "MySQL", "SQLite", "Turso", "Cloudflare D1"}
	form := tview.NewForm()
	form.AddInputField(connLabelName, "test-conn", 30, nil, nil)
	form.AddDropDown(connLabelType, dbTypes, typeIndex, nil)
	form.AddCheckbox(connLabelReadOnly, false, nil)
	return form
}

func TestBuildConfigFromFormPostgreSQL(t *testing.T) {
	form := newConnectionTestForm(0)
	form.AddInputField(connLabelDSN, "", 72, nil, nil)
	form.AddInputField(connLabelHost, "pg.example.com", 30, nil, nil)
	form.AddInputField(connLabelPort, "", 10, nil, nil)
	form.AddInputField(connLabelUser, "alice", 30, nil, nil)
	form.AddPasswordField(connLabelPassword, "secret", 30, '*', nil)
	form.AddInputField(connLabelDatabase, "appdb", 30, nil, nil)
	form.AddInputField(connLabelSSLMode, "require", 18, nil, nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("buildConfigFromForm returned nil")
	}
	if cfg.Type != config.PostgreSQL || cfg.Host != "pg.example.com" || cfg.Port != "5432" || cfg.User != "alice" || cfg.Password != "secret" || cfg.Database != "appdb" || cfg.SSLMode != "require" {
		t.Fatalf("unexpected PostgreSQL config: %+v", cfg)
	}
}

func TestBuildConfigFromFormMySQL(t *testing.T) {
	form := newConnectionTestForm(1)
	form.AddInputField(connLabelDSN, "", 72, nil, nil)
	form.AddInputField(connLabelHost, "mysql.example.com", 30, nil, nil)
	form.AddInputField(connLabelPort, "", 10, nil, nil)
	form.AddInputField(connLabelUser, "root", 30, nil, nil)
	form.AddPasswordField(connLabelPassword, "secret", 30, '*', nil)
	form.AddInputField(connLabelDatabase, "shop", 30, nil, nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("buildConfigFromForm returned nil")
	}
	if cfg.Type != config.MySQL || cfg.Host != "mysql.example.com" || cfg.Port != "3306" || cfg.User != "root" || cfg.Password != "secret" || cfg.Database != "shop" {
		t.Fatalf("unexpected MySQL config: %+v", cfg)
	}
}

func TestBuildConfigFromFormAllowsServerProfileWithoutDatabase(t *testing.T) {
	form := newConnectionTestForm(0)
	form.AddInputField(connLabelDSN, "", 72, nil, nil)
	form.AddInputField(connLabelHost, "pg.example.com", 30, nil, nil)
	form.AddInputField(connLabelPort, "5432", 10, nil, nil)
	form.AddInputField(connLabelUser, "alice", 30, nil, nil)
	form.AddPasswordField(connLabelPassword, "secret", 30, '*', nil)
	form.AddInputField(connLabelDatabase, "", 30, nil, nil)
	form.AddInputField(connLabelSSLMode, "require", 18, nil, nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("server profile without a database was rejected")
	}
	if cfg.Database != "" || cfg.Host != "pg.example.com" || cfg.User != "alice" {
		t.Fatalf("unexpected server profile: %+v", cfg)
	}
}

func TestBuildConfigFromFormSQLite(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "local.db")
	form := newConnectionTestForm(2)
	form.AddInputField(connLabelFilePath, dbPath, 60, nil, nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("buildConfigFromForm returned nil")
	}
	if cfg.Type != config.SQLite || cfg.FilePath != dbPath {
		t.Fatalf("unexpected SQLite config: %+v", cfg)
	}
}

func TestBuildConfigFromFormTursoUsesHostFieldForDatabaseURL(t *testing.T) {
	form := newConnectionTestForm(3)
	form.AddInputField(connLabelHost, "libsql://mydb-user.turso.io", 60, nil, nil)
	form.AddPasswordField(connLabelAuthToken, "turso-token", 60, '*', nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("buildConfigFromForm returned nil")
	}
	if cfg.Type != config.Turso || cfg.Host != "libsql://mydb-user.turso.io" || cfg.AuthToken != "turso-token" {
		t.Fatalf("unexpected Turso config: %+v", cfg)
	}
}

func TestBuildConfigFromFormCloudflareD1UsesAuthTokenField(t *testing.T) {
	form := newConnectionTestForm(4)
	form.AddInputField(connLabelAccountID, "account-id", 40, nil, nil)
	form.AddInputField(connLabelDatabaseID, "database-uuid", 40, nil, nil)
	form.AddPasswordField(connLabelAuthToken, "api-token", 60, '*', nil)

	cfg := (&App{}).buildConfigFromForm(form)
	if cfg == nil {
		t.Fatal("buildConfigFromForm returned nil")
	}
	if cfg.Type != config.CloudflareD1 || cfg.AccountID != "account-id" || cfg.DatabaseID != "database-uuid" || cfg.AuthToken != "api-token" {
		t.Fatalf("unexpected Cloudflare D1 config: %+v", cfg)
	}
}

func TestFormInputValueAndSetFormInputValueUseStableFieldKeys(t *testing.T) {
	form := tview.NewForm()
	form.AddInputField(connLabelHost, "initial", 60, nil, nil)
	form.AddPasswordField(connLabelAuthToken, "old-token", 60, '*', nil)

	setFormInputValue(form, connFieldHost, "libsql://stable-key.turso.io")
	setFormInputValue(form, connFieldAuthToken, "new-token")

	if got := formInputValue(form, connFieldHost); got != "libsql://stable-key.turso.io" {
		t.Fatalf("host value = %q", got)
	}
	if got := formInputValue(form, connFieldAuthToken); got != "new-token" {
		t.Fatalf("auth token value = %q", got)
	}
}

func TestFormInputValuePreservesPasswordWhitespace(t *testing.T) {
	form := tview.NewForm()
	form.AddPasswordField(connLabelPassword, "  exact password  ", 30, '*', nil)

	if got := formInputValue(form, connFieldPassword); got != "  exact password  " {
		t.Fatalf("password = %q, want exact value", got)
	}
}
