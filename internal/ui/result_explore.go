package ui

import (
	"context"
	"fmt"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

const (
	pageResultFind = "resultFind"
	loadedBlobKind = "BLOB"
)

func (a *App) showResultFind() {
	if !a.hasResultDataRows() {
		a.flashStatus("[yellow]No loaded rows to search[-]", 0, 2*time.Second)
		return
	}
	a.clearResultColumnSearch()
	input := tview.NewInputField().SetText(a.resultFind).
		SetLabel(" Find  ").SetFieldBackgroundColor(surface0).SetFieldTextColor(text).
		SetPlaceholder("Text anywhere in a value").SetAcceptanceFunc(tview.InputFieldMaxLength(256))
	input.SetBorder(true).SetTitle(" Loaded cells · Enter find · Esc back ").SetBorderColor(blue)
	input.SetDoneFunc(func(key tcell.Key) {
		if key != tcell.KeyEnter && key != tcell.KeyEscape {
			return
		}
		a.pages.RemovePage(pageResultFind)
		a.setFocusWithColor(a.results)
		if key == tcell.KeyEnter {
			a.resultFind = input.GetText()
			if a.resultFind != "" {
				a.findLoadedCell(false)
			} else {
				a.updateStatusBar("", a.currentResultRowCount())
			}
		}
	})
	width, _ := a.modalSize(44, 76, 3, 3)
	grid := tview.NewGrid().SetColumns(0, width, 0).SetRows(0, 3, 0).
		AddItem(input, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage(pageResultFind, grid, true, true)
	a.app.SetFocus(input)
}

func (a *App) findLoadedCell(reverse bool) {
	if a.resultFind == "" {
		a.showResultFind()
		return
	}
	matcher := newCellMatcher(a.resultFind)
	row, col := a.results.GetSelection()
	cols, rows := a.results.GetColumnCount(), a.currentResultRowCount()
	total := cols * rows
	pos, step := (row-1)*cols+col, 1
	if reverse {
		step = -1
	}
	if row == 0 {
		pos = -1
		if reverse {
			pos = 0
		}
	}
	publish := func(pos int) {
		if pos < 0 {
			a.flashStatus("[yellow]No match in loaded rows · Ctrl+F to change text[-]", rows, 2*time.Second)
			return
		}
		r, c := pos/cols+1, pos%cols
		a.results.Select(r, c)
		a.flashStatus(fmt.Sprintf("[green]Found · row %d · column %d[-]  n/N repeat", r, c+1), rows, 1500*time.Millisecond)
	}
	// Keep ordinary searches synchronous, including the first match on huge
	// pages. For a long scan only copy immutable string headers to the worker.
	budget := 512 << 10
	for i := range total {
		pos = (pos + step + total) % total
		value := resultCellIdentity(a.results.GetCell(pos/cols+1, pos%cols)).value
		budget -= len(value)
		if budget < 0 {
			values := make([]string, total-i)
			for j := range values {
				index := (pos + step*j + total) % total
				values[j] = resultCellIdentity(a.results.GetCell(index/cols+1, index%cols)).value
			}
			ctx, cancel := context.WithCancel(context.Background())
			token := a.showLoadingModal("Searching loaded cells", withLoadingCancel("Esc cancels", cancel),
				func(opts *loadingModalOptions) { opts.delay = 100 * time.Millisecond })
			generation, needle := a.currentResultGeneration(), a.resultFind
			go func() {
				defer cancel()
				match := -1
				for j, value := range values {
					if ctx.Err() != nil {
						break
					}
					if matcher.contains(ctx, value) {
						match = (pos + step*j + total) % total
						break
					}
				}
				if ctx.Err() != nil {
					return // Esc already closed the loader and restored focus.
				}
				a.queueUpdateDraw(func() {
					if a.finishLoadingModal(token) && a.currentResultGeneration() == generation && a.resultFind == needle {
						publish(match)
					}
				})
			}()
			return
		}
		if matcher.contains(context.Background(), value) {
			publish(pos)
			return
		}
	}
	publish(-1)
}

// Literal Unicode simple folding, including cycles such as K/k/K and Σ/σ/ς.
// The prefix table keeps even repetitive documents linear without allocating
// a lowercased copy of each value.
type cellMatcher struct {
	needle []rune
	prefix []int
	ascii  *[128]uint64
}

func foldCellRune(r rune) rune {
	if r < 128 {
		if r >= 'a' && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}

func newCellMatcher(needle string) cellMatcher {
	runes := []rune(needle)
	if len(needle) > 0 && len(needle) <= 64 && isASCIIString(needle) {
		// Shift-And: bit i in the mask denotes a match at needle position
		// i. A single word tracks all viable prefixes even on repeated text.
		var masks [128]uint64
		for i, r := range runes {
			masks[foldCellRune(r)] |= 1 << i
		}
		for r := 'a'; r <= 'z'; r++ {
			masks[r] = masks[foldCellRune(r)]
		}
		return cellMatcher{needle: runes, ascii: &masks}
	}
	prefix := make([]int, len(runes))
	for i, r := range runes {
		runes[i] = foldCellRune(r)
		if i > 0 {
			j := prefix[i-1]
			for j > 0 && runes[j] != runes[i] {
				j = prefix[j-1]
			}
			if runes[j] == runes[i] {
				j++
			}
			prefix[i] = j
		}
	}
	return cellMatcher{needle: runes, prefix: prefix}
}

func (m cellMatcher) contains(ctx context.Context, value string) bool {
	if m.ascii != nil {
		var state uint64
		last := uint64(1) << (len(m.needle) - 1)
		checkAt := 64 << 10
		for i, r := range value {
			if i >= checkAt {
				if ctx.Err() != nil {
					return false
				}
				checkAt += 64 << 10
			}
			if r >= 128 {
				r = foldCellRune(r) // e.g. K and ſ also match ASCII
				if r >= 128 {
					state = 0
					continue
				}
			}
			state = (state<<1 | 1) & m.ascii[r]
			if state&last != 0 {
				return true
			}
		}
		return false
	}
	if len(m.needle) == 0 {
		return true
	}
	matched, checkAt := 0, 64<<10
	for i, r := range value {
		if i >= checkAt {
			if ctx.Err() != nil {
				return false
			}
			checkAt += 64 << 10
		}
		r = foldCellRune(r)
		for matched > 0 && m.needle[matched] != r {
			matched = m.prefix[matched-1]
		}
		if m.needle[matched] == r {
			matched++
			if matched == len(m.needle) {
				return true
			}
		}
	}
	return false
}

func (a *App) compareLoadedRows() {
	rows := a.selectedResultRows()
	cursor, _ := a.results.GetSelection()
	if len(rows) == 1 && cursor != rows[0] && a.isSelectableResultRow(cursor) {
		rows = append(rows, cursor)
	}
	if len(rows) != 2 {
		a.flashStatus("[yellow]Space mark one row · move to another · D compare[-]", a.currentResultRowCount(), 2500*time.Millisecond)
		return
	}
	diff := profiler.DiffRow{Kind: profiler.DiffUpdated, Before: map[string]profiler.Value{}, After: map[string]profiler.Value{}}
	digits := len(fmt.Sprint(a.results.GetColumnCount()))
	for col := 0; col < a.results.GetColumnCount(); col++ {
		// Ordinals distinguish duplicate labels in SELECTs and preserve order.
		label := fmt.Sprintf("%0*d %s", digits, col+1, a.resultColumnName(col))
		for side, values := range []map[string]profiler.Value{diff.Before, diff.After} {
			cell := a.results.GetCell(rows[side], col)
			value := resultCellIdentity(cell)
			ref, _ := cell.GetReference().(resultCellReference)
			kind := fmt.Sprintf("%T", ref.rawValue)
			if _, bytes := ref.rawValue.([]byte); bytes && !databaseByteValueIsText(ref.databaseType) {
				kind = loadedBlobKind
			}
			values[label] = profiler.Value{Text: value.value, Null: value.kind == signatureNull, Kind: kind}
		}
		if diff.Before[label] != diff.After[label] {
			diff.ChangedColumns = append(diff.ChangedColumns, label)
		}
	}
	a.showDiffDetail(diff, fmt.Sprintf("ROW %d", rows[0]), fmt.Sprintf("ROW %d", rows[1]),
		fmt.Sprintf("Compare · %d/%d different", len(diff.ChangedColumns), len(diff.Before)))
}
