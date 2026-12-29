package ui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

// Report offsets are absolute within a table and change kind. Read the entire
// destination before changing the grid, including a deferred row on a detail step.
type reportPage struct {
	offset int
	total  int
	rows   []profiler.ReportRow
}

func (a *App) readReportPage(anchor profiler.Anchor, summary profiler.TableSummary, kind profiler.DiffKind, target int, from reportPage) (reportPage, error) {
	total := int(profilerKindCount(summary, kind))
	page := reportPage{offset: target, total: total}
	if total == 0 {
		return page, nil
	}
	limit := min(profilerReportPageSize, total-target)
	ctx := context.Background()
	var err error
	if target > 0 && target+limit == total {
		page.rows, err = a.profilerStore.ReportTail(ctx, anchor, summary.Name, kind, limit)
	} else {
		var edge *profiler.ReportRow
		if len(from.rows) > 0 {
			switch target {
			case from.offset + profilerReportPageSize:
				edge = &from.rows[len(from.rows)-1]
			case from.offset - profilerReportPageSize:
				edge = &from.rows[0]
			}
		}
		page.rows, err = a.profilerStore.ReportPage(ctx, anchor, summary.Name, kind, target, limit, edge, target < from.offset)
	}
	if err == nil && len(page.rows) != limit {
		err = fmt.Errorf("report changed; reopen it from Change Profiler")
	}
	return page, err
}

