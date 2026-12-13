package ui

import (
	"fmt"
	"testing"

	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

// Draw the whole workspace. A grid-only benchmark misses the cost of the
// clickable status and connection bars, especially on wider terminals.
func BenchmarkWorkspaceDraw(b *testing.B) {
	for _, size := range [][2]int{{80, 24}, {120, 34}} {
		w, h := size[0], size[1]
		b.Run(fmt.Sprintf("%dx%d", w, h), func(b *testing.B) {
			a, screen := simulatedWorkspace(b)
			screen.SetSize(w, h)
			a.applyResponsiveLayout(w, h)
			a.activeConn = &config.ConnectionConfig{Type: config.SQLite, Name: "Review database", ReadOnly: true}
			a.dbType, a.dbName = a.activeConn.Type, a.activeConn.Name
			a.tableCount = 1
			a.tableIdentifiers = make(map[int]string)
			a.addTableSidebarItem(0, tableListSnapshotItem{identifier: "orders"})
			a.selectedTable, a.activeTable, a.tableResultsActive = "orders", "orders", true
			a.pageSize, a.pageOffset, a.totalRowCount = 100, 100, -1
			for col, name := range []string{"id", "group_id", "state", "amount", "label", "note"} {
				a.results.SetCell(0, col, tview.NewTableCell(name).SetReference(name))
				for row := 1; row <= 100; row++ {
					value := []string{fmt.Sprint(row + 100), "31", "pending", "512", "Brücke – Café", "Use the east receiving gate"}[col]
					a.results.SetCell(row, col, tview.NewTableCell(value).SetReference(newResultCellReference(value, "TEXT")))
				}
			}
			a.applyColumnWidths()
			a.resultCaption = resultCaption{table: "orders", page: 2, offset: 100, total: -1, elapsed: "1ms"}
			a.updateResultTitle()
			a.results.Select(1, 0)
			a.setFocusWithColor(a.results)
			a.app.ForceDraw()
			b.ReportAllocs()
			for b.Loop() {
				a.app.ForceDraw()
			}
		})
	}
}

// Include the live sidebar and publication step, which are not part of the
// SQL/grid-construction timings in BenchmarkLargeResults.
func BenchmarkWorkspaceCatalog(b *testing.B) {
	const count = 10000
	a := &App{
		tables: tview.NewList().ShowSecondaryText(false), results: newResultTable(),
		activeConn: &config.ConnectionConfig{Type: config.SQLite, FilePath: "/fixture.db"},
		settings:   config.DefaultSettings(), tableIdentifiers: make(map[int]string, count), statusBar: newActionBar(nil),
		tableCount: count, sortColumn: -1,
	}
	a.focusedPanel = a.results
	for i := range count {
		name := fmt.Sprintf("worker_%05d_orders", i)
		a.addTableSidebarItem(i, tableListSnapshotItem{identifier: name})
	}
	a.selectedTable = a.tableIdentifiers[99]
	grid := newResultTable()
	grid.SetCell(0, 0, tview.NewTableCell("ID").SetReference("id"))
	for i := 1; i <= 100; i++ {
		grid.SetCell(i, 0, tview.NewTableCell(fmt.Sprint(i)))
	}
	snap := &tableResultSnapshot{
		request: &tableResultRequest{tableQuerySpec: a.currentTableQuery(), selection: defaultResultSelectionState()},
		results: grid, rowCount: 100, pageLimit: 100, hasMore: true, columnNames: []string{"id"},
	}
	if !a.applyTableResultSnapshot(snap) {
		b.Fatal("initial snapshot rejected")
	}
	b.Run("publish_page", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !a.applyTableResultSnapshot(snap) {
				b.Fatal("snapshot rejected")
			}
		}
	})
	b.Run("find_first", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			a.tableSearch = "worker_0"
			a.applyTableSearch()
			a.tableSearch = "worker_01"
			a.applyTableSearch()
			a.clearTableSearch()
		}
	})
	b.Run("next_match", func(b *testing.B) {
		a.tableSearch = "orders"
		a.applyTableSearch()
		b.ReportAllocs()
		for b.Loop() {
			if !a.moveTableSearchSelection(1) {
				b.Fatal("match not found")
			}
		}
	})
}
