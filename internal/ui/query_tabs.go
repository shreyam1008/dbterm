package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/readsql"
)

const (
	maxQueryTabs      = 8
	pageCloseQueryTab = "closeQueryTab"
)

// Keep real editors, not just SQL strings: cursor, selection, scrolling and
// undo all belong to the draft. There is only one (bounded) Results grid.
type queryTab struct {
	id     int
	editor *tview.TextArea
}

type queryNotebook struct {
	tabs            []queryTab
	current, serial int
}

func (n *queryNotebook) appendEditor(editor *tview.TextArea) {
	n.serial++
	n.current = len(n.tabs)
	n.tabs = append(n.tabs, queryTab{n.serial, editor})
}

func (n queryNotebook) activeID() int {
	if len(n.tabs) == 0 {
		return 0
	}
	return n.tabs[n.current].id
}

func (a *App) installQueryEditor(focus bool) {
	a.hideSQLCompletions()
	old := a.queryInput
	a.queryInput = a.notebook.tabs[a.notebook.current].editor
	if a.focusedPanel == old {
		a.focusedPanel = a.queryInput
	}
	a.updateQueryTitle()
	if a.rightFlex == nil {
		return
	}
	w, h := a.getScreenSize()
	a.lastScreenW = 0
	a.applyResponsiveLayout(w, h)
	if focus || a.app.GetFocus() == old {
		a.setFocusWithColor(a.queryInput)
	} else {
		a.queryInput.SetBorderColor(surface1)
	}
}

func (a *App) updateQueryTitle() {
	label := ""
	if id := a.notebook.activeID(); id > 0 && a.notebook.serial > 1 {
		label = fmt.Sprintf(" · SQL %d", id)
	}
	a.queryInput.SetTitle(a.workspacePanelTitle(iconQuery, "Query", actionFocusQuery, label))
}

func (a *App) renderQueryTabs(width int) {
	if !a.stackedWorkspace(width) {
		width -= a.workspaceTablesWidth(width)
	}
	n := a.notebook
	// At narrow widths center the visible window on the active tab. Only
	// internal numbers enter region tags, never SQL or a database identifier.
	tabWidth := max(7, 6+len(strconv.Itoa(n.serial)))
	count := min(len(n.tabs), max(1, (width-5)/tabWidth))
	first := clamp(n.current-count/2, 0, len(n.tabs)-count)
	var bar strings.Builder
	for i := first; i < first+count; i++ {
		style := "[#a6adc8]"
		if i == n.current {
			style = "[#11111b:#89b4fa:b]"
		}
		fmt.Fprintf(&bar, `["%d"]%s SQL %d [-:-:-][""]`, i, style, n.tabs[i].id)
	}
	if len(n.tabs) < maxQueryTabs {
		bar.WriteString(`["new"][#a6e3a1::b]  +  [-:-:-][""]`)
	}
	a.queryTabBar.SetText(bar.String())
}

func (a *App) tabHint(id, key, label string) string {
	if len(a.notebook.tabs) < 2 && (id == "next" || id == "close") {
		return ""
	}
	if a.keymap != nil && a.keymap.actionByBinding[strings.ToLower(key)] != "" {
		return ""
	}
	return actionHint("tab-"+id, key, label)
}

func (a *App) handleQueryTabKey(event *tcell.EventKey) bool {
	if event.Key() == tcell.KeyF3 && event.Modifiers() == tcell.ModShift {
		a.runQueryTabAction("previous")
		return true
	}
	if event.Modifiers() != 0 {
		return false
	}
	switch event.Key() {
	case tcell.KeyF2:
		a.runQueryTabAction("new")
	case tcell.KeyF3:
		a.runQueryTabAction("next")
	case tcell.KeyF4:
		a.runQueryTabAction("close")
	case tcell.KeyF6, tcell.KeyF7, tcell.KeyF8:
		if a.app.GetFocus() != a.queryInput {
			return false
		}
		a.runQueryTabAction(map[tcell.Key]string{tcell.KeyF6: "selection", tcell.KeyF7: "plan", tcell.KeyF8: "favorite"}[event.Key()])
	default:
		return false
	}
	return true
}

func (a *App) runQueryTabAction(action string) {
	if page, _ := a.pages.GetFrontPage(); page != "main" || a.db == nil {
		return
	}
	n := &a.notebook
	switch action {
	case "favorite":
		a.hideSQLCompletions()
		a.toggleFavoriteSQL()
		return
	case "plan":
		a.hideSQLCompletions()
		sql := a.queryInput.GetText()
		if a.queryInput.HasSelection() {
			sql, _, _ = a.queryInput.GetSelection()
		}
		query, err := readsql.Explain(sql, 1<<20, a.dbType)
		if err != nil {
			a.ShowAlert("Explain needs one read query.\n\n"+tview.Escape(err.Error()), "main")
			return
		}
		a.executeEditorQuery(query, true)
		return
	case "selection":
		a.hideSQLCompletions()
		if !a.queryInput.HasSelection() {
			a.flashStatus("[yellow]Select a single read query first · Shift+arrows or mouse drag[-]", a.currentResultRowCount(), 2*time.Second)
			return
		}
		query, _, _ := a.queryInput.GetSelection()
		query = strings.TrimSpace(query)
		if err := readsql.Validate(query, 1<<20, a.dbType, false); err != nil {
			a.ShowAlert("Run selection needs one read query.\n\n"+tview.Escape(err.Error()), "main")
			return
		}
		a.executeEditorQuery(query, true)
		return
	case "new":
		if len(n.tabs) >= maxQueryTabs {
			a.flashStatus("[yellow]Eight SQL tabs open · close a tab first[-]", a.currentResultRowCount(), 2*time.Second)
			return
		}
		n.appendEditor(a.newQueryEditor())
	case "next":
		n.current = (n.current + 1) % len(n.tabs)
	case "previous":
		n.current = (n.current + len(n.tabs) - 1) % len(n.tabs)
	case "close":
		a.closeQueryTab()
		return
	default:
		index, err := strconv.Atoi(action)
		if err != nil || index < 0 || index >= len(n.tabs) {
			return
		}
		n.current = index
	}
	a.installQueryEditor(true)
}

func (a *App) closeQueryTab() {
	editor := a.queryInput
	discard := func() {
		if a.queryInput != editor {
			return
		}
		n := &a.notebook
		n.tabs = slices.Delete(n.tabs, n.current, n.current+1)
		if len(n.tabs) == 0 {
			n.appendEditor(a.newQueryEditor())
		} else {
			n.current = min(n.current, len(n.tabs)-1)
		}
		a.installQueryEditor(true)
	}
	if editor.GetTextLength() == 0 {
		if len(a.notebook.tabs) > 1 {
			discard()
		}
		return
	}
	a.hideSQLCompletions()
	confirm := tview.NewModal().
		SetText(fmt.Sprintf("Close SQL %d and discard its draft?", a.notebook.activeID())).
		AddButtons([]string{"Keep editing", "Discard"}).
		SetDoneFunc(func(index int, _ string) {
			a.pages.RemovePage(pageCloseQueryTab)
			if index == 1 {
				discard()
			} else {
				a.setFocusWithColor(a.queryInput)
			}
		})
	a.pages.AddPage(pageCloseQueryTab, confirm, true, true)
	a.app.SetFocus(confirm)
}
