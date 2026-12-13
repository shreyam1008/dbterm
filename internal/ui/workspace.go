package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// tview.Pages forwards unconsumed clicks to every visible page. A modal's
// margin must not activate a table, button, or edit field behind the modal.
type workbenchRoot struct{ *tview.Pages }

func (root workbenchRoot) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if _, page := root.GetFrontPage(); page != nil {
			if handler := page.MouseHandler(); handler != nil {
				return handler(action, event, focus)
			}
		}
		return false, nil
	}
}

func (a *App) publishGrid(grid *tview.Table) {
	a.resultFind = ""
	a.results.Clear()
	for row := 0; row < grid.GetRowCount(); row++ {
		for col := 0; col < grid.GetColumnCount(); col++ {
			a.results.SetCell(row, col, grid.GetCell(row, col))
		}
	}
}

// Measure and draw one action at a time. Styling and region tags can make a
// single 120-cell footer hundreds of bytes long; passing that whole string
// to TextView repeatedly segments long suffixes on every repaint.
type actionBar struct {
	*tview.Flex
	run  func(string)
	last string
}

func newActionBar(run func(string)) *actionBar {
	bar := &actionBar{Flex: tview.NewFlex(), run: run}
	bar.SetBackgroundColor(crust)
	return bar
}

func (bar *actionBar) SetText(s string) {
	if s == bar.last {
		return
	}
	bar.last = s
	bar.Clear()
	for part := range strings.SplitAfterSeq(s, `[""]`) {
		width := tview.TaggedStringWidth(part)
		if width == 0 {
			continue
		}
		view := tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetTextColor(text)
		view.SetBackgroundColor(crust)
		bindActionBar(view, bar.run)
		bar.AddItem(view.SetText(part), width, 0, false)
	}
}

// IDs are internal commands, never text obtained from a connection or a row.
func actionHint(id, key, label string) string {
	return `["` + id + `"][#f9e2af::b]` + tview.Escape(key) + `[-:-:-] ` + label + `[""]`
}

// fitActions keeps the priority order without cutting a key or label in half.
func fitActions(width int, hints ...string) string {
	var bar strings.Builder
	for _, hint := range hints {
		if hint == "" {
			continue
		}
		n := tview.TaggedStringWidth(hint)
		if bar.Len() > 0 {
			n += 3
		}
		if n > width {
			continue
		}
		if bar.Len() > 0 {
			bar.WriteString(" [#585b70]│[-] ")
		}
		bar.WriteString(hint)
		width -= n
	}
	return bar.String()
}

func (a *App) workspaceBarText(width int) string {
	engine, tag := connectionEngineLabels(a.dbType)
	if width < 72 {
		engine = tag
	}
	guard := ""
	if a.activeConn != nil && a.activeConn.ReadOnly {
		guard = " [#a6e3a1]RO guard[-]"
	}
	brand := " [#11111b:#cba6f7:b] dbterm [-:-:-] "
	if width < 60 {
		brand = " "
	}
	target := a.dbName
	if c := a.activeConn; c != nil && c.Database != "" {
		target = databaseLabel(c.Database)
		login := a.dbName
		if a.activeProfile != nil {
			login = a.activeProfile.Name
		}
		if login == "" || login == c.Database {
			login = c.Host
		}
		if login != "" {
			target += " · " + login
		}
	}
	name := tview.Escape(visibleResultText(truncateForDisplay(target, clamp(width/4, 8, 32)), false))
	left := brand + engine + " [#cdd6f4::b]" + name + "[-:-:-]" + guard
	return leftRightBar(left, width,
		actionHint("palette", a.commandPaletteShortcutHint(), "Palette"),
		actionHint("dashboard", a.effectiveActionShortcut(actionDashboard), "Dashboard"),
		actionHint("guide", a.effectiveActionShortcut(actionHelp), "Guide"))
}

func leftRightBar(left string, width int, actions ...string) string {
	remaining := width - tview.TaggedStringWidth(left) - 1
	right := fitActions(remaining-2, actions...)
	return left + strings.Repeat(" ", max(0, remaining-tview.TaggedStringWidth(right))) + right
}