func (a *App) showProfilerReport(anchor profiler.Anchor) {
	anchor, summaries, err := a.profilerStore.ReportOverview(context.Background(), anchor.ID)
	if err != nil {
		a.ShowAlert(fmt.Sprintf("%s Could not load report:\n\n%v", iconWarn, err), pageChangeProfiler)
		return
	}
	a.activateProfilerReport(anchor, summaries)
	list := tview.NewList().ShowSecondaryText(true)
	list.SetBorder(true).SetTitle(" Changed Tables ").SetTitleColor(mauve).SetBorderColor(surface1)
	list.SetBackgroundColor(bg)
	list.SetMainTextColor(text).SetSecondaryTextColor(subtext0)
	list.SetSelectedBackgroundColor(surface0).SetSelectedTextColor(green)
	grid := tview.NewTable().SetBorders(false).SetSelectable(true, false).SetFixed(1, 0).SetSeparator(tview.Borders.Vertical)
	grid.SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(crust))
	grid.SetBorder(true).SetTitle(" Row and Cell Changes ").SetTitleColor(mauve).SetBorderColor(surface1)
	footer := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	filter := tview.NewInputField().SetLabel(" Find table: ").SetFieldWidth(0)
	filter.SetLabelColor(blue).SetFieldBackgroundColor(surface0).SetFieldTextColor(text)
	hints := tview.NewPages().AddPage("keys", footer, true, true).AddPage("filter", filter, true, false)
	schema := tview.NewTextView().SetWrap(false).SetTextColor(mauve)
	schema.SetBackgroundColor(mantle)
	screenW, _ := a.getScreenSize()
	heading := tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetTextAlign(tview.AlignCenter)
	totals := fmt.Sprintf("[green]+%d[-]  [yellow]~%d[-]  [red]-%d[-]  [#cba6f7]Δ%d[-]",
		anchor.Inserted, anchor.Updated, anchor.Deleted, anchor.SchemaChanges)
	setLabels := func(width int) {
		name := profilerReportName(anchor.Name, width-tview.TaggedStringWidth(totals)-3)
		if name != "" {
			name = "   " + tview.Escape(name)
		}
		heading.SetText(footerTextThatFits(width, totals+name, totals))
		footer.SetText(profilerReportFooterText(width))
	}
	setLabels(screenW)
	body := tview.NewFlex().AddItem(list, 0, 2, true).AddItem(grid, 0, 5, false)
	container := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(heading, 1, 0, false).
		AddItem(body, 0, 1, true).
		AddItem(schema, 0, 0, false).
		AddItem(hints, 1, 0, false)
	list.SetFocusFunc(func() { list.SetBorderColor(blue); grid.SetBorderColor(surface1) })
	grid.SetFocusFunc(func() { grid.SetBorderColor(blue); list.SetBorderColor(surface1) })
	var visible []profiler.TableSummary
	var page reportPage
	var kind profiler.DiffKind
	type position struct{ offset, row, scroll int }
	type view struct {
		table string
		kind  profiler.DiffKind
	}
	positions := map[view]position{}
	selectedTable := 0
	var explanation string
	render := func() {
		grid.Clear()
		change, keyWidth := "CHANGE", 26
		if screenW < 62 {
			change, keyWidth = "±", max(6, screenW/4)
		}
		for col, title := range []string{change, "KEY", "BEFORE → AFTER"} {
			grid.SetCell(0, col, tview.NewTableCell(title).SetTextColor(peach).SetSelectable(false).SetBackgroundColor(mantle))
		}
		for rowIndex, row := range page.rows {
			color, background, label := profilerDiffStyle(row.Kind)
			if screenW < 62 {
				label = label[:1]
			}
			keys := row.DisplayKeys(visible[selectedTable])
			key := row.Fingerprint()
			if row.Key != "" && len(keys) > 0 {
				key = profilerReportKey(row.DiffRow, keys)
			}
			var preview string
			if row.Deferred {
				preview = "Enter for full row"
				if len(row.ChangedColumns) > 0 {
					preview = resultValuePreview(strings.Join(row.ChangedColumns, ", "), 36) + " · " + preview
				}
			} else {
				preview = profilerDiffPreview(row.DiffRow, keys)
			}
			for col, value := range []string{label, key, preview} {
				cell := tview.NewTableCell(tview.Escape(value)).SetTextColor(color).SetBackgroundColor(background)
				cell.SetMaxWidth([]int{10, keyWidth, 120}[col])
				if col == 2 {
					cell.SetExpansion(1)
				}
				grid.SetCell(rowIndex+1, col, cell)
			}
		}
	}
	display := func(next reportPage, pageErr error) {
		page, explanation = next, ""
		grid.Clear().SetOffset(0, 0)
		grid.Select(1, 0)
		grid.SetTitle(" Row Changes ")
		container.ResizeItem(schema, 0, 0)
		if len(visible) == 0 {
			grid.SetCell(0, 0, tview.NewTableCell("No matching changes").SetTextColor(subtext0).SetSelectable(false))
			return
		}
		summary := visible[selectedTable]
		if summary.SchemaChanged {
			explanation = nonEmptyOr(summary.SchemaDetails, "Table structure changed")
			schema.SetText(" Δ  S schema · " + visibleResultText(explanation, false)).ScrollToBeginning()
			container.ResizeItem(schema, 1, 0)
		}
		if pageErr != nil {
			page = reportPage{}
			grid.SetCell(0, 0, tview.NewTableCell(tview.Escape("Could not load changes: "+pageErr.Error())).SetTextColor(red).SetSelectable(false))
			return
		}
		if page.total == 0 {
			grid.SetCell(0, 0, tview.NewTableCell("Schema only · S details").SetTextColor(mauve).SetSelectable(false))
			return
		}
		title := "Row Changes"
		if kind != "" {
			title = string(kind)
		}
		grid.SetTitle(fmt.Sprintf(" %s · %d–%d of %d ", title, page.offset+1, page.offset+len(page.rows), page.total))
		render()
	}
	var moveTo func(int, bool)
	moveTo = func(index int, detail bool) {
		if index < 0 || index >= page.total {
			return
		}
		target := index - index%profilerReportPageSize
		next := page
		var err error
		if target != page.offset {
			next, err = a.readReportPage(anchor, visible[selectedTable], kind, target, page)
		}
		var row profiler.DiffRow
		if err == nil && detail {
			row, err = a.profilerStore.ReportDetail(context.Background(), anchor, next.rows[index-target], kind, index)
		}
		if err != nil {
			front, _ := a.pages.GetFrontPage()
			a.ShowAlert(tview.Escape("Could not load change: "+err.Error()), front)
			return
		}
		if target != page.offset {
			display(next, nil)
		}
		grid.Select(index-target+1, 0)
		if detail {
			title := fmt.Sprintf("%s row %d/%d", row.Kind, index+1, page.total)
			var step func(int)
			if page.total > 1 {
				step = func(delta int) { moveTo(index+delta, true) }
			}
			a.openDiffDetail(row, "BEFORE", "AFTER", title, grid, step)
		}
	}
	var rebuilding bool
	remember := func() {
		if len(visible) == 0 || len(page.rows) == 0 {
			return
		}
		row, _ := grid.GetSelection()
		scroll, _ := grid.GetOffset()
		positions[view{visible[selectedTable].Name, kind}] = position{page.offset, row, scroll}
	}
	restore := func() {
		if len(visible) == 0 {
			display(reportPage{}, nil)
			return
		}
		summary := visible[selectedTable]
		pos := positions[view{summary.Name, kind}]
		display(a.readReportPage(anchor, summary, kind, pos.offset, reportPage{}))
		if pos.row > 0 && pos.row <= len(page.rows) {
			grid.Select(pos.row, 0).SetOffset(pos.scroll, 0)
		}
	}
	refresh := func(filterOnly bool) {
		rebuilding = true
		prev := ""
		if len(visible) > 0 {
			prev = visible[selectedTable].Name
		}
		list.Clear()
		visible = visible[:0]
		selectedTable = 0
		search := strings.ToLower(filter.GetText())
		for _, summary := range summaries {
			if !strings.Contains(strings.ToLower(summary.Name), search) || (kind != "" && profilerKindCount(summary, kind) == 0) {
				continue
			}
			if summary.Name == prev {
				selectedTable = len(visible)
			}
			visible = append(visible, summary)
			list.AddItem(fmt.Sprintf("  %s  %s", profilerTableMarker(summary), tview.Escape(visibleResultText(summary.Name, false))),
				fmt.Sprintf("  [green]+%d[-]  [yellow]~%d[-]  [red]-%d[-]", summary.Inserted, summary.Updated, summary.Deleted), 0, nil)
		}
		title := fmt.Sprintf(" Changed Tables · %d ", len(visible))
		if search != "" || kind != "" {
			title = fmt.Sprintf(" %d/%d · %s ", len(visible), len(summaries), nonEmptyOr(string(kind), "all"))
			if search != "" {
				title += " /" + tview.Escape(visibleResultText(filter.GetText(), false)) + " "
			}
		}
		list.SetTitle(title)
		if len(visible) == 0 {
			if len(summaries) == 0 {
				list.AddItem("  [green]No changes[-]", "  No recorded differences.", 0, nil)
			} else {
				list.AddItem("  No matching tables", "  A clears filters", 0, nil)
			}
		}
		list.SetCurrentItem(selectedTable)
		rebuilding = false
		if filterOnly && len(page.rows) > 0 && len(visible) > 0 && visible[selectedTable].Name == prev {
			return
		}
		restore()
	}
	filter.SetChangedFunc(func(string) {
		if !rebuilding {
			remember()
			refresh(true)
		}
	})
	filter.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			filter.SetText("")
		}
		hints.SwitchToPage("keys")
		a.app.SetFocus(list)
	})
	list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if rebuilding || index < 0 || index >= len(visible) || selectedTable == index {
			return
		}
		remember()
		selectedTable = index
		restore()
	})
	grid.SetSelectedFunc(func(row, _ int) {
		if row > 0 && row <= len(page.rows) {
			moveTo(page.offset+row-1, true)
		}
	})
	handleReportKey := func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerReport)
			a.showChangeProfiler()
			return nil
		}
		if matchesPlainShortcut(event, '/') {
			hints.SwitchToPage("filter")
			a.app.SetFocus(filter)
			return nil
		}
		if matchesPlainShortcut(event, 'a') {
			remember()
			kind = ""
			rebuilding = true
			filter.SetText("")
			refresh(false)
			return nil
		}
		if matchesPlainShortcut(event, 'f') {
			remember()
			for {
				switch kind {
				case "":
					kind = profiler.DiffUpdated
				case profiler.DiffUpdated:
					kind = profiler.DiffInserted
				case profiler.DiffInserted:
					kind = profiler.DiffDeleted
				default:
					kind = ""
				}
				if kind == "" || slices.ContainsFunc(summaries, func(s profiler.TableSummary) bool {
					return profilerKindCount(s, kind) > 0 && strings.Contains(strings.ToLower(s.Name), strings.ToLower(filter.GetText()))
				}) {
					break
				}
			}
			refresh(false)
			return nil
		}
		if explanation != "" && (matchesPlainShortcut(event, 's') || event.Key() == tcell.KeyEnter && len(page.rows) == 0) {
			a.showProfilerCellDetail(explanation, false, a.app.GetFocus())
			return nil
		}
		if event.Key() == tcell.KeyTab || event.Key() == tcell.KeyBacktab {
			if a.app.GetFocus() == grid {
				a.app.SetFocus(list)
			} else {
				a.app.SetFocus(grid)
			}
			return nil
		}
		at, _ := grid.GetSelection()
		inRows := a.app.GetFocus() == grid && len(page.rows) > 0
		if inRows && event.Key() == tcell.KeyHome {
			moveTo(0, false)
			return nil
		}
		if inRows && event.Key() == tcell.KeyEnd {
			moveTo(page.total-1, false)
			return nil
		}
		if matchesPlainShortcut(event, ']') || inRows && event.Key() == tcell.KeyDown && at == len(page.rows) {
			moveTo(page.offset+profilerReportPageSize, false)
			return nil
		}
		if matchesPlainShortcut(event, '[') {
			moveTo(page.offset-profilerReportPageSize, false)
			return nil
		}
		if inRows && event.Key() == tcell.KeyUp && at == 1 {
			moveTo(page.offset-1, false)
			return nil
		}
		if event.Key() == tcell.KeyEnter && a.app.GetFocus() == list {
			a.app.SetFocus(grid)
			return nil
		}
		return event
	}
	grid.SetInputCapture(handleReportKey)
	list.SetInputCapture(handleReportKey)
	refresh(false)
	container.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if width < 100 {
			// Each table needs two lines. Keep names and counts together,
			// returning spare space to the grid when the list is filtered.
			items := min(max(1, len(visible)), clamp(height/12, 1, 3))
			body.SetDirection(tview.FlexRow).ResizeItem(list, 2+2*items, 0).ResizeItem(grid, 0, 1)
		} else {
			body.SetDirection(tview.FlexColumn).ResizeItem(list, 0, 2).ResizeItem(grid, 0, 5)
		}
		if screenW != width {
			refit := (screenW < 62) != (width < 62) || width < 62
			screenW = width
			setLabels(width)
			if refit && len(page.rows) > 0 {
				render()
			}
		}
		return x, y, width, height
	})
	a.pages.AddPage(pageProfilerReport, container, true, true)
	a.app.SetFocus(list)
}

