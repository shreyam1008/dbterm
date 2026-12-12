package ui

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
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

func TestCellMatcherUnicodeAndLongOverlappingPrefixes(t *testing.T) {
	texts := []string{"ΣςσΩ", "ſsß", "KkK", "한글 .*[\\]", "café", "東京\nA", "aAaAb", "aaaa", "\xff", "Ǆǅǆ"}
	for _, needle := range []string{"σΣω", "ss", "kK", ".*[\\]", "É", "\nA", "aaab", "aAaA", "�", "ǆǄ", "Q"} {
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