func (a *App) runWorkspaceAction(id string) {
	if page, _ := a.pages.GetFrontPage(); page != "main" {
		return
	}
	switch id {
	case "tab-new", "tab-next", "tab-close", "tab-selection", "tab-plan", "tab-favorite":
		a.runQueryTabAction(strings.TrimPrefix(id, "tab-"))
	case "palette":
		a.showCommandPalette()
	case "dashboard":
		a.pages.HidePage("main")
		a.showDashboard()
	case "guide":
		a.showHelp()
	case "tables":
		a.setFocusWithColor(a.tables)
	case "open":
		a.tables.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(p tview.Primitive) { a.app.SetFocus(p) })
	case "tree":
		if table, ok := a.selectedSidebarTable(); ok {
			a.toggleSidebarTable(table)
		}
	case "pin":
		a.toggleSelectedTablePin()
	case "clear-search":
		a.clearTableSearch()
		a.updateStatusBar("", a.currentResultRowCount())
	case "schema":
		a.showSelectedTableMetadata()
	case "copy-name":
		if column, ok := a.tableColumnItems[a.tables.GetCurrentItem()]; ok {
			a.copyColumnName(column.column)
		} else {
			a.copySelectedTableName()
		}
	case "data":
		a.handleResultColumnInput(tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone))
	case "column":
		a.copySelectedResultColumnName()
	case "inspect":
		row, _ := a.results.GetSelection()
		a.showRowDetail(row)
	case "compare":
		a.compareLoadedRows()
	case "find":
		a.showResultFind()
	case "find-next":
		a.findLoadedCell(false)
	case "copy":
		a.copyCurrentResultCell()
	case "copy-rows":
		a.showRowCopy()
	case "select":
		a.toggleCurrentResultRowSelection()
	case "filter":
		a.clearResultColumnSearch()
		a.showResultFilterModal()
	case "clear":
		a.clearResultFilterAndReload()
	case "sort":
		_, col := a.results.GetSelection()
		a.toggleSort(col)
	case "related":
		a.exploreSelectedRelationships()
	case "fit":
		a.autoFitResultColumns()
	case "export":
		a.exportCurrentResultsToCSV()
	case "expand":
		a.toggleExpandResults()
	case "next":
		a.nextPage()
	case "prev":
		a.prevPage()
	case "suggest":
		a.refreshSQLCompletions(true)
	case "insert":
		a.handleSQLCompletionKey(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone))
	case "close":
		a.hideSQLCompletions()
	case "history":
		a.showHistoryModal()
	case "cancel":
		a.cancelActiveQuery()
	}
}

func (a *App) handleResultMouse(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
	if action != tview.MouseLeftClick && action != tview.MouseLeftDoubleClick && action != tview.MouseRightClick {
		return action, event
	}
	x, y := event.Position()
	if !a.results.InRect(x, y) {
		return action, event
	}
	if page, _ := a.pages.GetFrontPage(); page != "main" || !a.results.InInnerRect(x, y) {
		return tview.MouseConsumed, nil
	}
	row, col := a.results.CellAt(x, y)
	if row < 0 || col < 0 || (row > 0 && !a.isSelectableResultRow(row)) {
		return tview.MouseConsumed, nil
	}
	a.clearResultColumnSearch()
	a.results.Select(row, col)
	switch action {
	case tview.MouseLeftDoubleClick:
		if row == 0 {
			a.toggleSort(col)
		} else {
			a.showRowDetail(row)
		}
	case tview.MouseRightClick:
		a.setFocusWithColor(a.results)
		if row == 0 {
			a.copySelectedResultColumnName()
		} else {
			a.copyCurrentResultCell()
		}
	}
	return tview.MouseConsumed, nil
}

// Keep focus in Query while choosing a suggestion. The stock table would
// otherwise consume subsequent typing and leave the completion index stale.
func (a *App) handleCompletionMouse(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
	x, y := event.Position()
	if !a.sqlCompletionState.visible || !a.sqlCompletionView.InRect(x, y) {
		return action, event
	}
	if action == tview.MouseLeftClick && a.sqlCompletionView.InInnerRect(x, y) {
		row, _ := a.sqlCompletionView.CellAt(x, y)
		if row >= 0 && row < len(a.sqlCompletionState.items) {
			a.sqlCompletionState.selected = row
			a.acceptSQLCompletion()
		}
	}
	return tview.MouseConsumed, nil
}

// Capture metadata when the rows are published. A resize during another
// fetch must still describe the visible rows, even if that fetch is canceled.
type resultCaption struct {
	table, filter, elapsed string
	queryTab               int
	page, total, offset    int
	truncated              bool
}