func profilerReportKey(row profiler.DiffRow, keyColumns []string) string {
	values := row.After
	if row.Kind == profiler.DiffDeleted {
		values = row.Before
	}
	parts := make([]string, 0, len(keyColumns))
	for _, name := range keyColumns {
		value, exists := values[name]
		if !exists {
			continue
		}
		label := value.Text
		if value.Null {
			label = "NULL"
		} else if value.Kind == "text" {
			label = fmt.Sprintf("%q", truncateForDisplay(label, 24))
		} else {
			label = truncateForDisplay(label, 24)
		}
		if name == "__dbterm_rowid" {
			name = "rowid"
		}
		parts = append(parts, name+"="+label)
	}
	if len(parts) == 0 {
		// A keyless row has no human-readable stable key. Keep its fingerprint
		// short; the full values remain available in row details.
		hash := sha256.Sum256([]byte(row.Key))
		return fmt.Sprintf("row %x", hash[:6])
	}
	return truncateForDisplay(strings.Join(parts, " · "), 80)
}

func profilerReportName(name string, width int) string {
	if width < 5 {
		return ""
	}
	name = visibleResultText(name, false)
	fit := func(value string, cells int) string {
		if uniseg.StringWidth(value) <= cells {
			return value
		}
		g := uniseg.NewGraphemes(value)
		for g.Next() {
			cells -= g.Width()
			if cells < 1 {
				start, _ := g.Positions()
				return value[:start] + "…"
			}
		}
		return value
	}
	// Backup captions use quoted basenames. Keep both sides identifiable
	// rather than spending the entire width on the first timestamped file.
	if width >= 13 && strings.HasPrefix(name, `"`) && uniseg.StringWidth(name) > width {
		// New reports append a short ID after the final quote.
		if left, right, ok := strings.Cut(name[1:], `" → "`); ok && strings.Contains(right, `"`) {
			right = right[:strings.LastIndexByte(right, '"')]
			n := (width - 3) / 2
			return fit(left, n) + " → " + fit(right, width-3-n)
		}
	}
	return fit(name, width)
}

