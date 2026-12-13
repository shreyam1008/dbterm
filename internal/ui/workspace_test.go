package ui

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/history"
)

func simulatedWorkspace(t testing.TB) (*App, tcell.SimulationScreen) {
	t.Helper()
	a := &App{app: tview.NewApplication(), store: &config.Store{}, settings: config.DefaultSettings()}
	a.settings.DashboardHealthChecks = "manual"
	var err error
	a.keymap, err = newActionKeymap(a.settings)
	if err != nil {
		t.Fatal(err)
	}
	a.setupUI()
	a.setupKeyBindings()
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetScreen(screen).SetRoot(workbenchRoot{a.pages}, true)
	t.Cleanup(screen.Fini)
	a.pages.SwitchToPage("main")
	a.setFocusWithColor(a.tables)
	screen.SetSize(80, 24)
	a.applyResponsiveLayout(80, 24)
	return a, screen
}

func TestWorkspaceEmptyStatesStayOutOfData(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	check := func(want string, rows int) {
		t.Helper()
		a.app.ForceDraw()
		if got := backupSimulationScreenText(screen); !strings.Contains(got, want) {
			t.Fatalf("missing %q:\n%s", want, got)
		}
		a.selectAllResultRows()
		if a.results.GetRowCount() != rows || a.hasResultDataRows() || len(a.selectedResultRows()) != 0 {
			t.Fatalf("onboarding text became result data: %d rows", a.results.GetRowCount())
		}
	}
	check("No tables found", 0)
	a.tableCount = 1
	check("Choose a table", 0)
	a.results.SetCell(0, 0, tview.NewTableCell("ID").SetReference("id"))
	check("No rows returned", 1)
	a.selectedTable, a.tableResultsActive = "logs", true
	a.resultFilter = newResultValueFilter("logs", []resultFilterPredicate{{column: "id", operator: resultFilterEqual, value: "9"}})
	check("No matches", 1)
}

func TestWorkspaceMouseUsesClickedPaletteItemAndRespectsModal(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	a.db = &sql.DB{} // enable workspace commands without opening a database
	a.dbName, a.dbType = `["dashboard"]`, config.SQLite
	a.setFocusWithColor(a.tables)
	root := workbenchRoot{a.pages}
	click := func(label string) {
		t.Helper()
		a.app.ForceDraw()
		render := backupSimulationScreenText(screen)
		for y, line := range strings.Split(render, "\n") {
			if pos := strings.Index(line, label); pos >= 0 {
				x := tview.TaggedStringWidth(tview.Escape(line[:pos]))
				mouse := tcell.NewEventMouse(x, y, tcell.Button1, 0)
				for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftClick} {
					root.MouseHandler()(action, mouse, func(p tview.Primitive) { a.app.SetFocus(p) })
				}
				return
			}
		}
		t.Fatalf("cannot find %q:\n%s", label, render)
	}
	click(`["dashboard"]`)
	if a.app.GetFocus() != a.tables || a.pages.HasPage("dashboard") {
		t.Fatal("literal connection name became an action")
	}
	click("Palette")
	search := a.app.GetFocus()
	if !a.pages.HasPage(pageCommandPalette) {
		t.Fatal("palette did not open")
	}
	click("Dashboard")
	if a.app.GetFocus() != search || a.pages.HasPage("dashboard") {
		t.Fatal("modal margin passed click to the workspace")
	}
	click("Focus Query Editor")
	if a.app.GetFocus() != a.queryInput || a.focusedPanel != a.queryInput || a.pages.HasPage(pageCommandPalette) {
		t.Fatal("click executed the highlighted item instead of the clicked one")
	}
}

func TestWorkspaceTitleReflowsWithFiltersAndMarks(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	a.results.SetCell(0, 0, tview.NewTableCell("ID").SetReference("id"))
	a.results.SetCell(1, 0, tview.NewTableCell("42").SetReference(newResultCellReference(int64(42), "INTEGER")))
	a.results.Select(1, 0)
	a.resultCaption = resultCaption{table: strings.Repeat("表", 100), filter: " FILTERED 1: user = 'some name'", page: 3, total: 201, elapsed: "4ms"}
	a.toggleCurrentResultRowSelection()
	for _, size := range [][2]int{{80, 24}, {120, 34}, {80, 18}, {56, 17}} {
		w, h := size[0], size[1]
		screen.SetSize(w, h)
		a.applyResponsiveLayout(w, h)
		a.app.ForceDraw()
		title := a.results.GetTitle()
		_, _, width, _ := a.results.GetInnerRect()
		if tview.TaggedStringWidth(title) > width || strings.Contains(title, "1 rows") {
			t.Fatalf("bad title at %dx%d: %s", w, h, title)
		}
		for _, want := range []string{"1 row", "FILTERED", "page 3", "1 marked"} {
			if !strings.Contains(title, want) {
				t.Fatalf("missing %q at %dx%d: %s", want, w, h, title)
			}
		}
	}
}

