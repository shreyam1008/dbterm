package ui

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"github.com/shreyam1008/dbterm/internal/history"
)

func TestCopyRowsPreservesDuplicateAliasesNullAndUnclippedData(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	headers := []string{"id", "id", "id_2", "data", "note"}
	note := "a|b\n[red]東京" + strings.Repeat("z", 200)
	for c, v := range []any{int64(9007199254740993), nil, "", []byte{0xff, 0}, note} {
		a.results.SetCell(0, c, tview.NewTableCell(headers[c]).SetReference(headers[c]))
		a.results.SetCell(1, c, tview.NewTableCell("…").SetReference(newResultCellReference(v, "")))
	}
	a.results.Select(1, 0)
	data, err := a.rowCopySnapshot()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := data.format("JSON")
	var rows []map[string]any
	if err != nil || json.Unmarshal([]byte(encoded), &rows) != nil || len(rows) != 1 || len(rows[0]) != len(headers) ||
		rows[0]["id"] != "9007199254740993" || rows[0]["id_2"] != "" || rows[0]["id_3"] != nil || rows[0]["data"] != "0xff00" || rows[0]["note"] != note {
		t.Fatalf("bad JSON: %s, %v", encoded, err)
	}
	if strings.Index(encoded, `"id_3"`) > strings.Index(encoded, `"id_2"`) || strings.Index(encoded, `"id"`) > strings.Index(encoded, `"data"`) {
		t.Fatalf("lost column order: %s", encoded)
	}
	tabular, err := data.format("CSV")
	parsed, parseErr := csv.NewReader(strings.NewReader(tabular)).ReadAll()
	if err != nil || parseErr != nil || len(parsed) != 2 || parsed[1][4] != note {
		t.Fatalf("bad CSV: %q, %v, %v", tabular, err, parseErr)
	}
	md, err := data.format("Markdown")
	if err != nil || !strings.Contains(md, `a\|b<br>[red]東京`) {
		t.Fatalf("bad Markdown: %q, %v", md, err)
	}
	a.results.SetCell(1, 4, tview.NewTableCell("…").SetReference(newResultCellReference(strings.Repeat("x", rowCopyMax), "TEXT")))
	if _, err := a.rowCopySnapshot(); err == nil {
		t.Fatal("silently truncated oversized selection")
	}
}

func TestRepeatedGridPreviewsKeepEachOriginalValue(t *testing.T) {
	db := openRelationshipSQLite(t, "")
	prefix := "[green]\n" + strings.Repeat("x", 110)
	unicode := "[red]東京" + strings.Repeat("e\u0301", 105)
	values := []any{prefix + "one", prefix + "one", prefix + "two", nil, []byte(prefix + "two"), prefix + "two", unicode, unicode, unicode + "\xff"}
	rows, err := db.Query("VALUES (?), (?), (?), (?), (?), (?), (?), (?), (?)", values...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	grid := newResultTable()
	if n, _, err := populateTableWithLimit(grid, rows, 10, config.SQLite, tableProjection{}); err != nil || n != len(values) {
		t.Fatalf("preview: %d, %v", n, err)
	}
	for i, v := range values {
		cell := grid.GetCell(i+1, 0)
		ref := cell.GetReference().(resultCellReference)
		if ref.value != fullCellValue(v) || ref.isNull != (v == nil) {
			t.Errorf("row %d: lost value %+v", i, ref)
		}
		if _, binary := v.([]byte); binary {
			if !strings.HasPrefix(cell.Text, "BLOB ") {
				t.Errorf("missing BLOB label: %q", cell.Text)
			}
		} else if v != nil && cell.Text != tview.Escape(resultValuePreview(v.(string), maxCellPreviewRunes)) {
			t.Errorf("row %d: incorrect tag or control escaping: %q", i, cell.Text)
		}
	}
}

func TestCellMatcherUnicodeAndLongOverlappingPrefixes(t *testing.T) {
	long := strings.Repeat("a", 63)
	texts := []string{"ΣςσΩ", "ſsß", "KkK", "한글 .*[\\]", "café", "東京\nA", "aAaAb", "aaaa", "\xff", "Ǆǅǆ",
		long + "Kſ", long + "🙂k", strings.Repeat("A", 1<<16) + "kS"}
	for _, needle := range []string{"σΣω", "ss", "kK", ".*[\\]", "É", "\nA", "aaab", "aAaA", "�", "ǆǄ", "Q", long + "k", long + "ks"} {
		m := newCellMatcher(needle)
		reference := regexp.MustCompile("(?i)" + regexp.QuoteMeta(needle))
		for _, s := range texts {
			if m.contains(context.Background(), s) != reference.MatchString(s) {
				t.Fatalf("case-insensitive match disagrees for %q in %q", needle, s)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if newCellMatcher("end").contains(ctx, strings.Repeat("a", 1<<20)+"end") {
		t.Fatal("canceled search kept reading a long document")
	}
}

func BenchmarkLoadedDocumentSearch(b *testing.B) {
	document := strings.Repeat(`{"customer":"Ana","status":"Packing"}`, 1<<18)
	m := newCellMatcher("shipment")
	previous := regexp.MustCompile("(?i)shipment")
	for _, name := range []string{"regexp", "literal"} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(document)))
			b.ReportAllocs()
			for b.Loop() {
				if name == "literal" {
					m.contains(context.Background(), document)
				} else {
					previous.MatchString(document)
				}
			}
		})
	}
}