func profilerReportFooterText(width int) string {
	full := " [yellow]/[-] Find table  │  [yellow]F[-] Kind  │  [yellow]A[-] All  │  [yellow]Tab[-] Panel  │  [yellow][ / ][-] Page  │  [yellow]Home/End[-] First/last  │  [yellow]Enter[-] Row detail  │  [yellow]Esc[-] Back "
	short := " [yellow]/[-] Table  [yellow]F[-] Kind  [yellow]A[-] All  [yellow]Tab[-] Panel  [yellow][ / ][-] Page  [yellow]Home/End[-]  [yellow]Enter[-] Detail  [yellow]Esc[-] Back "
	minimal := "[yellow]/[-] Find [yellow]F[-] Kind [yellow]A[-] All [yellow]Tab[-] [yellow][ / ][-] Page [yellow]Home/End[-] [yellow]Enter[-] Row [yellow]Esc[-]"
	return footerTextThatFits(width, full, short, minimal, "[yellow]/[-] Find [yellow]F[-] Kind [yellow]Tab[-] [yellow][ / ][-] [yellow]Enter[-] [yellow]Esc[-]")
}

func profilerTableMarker(summary profiler.TableSummary) string {
	if summary.SchemaChanged {
		return "[#cba6f7]Δ[-]"
	}
	if summary.Updated > 0 || (summary.Inserted > 0 && summary.Deleted > 0) {
		return "[yellow]~[-]"
	}
	if summary.Inserted > 0 {
		return "[green]+[-]"
	}
	return "[red]-[-]"
}