func TestConnectionDraftAndUndoStayWithExactTarget(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	one := config.ConnectionConfig{ID: "server", Type: config.PostgreSQL, Database: "Reports", User: "reader"}
	two := one
	two.Database = "reports"
	a.activateConnection(nil, &one)
	a.queryInput.SetText("select 1", true)
	a.queryInput.Replace(7, 8, "42")
	a.activateConnection(nil, &two)
	a.queryInput.InputHandler()(tcell.NewEventKey(tcell.KeyCtrlZ, 0, tcell.ModCtrl), func(p tview.Primitive) { a.app.SetFocus(p) })
	if got := a.queryInput.GetText(); got != "" {
		t.Fatalf("undo restored SQL from another database: %q", got)
	}
	a.queryInput.SetText("select 2", true)
	a.activateConnection(nil, &one)
	if got := a.queryInput.GetText(); got != "select 42" {
		t.Fatalf("wrong draft: %q", got)
	}
	a.queryInput.SetText("", true)
	a.activateConnection(nil, &two)
	if got := a.queryInput.GetText(); got != "select 2" {
		t.Fatalf("second draft lost: %q", got)
	}
	a.activateConnection(nil, &one)
	if a.queryInput.GetText() != "" {
		t.Fatal("cleared draft returned")
	}
}

func TestServerIdentitySeparatesHistoryPinsWidthsAndCheckpoints(t *testing.T) {
	for _, engine := range []config.DBType{config.PostgreSQL, config.MySQL} {
		cfg := config.ConnectionConfig{Type: engine, Host: "db.example", Database: "reports", User: "reader"}
		a := &App{activeConn: &cfg, db: &sql.DB{}, settings: config.DefaultSettings()}
		key, _ := a.activeConnectionKey()
		prefs, _ := a.tablePreferenceKey()
		a.settings.PinnedTables[prefs] = []string{"events"}
		a.settings.TableColumnWidths[prefs] = map[string]map[string]int{"events": {"id": 17}}
		target := a.checkpointTarget()
		anchor := profiler.Anchor{ConnectionKey: target.ConnectionKey, ExactKey: target.ExactKey, TargetLabel: cfg.Database}
		for _, pair := range [][2]string{{"Reports", "reader"}, {" reports ", "reader"}, {"reports", "Reader"}, {"reports", " reader "}} {
			cfg.Database, cfg.User = pair[0], pair[1]
			other, _ := a.activeConnectionKey()
			a.restoreColumnWidths("events")
			if other == key || a.tableIsPinned("events") || len(a.colWidthOverrides) != 0 || a.onCheckpointTarget(anchor) {
				t.Fatalf("%s: reused data for database %q, user %q", engine, cfg.Database, cfg.User)
			}
		}
		cfg.Database, cfg.User = "reports", "reader"
		cfg.Name, cfg.Password, cfg.Host, cfg.Port = "renamed", "changed", "DB.example", defaultPortFor(&cfg)
		a.restoreColumnWidths("events")
		if current, _ := a.activeConnectionKey(); current != key || !a.tableIsPinned("events") ||
			a.colWidthOverrides["id"] != 17 || !a.onCheckpointTarget(anchor) {
			t.Fatal("editing the profile alias or credentials lost the same target")
		}
		cfg.Database, cfg.User = "reports|user=a", "b"
		first, _ := a.activeConnectionKey()
		cfg.Database, cfg.User = "reports", "a|user=b"
		if second, _ := a.activeConnectionKey(); first == second {
			t.Fatal("literal identifier text was parsed as a key separator")
		}
	}
}