func (a *App) updateResultTitle() {
	c := a.resultCaption
	if a.results == nil || c.elapsed == "" {
		return
	}
	width, _ := a.getScreenSize()
	if !a.tableExpanded && !a.stackedWorkspace(width) {
		width -= a.workspaceTablesWidth(width)
	}
	room := max(1, width-2)
	rows := fmt.Sprintf("%d rows", a.currentResultRowCount())
	if a.currentResultRowCount() == 1 {
		rows = "1 row"
	}
	marks := ""
	if n := a.selectedResultRowCount(); n > 0 {
		marks = fmt.Sprintf(" [#f9e2af]· %d marked[-]", n)
	}
	timing := " [#94e2d5]· " + c.elapsed + "[-]"
	count := "[#a6e3a1]" + rows + "[-]"
	if c.table == "" {
		if c.truncated {
			count = "[#f9e2af]First " + rows + " · More available[-]"
		}
		if c.queryTab > 0 {
			count = fmt.Sprintf("SQL %d · %s", c.queryTab, count)
		}
		a.results.SetTitle(footerTextThatFits(room,
			a.workspacePanelTitle(iconResults, "Results", actionFocusResults, " — "+count+marks+timing),
			" Results · "+count+marks+" ", " "+count+marks+" "))
		return
	}
	name := "[#f9e2af]" + tview.Escape(resultValuePreview(c.table, 64)) + "[-]"
	page := fmt.Sprintf(" [#a6adc8]· page %d[-]", c.page)
	pages := page
	if c.total >= 0 {
		pages = fmt.Sprintf(" [#a6adc8]· page %d · %d total[-]", c.page, c.total)
	}
	filter := ""
	if c.filter != "" {
		filter = " [#cba6f7]FILTERED[-]"
	}
	title := " " + iconResults + " " + name
	short := " " + tview.Escape(resultValuePreview(c.table, 10))
	a.results.SetTitle(footerTextThatFits(room,
		title+c.filter+" — "+count+pages+marks+timing+" ",
		title+c.filter+" — "+count+page+marks+" ",
		title+filter+" — "+count+pages+marks+timing+" ",
		title+filter+" — "+count+page+marks+" ",
		short+filter+" · "+count+page+marks+" ",
		" "+count+filter+page+marks+" "))
}

// A drawn empty state keeps onboarding out of the table's row model, so it
// cannot be selected, sorted, copied, or exported as database content.
func (a *App) drawResultWelcome(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
	if a.hasResultDataRows() && width >= 24 && height >= 4 {
		row, col := a.results.GetSelection()
		if a.isSelectableResultRow(row) && col >= 0 && col < a.results.GetColumnCount() {
			ref, _ := a.results.GetCell(row, col).GetReference().(resultCellReference)
			name := resultValuePreview(a.resultColumnName(col), 24)
			kind := normalizedDatabaseType(ref.databaseType)
			if ref.isNull {
				kind = "NULL"
			}
			if kind != "" {
				name += " · " + kind
			}
			position := fmt.Sprintf(" Row %d · %d/%d ", row+a.resultCaption.offset, col+1, a.results.GetColumnCount())
			if a.resultRowIsSelected(row) {
				position = " Marked ·" + position
			}
			label := footerTextThatFits(width-4, position+"· "+tview.Escape(name)+" ", position)
			tview.Print(screen, label, x+2, y+height-1, width-4, tview.AlignRight, subtext0)
		}
	} else if a.results.GetRowCount() == 1 && width >= 24 && height >= 5 {
		message := "No rows returned"
		if a.isTableResultActive() && a.activeResultFilter(a.selectedTable) != nil {
			message = footerTextThatFits(width-2, "No matches · [#f9e2af]/[-] Change filters", "No matches")
		}
		tview.Print(screen, message, x+1, y+height/2, width-2, tview.AlignCenter, subtext0)
	} else if a.results.GetRowCount() == 0 && width >= 28 && height >= 5 {
		title := "Choose a table to preview rows"
		help := "Type in Tables to find a name, then press [#f9e2af]Enter[-]."
		if a.tableCount == 0 {
			title = "No tables found"
			help = "Check the connection or try a query."
		}
		lines := []string{
			"[#cba6f7::b]" + title + "[-:-:-]",
			help,
			fmt.Sprintf("[#f9e2af]%s[-] Search objects   [#f9e2af]%s[-] Write SQL", tview.Escape(a.commandPaletteShortcutHint()), a.escapedActionShortcut(actionFocusQuery)),
		}
		for i, line := range lines {
			if tview.TaggedStringWidth(line) <= width-2 {
				tview.Print(screen, line, x+1, y+height/2-1+i, width-2, tview.AlignCenter, subtext0)
			}
		}
	}
	return x + 1, y + 1, max(0, width-2), max(0, height-2)
}