func profilerDiffStyle(kind profiler.DiffKind) (tcell.Color, tcell.Color, string) {
	switch kind {
	case profiler.DiffInserted:
		return green, insertRowBG, "+ inserted"
	case profiler.DiffDeleted:
		return red, deleteRowBG, "- deleted"
	default:
		return yellow, updateRowBG, "~ updated"
	}
}

func profilerKindCount(s profiler.TableSummary, kind profiler.DiffKind) int64 {
	switch kind {
	case profiler.DiffUpdated:
		return s.Updated
	case profiler.DiffInserted:
		return s.Inserted
	case profiler.DiffDeleted:
		return s.Deleted
	}
	return s.Inserted + s.Updated + s.Deleted
}

func profilerDiffPreview(row profiler.DiffRow, keys []string) string {
	names := row.ChangedColumns
	if row.Kind != profiler.DiffUpdated {
		values := row.After
		if row.Kind == profiler.DiffDeleted {
			values = row.Before
		}
		names = make([]string, 0, len(values))
		for name := range values {
			if !slices.Contains(keys, name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return "Key only"
		}
	}
	parts := make([]string, 0, 2)
	for _, name := range names {
		before := profilerDetailValue(row.Before[name], row.Before, name)
		after := profilerDetailValue(row.After[name], row.After, name)
		label := resultValuePreview(name, 24) + ": "
		switch row.Kind {
		case profiler.DiffInserted:
			parts = append(parts, label+resultValuePreview(after, 24))
		case profiler.DiffDeleted:
			parts = append(parts, label+resultValuePreview(before, 24))
		default:
			l, r := row.Before[name], row.After[name]
			if before == after && l.Kind != r.Kind {
				before, after = l.Kind+" "+before, r.Kind+" "+after
			} else if before == after && l.Type != r.Type {
				before, after = l.Type+" "+before, r.Type+" "+after
			}
			parts = append(parts, label+resultValuePreview(before, 18)+" → "+resultValuePreview(after, 18))
		}
		if len(parts) == 2 {
			break
		}
	}
	if len(names) > 2 {
		parts = append(parts, fmt.Sprintf("+%d more", len(names)-2))
	}
	return strings.Join(parts, "  │  ")
}