func TestEarlierHistoryRequiresExplicitSelection(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	manager, err := history.NewManagerAt(filepath.Join(t.TempDir(), "history.json"), 20)
	if err != nil {
		t.Fatal(err)
	}
	a.historyMgr = manager
	cfg := config.ConnectionConfig{Type: config.PostgreSQL, Host: "local", Database: "Reports", User: "reader"}
	a.activeConn = &cfg
	legacy := hashConnectionSignature("v1|postgresql|host=local|port=5432|database=reports|user=reader")
	if err := manager.Append(legacy, "SELECT 'earlier [red] SQL'"); err != nil {
		t.Fatal(err)
	}
	a.recordQueryHistory("SELECT 'upper only'")
	cfg.Database = "reports"
	a.recordQueryHistory("SELECT 'lower only'")
	for _, item := range a.buildCommandPaletteItems() {
		if item.kind == commandPaletteQuery && item.query != "SELECT 'lower only'" {
			t.Fatalf("recent SQL from another target: %q", item.query)
		}
	}
	a.showHistoryModal()
	a.app.ForceDraw()
	view := backupSimulationScreenText(screen)
	if !strings.Contains(view, "lower only") || !strings.Contains(view, "Browse earlier history") ||
		strings.Contains(view, "upper only") || strings.Contains(view, "earlier [red]") {
		t.Fatalf("unexpected history:\n%s", view)
	}
	for _, key := range []tcell.Key{tcell.KeyEnd, tcell.KeyEnter} {
		a.pages.InputHandler()(tcell.NewEventKey(key, 0, 0), func(p tview.Primitive) { a.app.SetFocus(p) })
	}
	a.app.ForceDraw()
	if view := backupSimulationScreenText(screen); !strings.Contains(view, "earlier [red] SQL") || a.queryInput.GetText() != "" {
		t.Fatalf("earlier SQL should be available for review without loading:\n%s", view)
	}
}

func TestConnectionEditCannotLoosenLiveGuardOrReuseRetargetedPool(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	for _, engine := range []config.DBType{config.PostgreSQL, config.SQLite} {
		old := config.ConnectionConfig{ID: "same", Type: engine, Host: "old"}
		a.store.Connections = []config.ConnectionConfig{old}
		a.activateConnection(nil, &old)
		guarded := old
		guarded.ReadOnly = true
		a.store.Connections[0] = guarded
		a.reconcileSavedConnection()
		if engine == config.SQLite {
			if a.activeConn != nil {
				t.Fatal("SQLite still using a writable pool")
			}
			a.activateConnection(nil, &guarded)
		}
		a.store.Connections[0] = old
		a.reconcileSavedConnection()
		if a.activeConn == nil || !a.activeConn.ReadOnly {
			t.Fatal("saving a preference silently disabled the live guard")
		}
		changed := old
		changed.Host = "new"
		a.store.Connections[0] = changed
		a.reconcileSavedConnection()
		if a.activeConn != nil {
			t.Fatal("retargeted profile retained its old session")
		}
	}
}

func TestUnrelatedSaveRetiresRetargetedSession(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	a, _ := simulatedWorkspace(t)
	old := config.ConnectionConfig{ID: "one", Type: config.SQLite, FilePath: "/old.db", Name: "original"}
	if err := a.store.Add(old); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.activateConnection(db, &old)
	a.showDashboard()
	other, err := config.LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	changed := old
	changed.FilePath, changed.ReadOnly = "/different.db", true
	if _, err := other.Update(old, changed); err != nil {
		t.Fatal(err)
	}
	form := a.showPrefilledConnectionForm(&config.ConnectionConfig{
		Name: "unrelated", Type: config.SQLite, FilePath: filepath.Join(t.TempDir(), "unrelated.db"),
	}, "")
	form.GetButton(1).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.app.SetFocus(p) })
	if len(a.store.Connections) != 2 || a.store.Connections[0].FilePath != changed.FilePath {
		t.Fatal("Save Only did not merge the other process's edit")
	}
	if a.db != nil || a.activeConn != nil || db.Ping() == nil {
		t.Fatal("the newly guarded profile still had a live writable connection to the old file")
	}
}

