package ui

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestProfilerReportPagesAllChangesAndSwitchesFocus(t *testing.T) {
	ctx := context.Background()
	source, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	source.SetMaxOpenConns(1)
	count := 2*profilerReportPageSize + 25
	_, err = source.Exec(fmt.Sprintf(`CREATE TABLE records(id INTEGER PRIMARY KEY, note TEXT);
		WITH RECURSIVE series(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM series WHERE n<%d)
		INSERT INTO records SELECT n,'before' FROM series;
		CREATE TABLE z_other(id INTEGER PRIMARY KEY, note TEXT);
		INSERT INTO z_other VALUES(1,'before')`, count))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profiler.db")
	store, err := profiler.OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	plans, err := profiler.Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, profiler.StartRequest{Name: "Report review before and after the warehouse migration", ConnectionKey: "fixture", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec("UPDATE records SET note='after'; UPDATE z_other SET note='after'"); err != nil {
		t.Fatal(err)
	}
	anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := backupRoundTestApp(t)
	a.profilerStore = store
	a.lastScreenW, a.lastScreenH = 120, 30
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetScreen(screen)
	screen.SetSize(120, 30)
	t.Cleanup(screen.Fini)
	a.showProfilerReport(anchor)
	container := a.pages.GetPage(pageProfilerReport).(*tview.Flex)
	if heading := container.GetItem(0).(*tview.TextView).GetText(true); !strings.Contains(heading, "~426") || !strings.Contains(heading, "Report review") {
		t.Fatalf("missing all-table totals or checkpoint name: %s", heading)
	}
	body := container.GetItem(1).(*tview.Flex)
	list, grid := body.GetItem(0).(*tview.List), body.GetItem(1).(*tview.Table)
	if grid.GetRowCount() != profilerReportPageSize+1 || !strings.Contains(grid.GetTitle(), "1–200 of 425") {
		t.Fatalf("first page: rows=%d title=%s", grid.GetRowCount(), grid.GetTitle())
	}
	seen := map[string]bool{}
	for page := 0; page < 3; page++ {
		for row := 1; row < grid.GetRowCount(); row++ {
			key := grid.GetCell(row, 1).Text
			if seen[key] {
				t.Fatalf("row repeated on report page %d: %s", page, key)
			}
			seen[key] = true
		}
		backupRoundKey(a, tcell.KeyRune, ']')
	}
	if len(seen) != count || grid.GetRowCount() != 26 || !strings.Contains(grid.GetTitle(), "401–425 of 425") {
		t.Fatalf("inaccessible changes: seen=%d rows=%d title=%s", len(seen), grid.GetRowCount(), grid.GetTitle())
	}
	backupRoundKey(a, tcell.KeyTab, 0)
	if a.app.GetFocus() != grid {
		t.Fatal("Tab did not focus the row grid")
	}
	backupRoundKey(a, tcell.KeyEnter, 0)
	if !a.pages.HasPage(pageProfilerDiffDetail) {
		t.Fatal("Enter did not open a row")
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	if a.app.GetFocus() != grid {
		t.Fatal("closing row details lost the grid focus")
	}
	backupRoundKey(a, tcell.KeyRune, '[')
	if !strings.Contains(grid.GetTitle(), "201–400 of 425") {
		t.Fatal("previous page did not load")
	}
	backupRoundKey(a, tcell.KeyBacktab, 0)
	if a.app.GetFocus() != list {
		t.Fatal("Shift+Tab did not return to table list")
	}
	list.SetCurrentItem(1)
	if !strings.Contains(grid.GetTitle(), "1–1 of 1") {
		t.Fatal("changing tables did not reset the report page")
	}
	list.SetCurrentItem(0)
	if !strings.Contains(grid.GetTitle(), "201–400 of 425") {
		t.Fatal("lost the prior table's page")
	}
	backupRoundKey(a, tcell.KeyTab, 0)
	backupRoundKey(a, tcell.KeyUp, 0)
	if row, _ := grid.GetSelection(); row != 200 || !strings.Contains(grid.GetTitle(), "1–200") {
		t.Fatalf("up should cross to previous page at its last row, got %d", row)
	}
	backupRoundKey(a, tcell.KeyDown, 0)
	if row, _ := grid.GetSelection(); row != 1 || !strings.Contains(grid.GetTitle(), "201–400") {
		t.Fatalf("down should advance one row, got %d", row)
	}
	backupRoundKey(a, tcell.KeyEnd, 0)
	if row, _ := grid.GetSelection(); row != 25 || !strings.Contains(grid.GetTitle(), "401–425") {
		t.Fatal("End did not reach the aligned last page")
	}
	backupRoundKey(a, tcell.KeyRune, 'f')
	if !strings.Contains(grid.GetTitle(), "updated · 1–200") {
		t.Fatal("new kind did not start at first page")
	}
	grid.Select(14, 0)
	backupRoundKey(a, tcell.KeyRune, 'a')
	if row, _ := grid.GetSelection(); row != 25 || !strings.Contains(grid.GetTitle(), "401–425") {
		t.Fatal("clearing filters lost the unfiltered position")
	}
	backupRoundKey(a, tcell.KeyRune, 'f')
	if row, _ := grid.GetSelection(); row != 14 {
		t.Fatal("cycling filters lost the filtered position")
	}
	backupRoundKey(a, tcell.KeyRune, 'f')
	backupRoundKey(a, tcell.KeyHome, 0)
	if row, _ := grid.GetSelection(); row != 1 || !strings.Contains(grid.GetTitle(), "1–200") {
		t.Fatal("Home did not reach first change")
	}
	grid.Select(200, 0)
	backupRoundKey(a, tcell.KeyEnter, 0)
	for i, key := range []rune{']', '[', ']'} {
		screen.SetSize(40+20*i, 16)
		backupRoundKey(a, tcell.KeyRune, key)
		a.app.ForceDraw()
		want, number := 1, "201/425"
		if key == '[' {
			want, number = 200, "200/425"
		}
		detail, ok := a.app.GetFocus().(*tview.Table)
		if row, _ := grid.GetSelection(); row != want || !ok || detail == grid || !strings.Contains(detail.GetTitle(), number) {
			t.Fatalf("detail step %c: grid at %d, expected row %s in detail", key, row, number)
		}
	}
	// A destination page can load successfully even though one of its
	// deferred rows is unreadable. The original detail must stay open.
	catalog, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Close()
	if _, err := catalog.Exec(`UPDATE profiler_diff_rows SET after_blob=zeroblob(16384)
		WHERE table_name='records' AND key_hash=(SELECT key_hash FROM profiler_diff_rows
			WHERE table_name='records' ORDER BY kind,key_hash,key_blob LIMIT 1 OFFSET 199)`); err != nil {
		t.Fatal(err)
	}
	prior := a.app.GetFocus()
	backupRoundKey(a, tcell.KeyRune, '[')
	if !a.pages.HasPage("alert") {
		t.Fatal("unreadable deferred row should fail after loading the page")
	}
	backupRoundKey(a, tcell.KeyEnter, 0)
	if row, _ := grid.GetSelection(); row != 1 || a.app.GetFocus() != prior || !strings.Contains(grid.GetTitle(), "201–400") {
		t.Fatal("failed deferred detail changed the selected page, row or focus")
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	if row, _ := grid.GetSelection(); row != 1 || a.app.GetFocus() != grid || !strings.Contains(grid.GetTitle(), "201–400") {
		t.Fatal("detail step lost the grid position or focus")
	}
	backupRoundKey(a, tcell.KeyTab, 0)
	list.SetCurrentItem(1)
	for _, size := range [][2]int{{40, 12}, {80, 24}, {120, 30}, {160, 45}} {
		screen.SetSize(size[0], size[1])
		a.app.ForceDraw()
		lines := strings.Split(backupSimulationScreenText(screen), "\n")
		if !strings.Contains(lines[0], "+0  ~426  -0  Δ0") || !strings.Contains(lines[0], "Report review") ||
			!strings.Contains(lines[len(lines)-1], "Esc") || !strings.Contains(lines[len(lines)-1], "[ / ]") {
			t.Fatalf("report clipped the totals, name or navigation at %v:\n%s", size, strings.Join(lines, "\n"))
		}
		if size[0] >= 80 && !strings.Contains(lines[0], anchor.Name) {
			t.Fatalf("report name missing after resize: %s", lines[0])
		}
		_, _, gridWidth, _ := grid.GetRect()
		if size[0] == 80 && gridWidth != 80 {
			t.Fatalf("small-terminal report grid width=%d, want full 80 columns", gridWidth)
		}
		exportBackupFormScreen(t, screen, fmt.Sprintf("profiler-report-%dx%d", size[0], size[1]))
	}
	list.SetCurrentItem(0)
	backupRoundKey(a, tcell.KeyTab, 0)
	grid.Select(5, 0)
	second, err := profiler.OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := source.Exec("DELETE FROM records WHERE id<=200"); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Scan(ctx, source, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	backupRoundKey(a, tcell.KeyEnd, 0)
	if !a.pages.HasPage("alert") {
		t.Fatal("End crossed into another scan")
	}
	backupRoundKey(a, tcell.KeyEnter, 0)
	grid.Select(200, 0)
	backupRoundKey(a, tcell.KeyEnter, 0)
	detail := a.app.GetFocus()
	backupRoundKey(a, tcell.KeyRune, ']')
	if !a.pages.HasPage("alert") {
		t.Fatal("detail crossed into another scan")
	}
	backupRoundKey(a, tcell.KeyEnter, 0)
	if row, _ := grid.GetSelection(); row != 200 || a.app.GetFocus() != detail {
		t.Fatal("failed step moved the grid or lost detail focus")
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	grid.Select(5, 0)
	backupRoundKey(a, tcell.KeyRune, ']')
	if !a.pages.HasPage("alert") {
		t.Fatal("crossed into another scan")
	}
	backupRoundKey(a, tcell.KeyEnter, 0)
	if row, _ := grid.GetSelection(); row != 5 || !strings.Contains(grid.GetTitle(), "201–400 of 425") || a.app.GetFocus() != grid {
		t.Fatalf("failed load lost the previous page or selection: %d %s, focus %T", row, grid.GetTitle(), a.app.GetFocus())
	}
	a.showProfilerReport(anchor)
	a.app.ForceDraw()
	if shown := backupSimulationScreenText(screen); !strings.Contains(shown, "~226  -200") {
		t.Fatalf("reopening used the stale anchor list: %s", shown)
	}
}

func TestReportUsesInsertedRowIdentityAfterKeyChange(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	store, err := profiler.OpenStore(filepath.Join(t.TempDir(), "report.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.profilerStore = store
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE orders(id INTEGER PRIMARY KEY,code TEXT,state);
		INSERT INTO orders VALUES (17,'xyz','sent')`); err != nil {
		t.Fatal(err)
	}
	plans, err := profiler.Preflight(t.Context(), db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(t.Context(), db, profiler.StartRequest{Engine: config.SQLite, Tables: plans, ConnectionKey: "test", Name: "New key"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE orders; CREATE TABLE orders(id INTEGER,code TEXT PRIMARY KEY NOT NULL,state);
		INSERT INTO orders VALUES(17,'xyz','paid'),(17,'abc',zeroblob(65536))`); err != nil {
		t.Fatal(err)
	}
	report, err := store.Scan(t.Context(), db, anchor.ID, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.showProfilerReport(report)
	screen.SetSize(80, 24)
	a.app.ForceDraw()
	text := backupSimulationScreenText(screen)
	if strings.Count(text, "id=17") != 1 || !strings.Contains(text, `code="abc"`) || !strings.Contains(text, `code="xyz"`) {
		t.Fatalf("expected one old and two new keys: %s", text)
	}
}

func TestReportFiltersSchemaAndChangedFields(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	store, err := profiler.OpenStore(filepath.Join(t.TempDir(), "report.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.profilerStore = store
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE orders(id INTEGER PRIMARY KEY, a TEXT, status TEXT, units INTEGER);
		INSERT INTO orders VALUES (1,'same','open',1),(2,'saved','removed',1);
		CREATE TABLE labels(id INTEGER PRIMARY KEY); CREATE TABLE shipping(id INTEGER PRIMARY KEY, note TEXT);
		INSERT INTO shipping VALUES(1,'note')`); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	plans, err := profiler.Preflight(ctx, db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, db, profiler.StartRequest{Engine: config.SQLite, Tables: plans, Name: "Warehouse", ConnectionKey: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE labels ADD COLUMN "[red]SKU" TEXT;
		UPDATE orders SET status='sent',units=2 WHERE id=1; DELETE FROM orders WHERE id=2; INSERT INTO orders VALUES (3,'item','new',4);
		ALTER TABLE shipping ADD COLUMN tracking TEXT`); err != nil {
		t.Fatal(err)
	}
	report, err := store.Scan(ctx, db, anchor.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.showProfilerReport(report)
	key := func(k tcell.Key) { backupRoundKey(a, k, 0) }
	typeKeys := func(value string) {
		for _, r := range value {
			backupRoundKey(a, tcell.KeyRune, r)
		}
	}
	check := func(want ...string) {
		t.Helper()
		a.app.ForceDraw()
		rendered := backupSimulationScreenText(screen)
		for _, s := range want {
			if !strings.Contains(rendered, s) {
				t.Fatalf("missing %q:\n%s", s, rendered)
			}
		}
	}
	check("Schema only", "added column [red]SKU")
	key(tcell.KeyEnter)
	check("added column [red]SKU", "C copy all")
	key(tcell.KeyEscape)
	typeKeys("/zzz")
	check("No matching tables")
	key(tcell.KeyEscape)
	check("Changed Tables")
	typeKeys("/ORD")
	key(tcell.KeyEnter)
	check("1/3", "a: item", "a: saved", "status: open → sent")
	typeKeys("f")
	check("updated · 1–1 of 1")
	key(tcell.KeyTab)
	key(tcell.KeyEnter)
	detail := a.app.GetFocus().(*tview.Table)
	for i, want := range []string{"status", "units", "status", "units"} {
		row, _ := detail.GetSelection()
		if got := detail.GetCell(row, 0).Text; got != want {
			t.Fatalf("jump %d: %s, expected %s", i, got, want)
		}
		if i == 2 {
			typeKeys("p")
		} else {
			typeKeys("n")
		}
	}
	key(tcell.KeyEscape)
	typeKeys("f")
	check("inserted · 1–1", "a: item")
	typeKeys("f")
	check("deleted · 1–1", "a: saved")
	typeKeys("a")
	check("Changed Tables", "1–3 of 3")
	key(tcell.KeyTab)
	key(tcell.KeyDown)
	check("added column tracking", "1–1 of 1")
	typeKeys("s")
	check("added column tracking", "C copy all")
	key(tcell.KeyEscape)
	if _, ok := a.app.GetFocus().(*tview.List); !ok {
		t.Fatal("schema did not restore table focus")
	}
}

func TestLegacySQLiteRecoveryNeedsExplicitFileChoice(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	source, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, err := source.Exec("CREATE TABLE items(id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	plans, err := profiler.Preflight(t.Context(), source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	a.profilerStore, err = profiler.OpenStore(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.profilerStore.Close()
	a.db, a.dbType = source, config.SQLite
	a.activeConn = &config.ConnectionConfig{Type: config.SQLite, FilePath: "source.db"}
	key := a.checkpointTarget().ConnectionKey
	anchor, err := a.profilerStore.Start(t.Context(), source, profiler.StartRequest{
		Name: "legacy", ConnectionKey: key, Engine: config.SQLite, TargetLabel: "source.db",
		Mode: profiler.CaptureJournal, Tables: plans, AllowSourceObjects: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&a.activeConn.FilePath); err != nil {
		t.Fatal(err)
	}
	if a.onCheckpointTarget(anchor) {
		t.Fatal("relative checkpoint was silently assigned to an absolute file")
	}
	a.showChangeProfiler()
	for _, key := range []rune{'f', 'd'} {
		backupRoundKey(a, tcell.KeyRune, key)
		a.app.ForceDraw()
		if got := backupSimulationScreenText(screen); !strings.Contains(got, "Link file") || !strings.Contains(got, "source.db") {
			t.Fatalf("%c did not offer recovery:\n%s", key, got)
		}
		backupRoundKey(a, tcell.KeyEnter, 0) // Cancel is first.
		if got, err := a.profilerStore.ActiveAnchor(t.Context(), anchor.ConnectionKey); err != nil || got.ID != anchor.ID || !got.CleanupPending {
			t.Fatalf("cancel changed ownership: %+v, %v", got, err)
		}
	}
	// Linking is allowed but the schema change invalidates journal coverage.
	// D must offer cleanup immediately after dismissing the failed Stop.
	if _, err := source.Exec("CREATE TABLE changed(id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	backupRoundKey(a, tcell.KeyRune, 'f')
	backupRoundKey(a, tcell.KeyTab, 0)
	var dismissed, retried bool
	a.app.SetAfterDrawFunc(func(tcell.Screen) {
		page, _ := a.pages.GetFrontPage()
		switch {
		case page == "alert" && !dismissed:
			dismissed = true
			a.app.QueueEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
		case page == pageChangeProfiler && dismissed && !retried:
			retried = true
			a.app.QueueEvent(tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone))
		case retried && (page == "profilerDelete" || page == "profilerPath"):
			go a.app.Stop()
		}
	})
	a.app.QueueEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	timer := time.AfterFunc(5*time.Second, a.app.Stop)
	defer timer.Stop()
	if err := a.app.Run(); err != nil {
		t.Fatal(err)
	}
	if page, _ := a.pages.GetFrontPage(); page != "profilerDelete" {
		t.Fatalf("discard after failed Stop went to %q instead of confirmation", page)
	}
}

func TestProfilerRecordsActivityBeforeOpeningCheckpointsAfterRestart(t *testing.T) {
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	ctx := t.Context()
	source, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, err := source.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY, note TEXT)`); err != nil {
		t.Fatal(err)
	}
	plans, err := profiler.Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := profiler.OpenDefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	anchor, startErr := catalog.Start(ctx, source, profiler.StartRequest{
		Name: "before restart", ConnectionKey: "fixture", Engine: config.SQLite,
		Mode: profiler.CaptureJournal, Tables: plans, AllowSourceObjects: true,
	}, nil)
	closeErr := catalog.Close()
	if startErr != nil || closeErr != nil {
		t.Fatalf("prepare recording checkpoint: start %v, close %v", startErr, closeErr)
	}

	app := &App{}
	const write = "INSERT INTO records VALUES (1, 'after restart')"
	if _, err := source.Exec(write); err != nil {
		t.Fatal(err)
	}
	app.recordProfilerActivity(profiler.Target{ConnectionKey: "fixture"}, "SQLite fixture", write, 1)
	if app.profilerStore == nil {
		t.Fatal("query activity did not open the existing checkpoint catalog")
	}
	defer app.profilerStore.Close()
	got, err := app.profilerStore.ListActivity(ctx, anchor.ID, 5)
	if err != nil || len(got) != 1 || got[0].SQL != write || got[0].RowsAffected != 1 {
		t.Fatalf("recorded activity = %#v, %v", got, err)
	}
}

func TestProfilerDiffDetailKeepsLiteralValuesAndRestoresFocus(t *testing.T) {
	a := backupRoundTestApp(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetScreen(screen)
	t.Cleanup(screen.Fini)
	screen.SetSize(120, 34)
	origin := a.app.GetFocus()
	full := "[red]literal[-]" + strings.Repeat("long value ", 50)
	diff := profiler.DiffRow{Kind: profiler.DiffUpdated,
		Before:         map[string]profiler.Value{"[blue]column": {Text: "", Null: true}, "empty": {Text: ""}},
		After:          map[string]profiler.Value{"[blue]column": {Text: full}},
		ChangedColumns: []string{"[blue]column"}}
	a.showProfilerDiffDetail(diff)
	a.app.ForceDraw()
	table := a.app.GetFocus().(*tview.Table)
	if table.GetCell(1, 0).Text != tview.Escape("[blue]column") {
		t.Fatal("database column name interpreted as color markup")
	}
	if got := table.GetCell(1, 1).Text; got != "NULL (SQL)" {
		t.Fatalf("NULL lost its identity: %q", got)
	}
	if table.GetCell(1, 2).GetReference() != full || len(table.GetCell(1, 2).Text) >= len(full) {
		t.Fatal("detail preview lost full value or rendered the entire large value")
	}
	if table.GetCell(2, 1).Text != "\"\" (empty)" || table.GetCell(2, 2).Text != "— (absent)" {
		t.Fatal("empty text and absent value are indistinguishable")
	}
	if table.GetCell(2, 1).GetReference() != "" || table.GetCell(2, 2).GetReference() != nil || table.GetCell(1, 1).GetReference() != nil {
		t.Fatal("display markers replaced real cell values or made NULL/absent values into copyable text")
	}
	table.Select(1, 2)
	backupRoundKey(a, tcell.KeyEnter, 0)
	view, ok := a.app.GetFocus().(*tview.TextView)
	if !ok || !strings.HasPrefix(full, view.GetText(false)) || len(view.GetText(false)) >= len(full) {
		t.Fatal("cell view lost literal data or rendered the entire large value")
	}
	first := view.GetText(false)
	a.app.ForceDraw()
	screen.SetSize(40, 12)
	a.app.ForceDraw()
	if line := strings.Split(backupSimulationScreenText(screen), "\n")[0]; !strings.Contains(line, "C copy all") || !strings.Contains(line, "Esc back") {
		t.Errorf("cell navigation clipped after resize: %q", line)
	}
	backupRoundKey(a, tcell.KeyRune, ']')
	second := view.GetText(false)
	backupRoundKey(a, tcell.KeyRune, ']')
	if got := first + second + view.GetText(false); got != full {
		t.Fatal("paging the cell skipped or repeated value bytes")
	}
	backupRoundKey(a, tcell.KeyRune, '[')
	if view.GetText(false) != second {
		t.Fatal("previous cell page did not restore its content")
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	if a.app.GetFocus() != table {
		t.Fatal("cell view did not return focus to the selected row")
	}
	a.app.ForceDraw()
	if text := backupSimulationScreenText(screen); !strings.Contains(text, "Esc") || !strings.Contains(text, "AFTER") || !strings.Contains(text, "BEFORE") {
		t.Errorf("comparison did not refit after resize:\n%s", text)
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	if a.app.GetFocus() != origin {
		t.Fatal("row view did not restore its caller")
	}
}

func TestProfilerReportNameKeepsBothFilesAtNarrowWidths(t *testing.T) {
	const name = `"before-नेपाल-2026.sqlite3" → "after-नेपाल-2026.sqlite3" · 12345678`
	for _, width := range []int{19, 34, 41, 80} {
		got := profilerReportName(name, width)
		if !strings.Contains(got, "before") || !strings.Contains(got, "after") || tview.TaggedStringWidth(got) > width || width == 80 && got != name {
			t.Fatalf("%d cells: %q", width, got)
		}
	}
}

func TestProfilerCellPagesBoundLargeValuesWithoutLosingBytes(t *testing.T) {
	for _, value := range []string{
		strings.Repeat("large text ", 100000),
		strings.Repeat("क्ष👩‍💻", 10000),
		"a" + strings.Repeat("\u0301", 10000),
		strings.Repeat("\xff\x80x", 2000),
	} {
		var restored strings.Builder
		for offset := 0; offset < len(value); {
			content, end := valueTextPage(value, offset)
			if end <= offset || len(content) > 4096 {
				t.Fatalf("cell page failed to advance within its byte bound: %d..%d", offset, end)
			}
			restored.WriteString(content)
			offset = end
		}
		if restored.String() != value {
			t.Fatal("cell pages changed the original bytes")
		}
	}
}