func TestRecallFavoriteKeepsOtherDraftAndDoesNotExecute(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	a.activateConnection(db, &config.ConnectionConfig{ID: "source", Type: config.SQLite, FilePath: "source.db"})
	defer a.cleanup()
	a.historyMgr, err = history.NewManagerAt(t.TempDir()+"/history.json", 1)
	if err != nil {
		t.Fatal(err)
	}
	const query = "select 'saved';"
	a.queryInput.SetText(query, true)
	a.runQueryTabAction("favorite")
	a.queryInput.SetText("my unfinished draft", true)
	for _, item := range a.buildCommandPaletteItems() {
		if item.kind == commandPaletteFavorite {
			a.executeCommandPaletteItem(item)
		}
	}
	if len(a.notebook.tabs) != 2 || a.queryInput.GetText() != query || a.isQueryRunning() {
		t.Fatal("favorite not opened in a separate editor")
	}
	a.runQueryTabAction("previous")
	if a.queryInput.GetText() != "my unfinished draft" {
		t.Fatal("lost draft")
	}
	for len(a.notebook.tabs) < maxQueryTabs {
		a.runQueryTabAction("new")
		a.queryInput.SetText("busy", true)
	}
	a.openSavedSQL("select 'no room'")
	if a.queryInput.GetText() != "busy" {
		t.Fatal("overwrote a draft at tab limit")
	}
	a.openSavedSQL(query)
	if a.notebook.current != 1 {
		t.Fatal("did not reuse existing tab")
	}
}

func TestQueryTabsKeepEditorStateAndRespectConnectionAndModal(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	open := func(name string) {
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		a.activateConnection(db, &config.ConnectionConfig{ID: "one", Type: config.PostgreSQL, User: "reader", Database: name})
		a.setFocusWithColor(a.queryInput)
	}
	defer a.cleanup()
	open("Reports")
	key := func(k tcell.Key) {
		if ev := a.app.GetInputCapture()(tcell.NewEventKey(k, 0, 0)); ev != nil {
			a.app.GetFocus().InputHandler()(ev, func(p tview.Primitive) { a.app.SetFocus(p) })
		}
	}
	a.queryInput.SetText("select 1", true).Replace(7, 8, "42").Select(7, 9)
	key(tcell.KeyF2)
	if a.queryInput.GetText() != "" || a.app.GetFocus() != a.queryInput {
		t.Fatal("new tab inherited SQL or lost focus")
	}
	a.queryInput.SetText("select '東京'", true)
	key(tcell.KeyF3)
	if selected, _, _ := a.queryInput.GetSelection(); selected != "42" {
		t.Fatalf("selection lost: %q", selected)
	}
	key(tcell.KeyCtrlZ)
	if got := a.queryInput.GetText(); got != "select 1" {
		t.Fatalf("undo crossed tabs: %q", got)
	}
	key(tcell.KeyF4)
	key(tcell.KeyF2)
	key(tcell.KeyEscape)
	if len(a.notebook.tabs) != 2 || a.notebook.current != 0 || a.queryInput.GetText() != "select 1" {
		t.Fatal("modal key leaked or Esc discarded SQL")
	}
	key(tcell.KeyF3)
	open("reports")
	if a.queryInput.GetText() != "" || len(a.notebook.tabs) != 1 {
		t.Fatal("different database inherited private drafts")
	}
	open("Reports")
	a.app.ForceDraw()
	if !strings.Contains(backupSimulationScreenText(screen), "SQL 2") || a.queryInput.GetText() != "select '東京'" {
		t.Fatal("active draft not restored")
	}
	key(tcell.KeyF4)
	key(tcell.KeyTab)
	key(tcell.KeyEnter)
	if len(a.notebook.tabs) != 1 || a.queryInput.GetText() != "select 1" {
		t.Fatal("closing second draft did not restore first")
	}
}