func TestStaleLoginCannotPublishOrMarkAnotherFileActive(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	// runServerFormAction installs the simulation screen before Run.
	a := &App{app: tview.NewApplication(), store: &config.Store{}, settings: config.DefaultSettings()}
	a.settings.DashboardHealthChecks = "manual"
	a.setupUI()
	old := config.ConnectionConfig{ID: "one", Name: "test", Type: config.SQLite, FilePath: filepath.Join(t.TempDir(), "old.db")}
	if err := os.WriteFile(old.FilePath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Add(old); err != nil {
		t.Fatal(err)
	}
	a.showDashboard()
	other, err := config.LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	replacement := old
	replacement.FilePath = filepath.Join(t.TempDir(), "new.db")
	if _, err := other.Update(old, replacement); err != nil {
		t.Fatal(err)
	}
	runServerFormAction(t, a, func() { a.connectWithConfig(&old) })
	if !a.pages.HasPage("alert") || a.db != nil || a.activeConn != nil ||
		a.store.Connections[0].Active || a.store.Connections[0].FilePath != replacement.FilePath {
		t.Fatal("an old pool or its last-used marker was attributed to the new file")
	}
}

func TestLiveServerGuardTracksProfileWithoutChangingPickedDatabase(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	base := config.ConnectionConfig{ID: "server", Name: "Server", Type: config.PostgreSQL, Database: "default"}
	a.store.Connections = []config.ConnectionConfig{base}
	selected := connectionForDatabase(base, "different")
	a.activateConnection(nil, &selected)
	a.store.Connections[0].Database = "future default"
	a.store.Connections[0].ReadOnly = true
	a.reconcileSavedConnection()
	if a.activeConn == nil || !a.activeConn.ReadOnly || a.activeConn.Database != "different" ||
		a.dbName != selected.Name || a.activeProfile.Database != "future default" {
		t.Fatal("reconciling the server guard changed the active database")
	}
	a.store.Connections = nil
	a.reconcileSavedConnection()
	if a.activeConn != nil {
		t.Fatal("deleted login remained active")
	}
}

func TestSetDefaultPreservesLiveDatabaseAndDraft(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	a, screen := simulatedWorkspace(t)
	if err := a.store.Add(config.ConnectionConfig{ID: "login", Name: "Local", Type: config.MySQL, Database: "current"}); err != nil {
		t.Fatal(err)
	}
	login := a.store.Connections[0]
	db := openRelationshipSQLite(t, `CREATE TABLE sample(id INTEGER);`)
	a.activateConnection(db, &login)
	a.queryInput.SetText("SELECT * FROM sample", true)
	a.showDashboard()
	a.showServerDatabasePicker(login, []string{" future "})
	send := func(key tcell.Key, r rune) {
		a.app.ForceDraw()
		a.pages.InputHandler()(tcell.NewEventKey(key, r, 0), func(p tview.Primitive) { a.app.SetFocus(p) })
	}
	send(tcell.KeyRune, 'd')
	if a.store.Connections[0].Database != " future " || a.db != db || a.activeConn.Database != "current" {
		a.app.ForceDraw()
		t.Fatalf("saved %q; original pool retained: %t\n%s", a.store.Connections[0].Database, a.db == db, backupSimulationScreenText(screen))
	}
	send(tcell.KeyEnter, 0)
	a.app.ForceDraw()
	if got := backupSimulationScreenText(screen); !strings.Contains(got, "Open: current") {
		t.Fatalf("missing live target on Dashboard:\n%s", got)
	}
	send(tcell.KeyRune, 'w')
	if page, _ := a.pages.GetFrontPage(); page != "main" || a.queryInput.GetText() != "SELECT * FROM sample" {
		t.Fatalf("W did not resume the draft: page %q, text %q", page, a.queryInput.GetText())
	}
}

func TestSQLiteQuickStartAndCreationRequireExplicitIntent(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	a.showDashboard()
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	a.showSQLiteConnectionForm()
	a.app.ForceDraw()
	if got := backupSimulationScreenText(screen); !strings.Contains(got, "Open file read-only X") ||
		strings.Contains(got, "Parse DSN") || strings.Contains(got, "Find DBs") || !strings.Contains(got, "Cancel") {
		t.Fatalf("unexpected SQLite quick start:\n%s", got)
	}
	cfg := config.ConnectionConfig{Type: config.SQLite, FilePath: path}
	if dashboardConnectionReachable(cfg, time.Second) {
		t.Fatal("missing file was reported online")
	}
	a.connectWithConfig(&cfg)
	if page, _ := a.pages.GetFrontPage(); page != "createSQLite" {
		t.Fatalf("missing confirmation: %q", page)
	}
	a.pages.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.app.SetFocus(p) })
	if _, err := os.Stat(path); !os.IsNotExist(err) || a.pages.HasPage("createSQLite") {
		t.Fatalf("default action must cancel without creating the file, stat=%v", err)
	}
}

func TestNewConnectionKeepsSQLiteGuardSeparateWhenChangingEngines(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	form := a.showConnectionFormWithInitial(nil, nil, nil, "")
	engine := form.GetFormItemByLabel(connLabelType).(*tview.DropDown)
	engine.SetCurrentOption(2)
	if !formCheckboxChecked(form, connFieldReadOnly) {
		t.Fatal("New → SQLite did not default to read-only")
	}
	form.GetFormItemByLabel(connLabelSQLiteGuard).(*tview.Checkbox).SetChecked(false)
	engine.SetCurrentOption(0)
	form.GetFormItemByLabel(connLabelReadOnly).(*tview.Checkbox).SetChecked(true)
	engine.SetCurrentOption(2)
	if formCheckboxChecked(form, connFieldReadOnly) {
		t.Fatal("changing engines lost the explicit SQLite choice")
	}
	engine.SetCurrentOption(0)
	if !formCheckboxChecked(form, connFieldReadOnly) {
		t.Fatal("switching to SQLite disabled the PostgreSQL guard")
	}
}
