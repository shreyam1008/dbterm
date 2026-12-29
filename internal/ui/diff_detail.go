package ui

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

func (a *App) showProfilerDiffDetail(row profiler.DiffRow) {
	a.showDiffDetail(row, "BEFORE", "AFTER", string(row.Kind)+" row")
}

func (a *App) showDiffDetail(row profiler.DiffRow, left, right, title string) {
	a.openDiffDetail(row, left, right, title, a.app.GetFocus(), nil)
}

// Loaded-row comparisons are stationary. A saved report can also replace the
// current detail with a neighboring change, always returning to the same grid.
func (a *App) openDiffDetail(row profiler.DiffRow, left, right, title string, returnFocus tview.Primitive, step func(int)) {
	columns := map[string]bool{}
	for name := range row.Before {
		columns[name] = true
	}
	for name := range row.After {
		columns[name] = true
	}
	names := make([]string, 0, len(columns))
	for name := range columns {
		if name != "__dbterm_rowid" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	changed := make(map[string]bool, len(row.ChangedColumns))
	for _, name := range row.ChangedColumns {
		changed[name] = true
	}
	table := tview.NewTable().SetBorders(true).SetSelectable(true, true).SetFixed(1, 0)
	table.SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(crust))
	table.SetBackgroundColor(mantle)
	var differences []int
	for col, title := range []string{"COLUMN", left, right} {
		table.SetCell(0, col, tview.NewTableCell(title).SetTextColor(peach).SetSelectable(false).SetBackgroundColor(mantle))
	}
	for index, name := range names {
		before, after := row.Before[name], row.After[name]
		background := tcell.ColorDefault
		if changed[name] || row.Kind != profiler.DiffUpdated {
			_, background, _ = profilerDiffStyle(row.Kind)
			if changed[name] && row.Kind == profiler.DiffUpdated {
				differences = append(differences, index+1)
			}
		}
		values := []string{name, profilerDetailValue(before, row.Before, name), profilerDetailValue(after, row.After, name)}
		if values[1] == values[2] && before.Kind != "" && after.Kind != "" {
			if before.Kind != after.Kind {
				values[1] += " (" + before.Kind + ")"
				values[2] += " (" + after.Kind + ")"
			} else if before.Type != after.Type {
				values[1] += " (" + before.Type + ")"
				values[2] += " (" + after.Type + ")"
			}
		}
		for column, value := range values {
			color := text
			var reference any = value
			if column == 0 {
				color = blue
			} else {
				original, exists := row.Before[name]
				if column == 2 {
					original, exists = row.After[name]
				}
				reference = nil
				if exists && !original.Null {
					reference = original.Text
					if original.Kind == loadedBlobKind {
						reference = loadedBlob(original.Text)
					}
				}
			}
			cell := tview.NewTableCell(tview.Escape(resultValuePreview(value, maxCellPreviewRunes))).
				SetReference(reference).SetTextColor(color).SetBackgroundColor(background)
			if column > 0 {
				cell.SetExpansion(1)
			}
			table.SetCell(index+1, column, cell)
		}
	}
	table.SetBorder(true).SetTitleColor(mauve).SetBorderColor(surface1)
	start, side := 1, 1
	if len(differences) > 0 {
		start = differences[0]
	}
	if row.Kind == profiler.DiffInserted || start <= len(names) && table.GetCell(start, 1).GetReference() == nil && table.GetCell(start, 2).GetReference() != nil {
		side = 2
	}
	table.Select(start, side)
	jump := ""
	if len(differences) > 1 {
		jump = " · N/P field"
	}
	if step != nil {
		jump += " · [/] row"
	}
	// Keep the position visible when the full row label would crowd out
	// navigation hints on a narrow terminal.
	compact := strings.TrimPrefix(title, string(row.Kind)+" row ")
	narrow := " Enter full cell · Esc back "
	if step != nil {
		narrow = " " + compact + " [/] Enter Esc "
	}
	grid := tview.NewGrid().AddItem(table, 1, 1, 1, 1, 0, 0, true)
	var lastWidth int
	grid.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		modalW := clamp(width-4, 1, 130)
		grid.SetColumns(0, modalW, 0).SetRows(0, clamp(height-2, 1, 38), 0)
		if modalW != lastWidth {
			lastWidth = modalW
			table.SetTitle(footerTextThatFits(modalW-2, " "+title+jump+" · Enter full cell · Esc back ",
				" "+title+jump+" · Enter cell · Esc ", " "+title+jump+" · Enter · Esc ",
				" "+compact+jump+" · Enter · Esc ", " "+compact+jump+" · Esc ", " Enter cell"+jump+" · Esc ",
				" "+title+" · Enter cell · Esc ", narrow, " Enter · Esc "))
			labelWidth := clamp(modalW/4, 10, 20)
			valueWidth := max(6, (modalW-labelWidth-6)/2)
			for row := 0; row < table.GetRowCount(); row++ {
				table.GetCell(row, 0).SetMaxWidth(labelWidth)
				table.GetCell(row, 1).SetMaxWidth(valueWidth)
				table.GetCell(row, 2).SetMaxWidth(valueWidth)
			}
		}
		return x, y, width, height
	})
	a.pages.AddPage(pageProfilerDiffDetail, grid, true, true)
	table.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if step != nil && (matchesPlainShortcut(event, '[') || matchesPlainShortcut(event, ']')) {
			if event.Rune() == '[' {
				step(-1)
			} else {
				step(1)
			}
			return nil
		}
		if len(differences) > 0 && (matchesPlainShortcut(event, 'n') || matchesPlainShortcut(event, 'p')) {
			selected, col := table.GetSelection()
			if matchesPlainShortcut(event, 'n') {
				i := sort.SearchInts(differences, selected+1)
				table.Select(differences[i%len(differences)], col)
			} else {
				i := sort.SearchInts(differences, selected)
				table.Select(differences[(i+len(differences)-1)%len(differences)], col)
			}
			return nil
		}
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerDiffDetail)
			if returnFocus != nil {
				a.app.SetFocus(returnFocus)
			}
			return nil
		}
		if event.Key() == tcell.KeyEnter {
			selectedRow, selectedColumn := table.GetSelection()
			if cell := table.GetCell(selectedRow, selectedColumn); selectedRow > 0 && cell != nil {
				switch value := cell.GetReference().(type) {
				case string:
					a.showProfilerCellDetail(value, false, table)
				case loadedBlob:
					a.showProfilerCellDetail(string(value), true, table)
				}
			}
			return nil
		}
		return event
	})
	a.app.SetFocus(table)
}