func TestLoadedCellSearchAndRowComparisonUseOriginalValues(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	grid := a.results
	for col := range 2 {
		grid.SetCell(0, col, tview.NewTableCell("note").SetReference("note"))
	}
	long := strings.Repeat("x", 4096)
	for i, pair := range [][]any{{nil, long + "東京.[a]"}, {"", long + "東京.[A]"}} {
		for col, value := range pair {
			grid.SetCell(i+1, col, tview.NewTableCell("…").SetReference(newResultCellReference(value, "TEXT")))
		}
	}
	grid.Select(1, 0)
	a.setFocusWithColor(grid)
	a.resultFind = "東京.[a]"
	for i, want := range []int{1, 2, 1, 2} {
		a.findLoadedCell(i == 3)
		if r, c := grid.GetSelection(); r != want || c != 1 {
			t.Fatalf("match %d: selected %d,%d", i, r, c)
		}
	}
	a.toggleCurrentResultRowSelection()
	grid.Select(1, 1)
	a.compareLoadedRows()
	a.app.ForceDraw()
	render := backupSimulationScreenText(screen)
	for _, want := range []string{"2/2 different", "NULL (SQL)", "(empty)", "1 note", "2 note"} {
		if !strings.Contains(render, want) {
			t.Fatalf("missing %q:\n%s", want, render)
		}
	}
	backupRoundKey(a, tcell.KeyEscape, 0)
	if a.app.GetFocus() != grid || a.selectedResultRowCount() != 1 {
		t.Fatal("closing comparison lost grid state")
	}
}

func TestLoadedSearchCancellationAndGenerationOwnership(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	a.statusBar = nil
	g := a.results
	g.SetCell(0, 0, tview.NewTableCell("note").SetReference("note"))
	for i, s := range []string{"start", strings.Repeat("a", 1<<20) + "stale", "current"} {
		g.SetCell(i+1, 0, tview.NewTableCell("…").SetReference(newResultCellReference(s, "TEXT")))
	}
	a.setFocusWithColor(g)
	g.Select(1, 0)
	a.resultFind = "stale"
	a.findLoadedCell(false)
	if !a.pages.HasPage("loading") {
		t.Fatal("large search ran on the event loop")
	}
	// Invalidate after dispatch, before the event loop can publish a match.
	a.advanceResultGeneration()
	stage := 0
	var staleRow, canceledRow, finalRow int
	a.app.SetAfterDrawFunc(func(tcell.Screen) {
		if page, _ := a.pages.GetFrontPage(); page != "main" {
			return
		}
		switch stage {
		case 0:
			staleRow, _ = g.GetSelection()
			stage++
			a.queueUpdateDraw(func() {
				a.findLoadedCell(false)
				backupRoundKey(a, tcell.KeyEscape, 0)
				canceledRow, _ = g.GetSelection()
				a.resultFind = "current"
				a.findLoadedCell(false)
				stage++
			})
		case 2:
			finalRow, _ = g.GetSelection()
			stage++
			go a.app.Stop()
		}
	})
	timer := time.AfterFunc(5*time.Second, a.app.Stop)
	defer timer.Stop()
	if err := a.app.Run(); err != nil {
		t.Fatal(err)
	}
	if stage != 3 || staleRow != 1 || canceledRow != 1 || finalRow != 3 || a.app.GetFocus() != g {
		t.Fatalf("stage=%d stale=%d canceled=%d final=%d focus=%T", stage, staleRow, canceledRow, finalRow, a.app.GetFocus())
	}
}

func TestSQLiteTimestampKeySpellingSurvivesGridAndExport(t *testing.T) {
	db := openRelationshipSQLite(t, `CREATE TABLE events("when" TIMESTAMP PRIMARY KEY NOT NULL, amount REAL);
		INSERT INTO events VALUES('2026-12-13T12:34:56.000Z',1),('2026-12-13 12:34:56',2);`)
	const key = "2026-12-13T12:34:56.000Z"
	a := &App{db: db, dbType: config.SQLite, selectedTable: "events", results: newResultTable(), sortColumn: -1,
		resultFilter: newResultValueFilter("events", []resultFilterPredicate{{column: "when", operator: resultFilterEqual, value: key}})}
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	ref := a.results.GetCell(1, 0).GetReference().(resultCellReference)
	if a.currentResultRowCount() != 1 || ref.rawValue != key || ref.databaseType != "TIMESTAMP" {
		t.Fatalf("timestamp was parsed or normalized: %+v", ref)
	}
	for _, scope := range []resultExportScope{resultExportCurrentPage, resultExportAllMatching} {
		plan, err := a.prepareResultExportPlan(resultExportScopeOption{scope: scope}, "")
		if err != nil {
			t.Fatal(err)
		}
		var buf strings.Builder
		writer := csv.NewWriter(&buf)
		n, err := plan.csvProducer()(t.Context(), writer, nil)
		writer.Flush()
		if err != nil || n != 1 || !strings.Contains(buf.String(), "\n"+key+",1\n") {
			t.Fatalf("scope %d: %q %v", scope, buf.String(), err)
		}
	}
}

