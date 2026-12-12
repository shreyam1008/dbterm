package ui

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestRelationshipBackspaceRestoresSortedFilteredPage(t *testing.T) {
	// Both tables have a label, but the sorted column at index 1 in visits is
	// score. Sorting visits by the still-visible people header silently reverses it.
	db := openRelationshipSQLite(t, `
CREATE TABLE people (id INTEGER PRIMARY KEY, label TEXT);
CREATE TABLE visits (id INTEGER PRIMARY KEY, score INTEGER, person INTEGER REFERENCES people(id), label TEXT, active INTEGER);
INSERT INTO people VALUES (7, 'Alice'), (8, 'Bob');
INSERT INTO visits VALUES (1, 10, 7, 'e', 1), (2, 20, 8, 'd', 1), (3, 30, 8, 'c', 1), (4, 40, 8, 'b', 1), (5, 50, 8, 'a', 0);`)
	a := &App{
		app: tview.NewApplication(), db: db, dbType: config.SQLite,
		selectedTable: "visits", tableOrder: []string{"people", "visits"}, resultLimit: 2,
	}
	a.setupUI()
	a.setupKeyBindings()
	a.statusBar = nil // No delayed status updates after the test loop stops.
	a.pages.ShowPage("main")
	a.app.SetScreen(tcell.NewSimulationScreen("UTF-8")).SetRoot(a.pages, true).SetFocus(a.results)
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	a.sortColumn, a.sortMode, a.sortAsc = 1, "server", false
	a.pageOffset = 2
	a.setCurrentResultFilter(newResultValueFilter("visits", []resultFilterPredicate{
		{column: "active", operator: resultFilterEqual, value: int64(1)},
	}))
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	a.results.Select(2, 2)

	// Drive F, Enter and Backspace on the event loop after each async load.
	var opened bool
	var parentID string
	a.app.SetAfterDrawFunc(func(tcell.Screen) {
		page, _ := a.pages.GetFrontPage()
		switch {
		case page == pageRelatedData && !opened:
			opened = true
			a.app.QueueEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
		case page == "main" && a.activeTable == "people" && parentID == "":
			parentID = a.results.GetCell(1, 0).Text
			a.app.QueueEvent(tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone))
		case page == "alert" || (page == "main" && parentID != "" && a.activeTable == "visits"):
			go a.app.Stop()
		}
	})
	a.app.QueueEvent(tcell.NewEventKey(tcell.KeyRune, 'f', tcell.ModNone))
	timer := time.AfterFunc(5*time.Second, a.app.Stop)
	defer timer.Stop()
	if err := a.app.Run(); err != nil {
		t.Fatal(err)
	}
	if parentID != "7" || a.activeTable != "visits" || len(a.resultNavStack) != 0 {
		page, _ := a.pages.GetFrontPage()
		t.Fatalf("expected visits -> people(7) -> visits, got parent %q, table %q, page %q", parentID, a.activeTable, page)
	}
	if a.pageOffset != 2 || a.activeResultFilter("visits") == nil || a.serverSortColumnName() != "score" || a.sortAsc {
		t.Fatalf("lost original navigation state: %+v", a.captureResultNavigationState())
	}
	row, col := a.results.GetSelection()
	if row != 2 || col != 2 || a.results.GetCell(1, 0).Text != "2" || a.results.GetCell(2, 0).Text != "1" {
		t.Fatalf("returned to (%d, %d) with IDs %s, %s; want (2, 2) with IDs 2, 1", row, col, a.results.GetCell(1, 0).Text, a.results.GetCell(2, 0).Text)
	}
}