// A live comparison borrows the grid's immutable bytes. Format only the
// visible window instead of expanding both entire BLOBs into hex strings.
type loadedBlob string

func (a *App) showProfilerCellDetail(value string, binary bool, returnFocus tview.Primitive) {
	view := tview.NewTextView().SetDynamicColors(false).SetWrap(true).SetWordWrap(false)
	view.SetBorder(true).
		SetTitleColor(mauve).SetBorderColor(surface1).SetBackgroundColor(mantle)
	starts, page, end := []int{0}, 0, 0
	var caption, shortCaption string
	loadPage := func() {
		start := starts[page]
		var content string
		if binary {
			end = min(start+128, len(value))
			content = "0x" + hex.EncodeToString([]byte(value[start:end]))
		} else {
			content, end = valueTextPage(value, start)
			content = visibleResultText(content, true)
		}
		first := start + 1
		if len(value) == 0 {
			first = 0
		}
		view.SetText(content).ScrollToBeginning()
		caption = fmt.Sprintf(" Value %d–%d/%d B · [/] page · C copy all · Esc back ", first, end, len(value))
		shortCaption = " [/] page · C copy all · Esc back "
	}
	loadPage()
	view.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerCellDetail)
			a.app.SetFocus(returnFocus)
			return nil
		}
		if matchesPlainShortcut(event, ']') {
			if end < len(value) {
				if page+1 == len(starts) {
					starts = append(starts, end)
				}
				page++
				loadPage()
			}
			return nil
		}
		if matchesPlainShortcut(event, '[') {
			if page > 0 {
				page--
				loadPage()
			}
			return nil
		}
		if matchesPlainShortcut(event, 'c') {
			a.copyValueAsync(value, nil)
			caption, shortCaption = " Full value copied in dbterm · [/] page · Esc back ", " Copied · [/] page · Esc back "
			return nil
		}
		return event
	})
	panel := tview.NewFlex().AddItem(view, 0, 1, true)
	panel.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		view.SetTitle(footerTextThatFits(width-2, caption, shortCaption))
		return x, y, width, height
	})
	a.pages.AddPage(pageProfilerCellDetail, panel, true, true)
	a.app.SetFocus(view)
}

func profilerDetailValue(value profiler.Value, values map[string]profiler.Value, name string) string {
	if _, exists := values[name]; !exists {
		return "— (absent)"
	}
	if value.Null {
		return "NULL (SQL)"
	}
	if value.Kind == loadedBlobKind {
		return fmt.Sprintf("0x%s · %d B", hex.EncodeToString([]byte(value.Text[:min(len(value.Text), maxBinaryPreviewLen)])), len(value.Text))
	}
	if value.Text == "" {
		return "\"\" (empty)"
	}
	return value.Text
}