func TestSQLiteMixedKeysAndBinaryRowComparison(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	path := t.TempDir() + "/source.db"
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec(`CREATE TABLE cells(key PRIMARY KEY NOT NULL, value TEXT);
		INSERT INTO cells VALUES (1,'one'), ('1','another'), (x'61','a'), ('0x61','b')`); err != nil {
		t.Fatal(err)
	}
	a.db, err = database.Connect(&config.ConnectionConfig{Type: config.SQLite, FilePath: path, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.dbType, a.selectedTable = config.SQLite, "cells"
	ctx := t.Context()
	store, err := profiler.OpenStore(t.TempDir() + "/report.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	plans, err := profiler.Preflight(ctx, a.db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, a.db, profiler.StartRequest{Engine: config.SQLite, Name: "types", ConnectionKey: "types", Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(`UPDATE cells SET value=zeroblob(129) WHERE key=1 OR key=x'61'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(ctx, a.db, anchor.ID, true, nil); err != nil {
		t.Fatal(err)
	}
	summaries, err := store.TableSummaries(ctx, anchor.ID)
	if err != nil || len(summaries) != 1 || summaries[0].Updated != 2 {
		t.Fatalf("wrong changes: %+v %v", summaries, err)
	}
	a.profilerStore, a.profilerAnchorID = store, anchor.ID
	a.profilerTableChanges = map[string]profiler.TableSummary{"cells": summaries[0]}
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	var number, literal int
	for r := 1; r <= 4; r++ {
		key := a.results.GetCell(r, 0).GetReference().(resultCellReference)
		value := a.results.GetCell(r, 1).GetReference().(resultCellReference)
		_, isText := key.rawValue.(string)
		if value.profilerCell == isText {
			t.Fatalf("shared highlight between typed lookalikes: key=%+v value=%+v", key, value)
		}
		if key.value == "1" {
			if isText {
				literal = r
			} else {
				number = r
			}
		}
	}
	a.setFocusWithColor(a.results)
	a.setResultRowSelected(number, true)
	a.results.Select(literal, 0)
	a.compareLoadedRows()
	a.app.ForceDraw() // The comparison title is fitted to the available width during layout.
	table := a.app.GetFocus().(*tview.Table)
	if !strings.Contains(table.GetTitle(), "2/2 different") || table.GetCell(1, 1).Text == table.GetCell(1, 2).Text || !strings.HasPrefix(table.GetCell(2, 1).Text, "0x0000") {
		t.Fatalf("missing type or binary distinction: %s %s %s", table.GetTitle(), table.GetCell(1, 1).Text, table.GetCell(2, 1).Text)
	}
	table.Select(2, 1)
	backupRoundKey(a, tcell.KeyEnter, 0)
	view := a.app.GetFocus().(*tview.TextView)
	if view.GetText(false) != "0x"+strings.Repeat("00", 128) {
		t.Fatal("binary page was not bounded or hex encoded")
	}
	backupRoundKey(a, tcell.KeyRune, ']')
	if view.GetText(false) != "0x00" {
		t.Fatal("last binary byte missing")
	}
}

func TestPaletteTabLimitsReturnToTheCurrentEditor(t *testing.T) {
	a, _ := simulatedWorkspace(t)
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	a.activateConnection(db, &config.ConnectionConfig{ID: "source", Type: config.SQLite})
	defer a.cleanup()
	try := func(action keymapAction, want int) {
		t.Helper()
		editor := a.queryInput
		a.setFocusWithColor(a.results)
		a.showCommandPalette()
		a.executeCommandPaletteSelection(commandPaletteItem{kind: commandPaletteAction, action: action})
		if len(a.notebook.tabs) != want || a.queryInput != editor || a.app.GetFocus() != editor {
			t.Fatalf("%s left %d tabs and focus on %T", action, len(a.notebook.tabs), a.app.GetFocus())
		}
	}
	try(paletteActionCloseTab, 1)
	for range maxQueryTabs - 1 {
		a.runQueryTabAction("new")
	}
	try(paletteActionNewTab, maxQueryTabs)
}
