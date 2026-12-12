package ui

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SCKelemen/unicode/v6/uax29"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const pageRowDetails = "row_details"

// showRowDetail inspects a snapshot of the loaded row without querying the
// database or sending a whole large value through the terminal renderer.
func (a *App) showRowDetail(row int) {
	if !a.isSelectableResultRow(row) {
		return
	}

	fields := tview.NewList().ShowSecondaryText(false).
		SetMainTextColor(text).SetSelectedTextColor(crust).
		SetSelectedBackgroundColor(blue).SetHighlightFullLine(true).SetSelectedFocusOnly(true)
	fields.SetBorder(true).SetTitle(" Columns ").SetTitleColor(mauve).
		SetBorderColor(surface1).SetBackgroundColor(mantle)
	fieldNames := make([]string, a.results.GetColumnCount())
	cells := make([]resultCellReference, len(fieldNames))
	for i := range fieldNames {
		fieldNames[i] = a.resultColumnName(i)
		fields.AddItem(" "+tview.Escape(truncateForDisplay(fieldNames[i], 100)), "", 0, nil)
		cell := a.results.GetCell(row, i)
		if ref, ok := cell.GetReference().(resultCellReference); ok {
			cells[i] = ref
		} else {
			cells[i].value = tview.Unescape(cell.Text)
		}
	}

	view := tview.NewTextView().SetTextColor(text).SetWrap(true).SetWordWrap(false)
	view.SetBorder(true).SetBorderColor(surface1).SetTitleColor(teal).
		SetBorderPadding(1, 0, 1, 1).SetBackgroundColor(bg)
	footer := tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetTextColor(text)
	footer.SetBackgroundColor(crust)

	footerWidth, _ := a.getScreenSize()
	var footerMessage string
	setFooter := func(message string) {
		footerMessage = message
		footer.SetText(rowDetailFooterText(footerWidth-2) + "\n " + message)
	}
	fields.SetFocusFunc(func() {
		fields.SetBorderColor(blue)
		view.SetBorderColor(surface1)
	})
	view.SetFocusFunc(func() {
		fields.SetBorderColor(surface1)
		view.SetBorderColor(blue)
	})
	starts, page, end := []int{0}, 0, 0
	render := func() {
		col := fields.GetCurrentItem()
		cell := cells[col]
		start := starts[page]
		var content, kind string
		content, kind, end = resultCellPage(cell, start)
		title := " " + tview.Escape(truncateForDisplay(fieldNames[col], 24))
		if kind != "" {
			title += " · " + tview.Escape(kind)
		}
		if len(cell.value) > 0 && !cell.isNull {
			title += fmt.Sprintf(" · bytes %d–%d/%d", start+1, end, len(cell.value))
		}
		view.SetTitle(title + " ")
		view.SetText(content).ScrollToBeginning()
		setFooter("")
	}
	_, selectedColumn := a.results.GetSelection()
	fields.SetCurrentItem(clamp(selectedColumn, 0, len(fieldNames)-1))
	fields.SetChangedFunc(func(_ int, _, _ string, _ rune) {
		starts, page = starts[:1], 0
		render()
	})
	render()

	handleInput := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyEnter, tcell.KeyCtrlC:
			a.pages.RemovePage(pageRowDetails)
			a.pages.ShowPage("main")
			a.setFocusWithColor(a.results)
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			if fields.HasFocus() {
				a.app.SetFocus(view)
			} else {
				a.app.SetFocus(fields)
			}
			return nil
		}
		col := fields.GetCurrentItem()
		cell := cells[col]
		key, _ := plainShortcutRune(event)
		switch key {
		case '[':
			if page > 0 {
				page--
				render()
			}
		case ']':
			if !cell.isNull && end < len(cell.value) {
				if page+1 == len(starts) {
					starts = append(starts, end)
				}
				page++
				render()
			}
		case 'c':
			value, name, isNull := cell.value, "Full value", cell.isNull
			if event.Rune() == 'C' {
				value, name, isNull = fieldNames[col], "Column name", false
			}
			setFooter(name + " copied in dbterm")
			a.copyValueAsync(value, func(err error) {
				if err == nil {
					setFooter(name + " copied to clipboard")
				} else {
					setFooter(name + " copied in dbterm (system clipboard unavailable)")
				}
			})
			a.copiedCellIsNull = isNull
		default:
			return event
		}
		return nil
	}
	fields.SetInputCapture(handleInput)
	view.SetInputCapture(handleInput)

	// Stack the field selector above the value on narrow terminals.
	const inspectorSplitWidth = 84
	panels := tview.NewGrid().SetRows(-1, -2).SetColumns(-1, -3).
		AddItem(fields, 0, 0, 1, 2, 0, 0, true).
		AddItem(fields, 0, 0, 2, 1, 0, inspectorSplitWidth, true).
		AddItem(view, 1, 0, 1, 2, 0, 0, false).
		AddItem(view, 0, 1, 2, 1, 0, inspectorSplitWidth, false)
	inspector := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(panels, 0, 1, true).AddItem(footer, 2, 0, false)
	inspector.SetBorder(true).SetBorderColor(surface1).SetTitleColor(mauve).
		SetTitle(fmt.Sprintf(" Row Inspector · row %d on this page ", row))
	inspector.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if width != footerWidth {
			footerWidth = width
			setFooter(footerMessage)
		}
		return x + 1, y + 1, max(0, width-2), max(0, height-2)
	})

	a.pages.AddAndSwitchToPage(pageRowDetails, inspector, true)
	a.app.SetFocus(fields)
}

func rowDetailFooterText(width int) string {
	full := " [yellow]Tab[-] Columns / value  │  [yellow][ / ][-] Page  │  [yellow]C[-] Copy value  │  [yellow]Shift+C[-] Name  │  [yellow]Esc[-] Back"
	short := " [yellow]Tab[-] Pane  │  [yellow][ / ][-] Page  │  [yellow]C[-] Copy  │  [yellow]Esc[-] Back"
	minimal := " [yellow]Tab[-] Pane │ [yellow][ / ][-] Page │ [yellow]C[-] Copy │ [yellow]Esc[-] Back"
	return footerTextThatFits(width, full, short, minimal)
}

func resultCellPage(cell resultCellReference, start int) (content, kind string, end int) {
	kind = normalizedDatabaseType(cell.databaseType)
	if cell.isNull {
		return "NULL (SQL)", kind, 0
	}
	if raw, ok := cell.rawValue.([]byte); ok && !databaseByteValueIsText(cell.databaseType) {
		if len(raw) == 0 {
			return "Empty BLOB (0 bytes)", "BLOB", 0
		}
		const binaryPageSize = 128
		end = min(start+binaryPageSize, len(raw))
		var lines strings.Builder
		for i := start; i < end; i += 16 {
			fmt.Fprintf(&lines, "%08x  % x\n", i, raw[i:min(i+16, end)])
		}
		return strings.TrimSuffix(lines.String(), "\n"), "BLOB (hex)", end
	}
	if cell.value == "" {
		return `"" (empty text)`, kind, 0
	}
	content, end = valueTextPage(cell.value, start)
	// Prefer a complete line when there is a nearby newline. Keep advancing
	// through long single lines by the normal bounded window.
	if end < len(cell.value) {
		if lineEnd := strings.LastIndexByte(content, '\n') + 1; lineEnd > len(content)/2 {
			content, end = content[:lineEnd], start+lineEnd
		}
	}
	return visibleResultText(content, true), kind, end
}

func visibleResultText(value string, multiline bool) string {
	start := strings.IndexFunc(value, func(r rune) bool {
		return r == utf8.RuneError || unicode.IsControl(r) || (!multiline && (r == '\u2028' || r == '\u2029'))
	})
	if start < 0 {
		return value
	}
	var display strings.Builder
	display.WriteString(value[:start])
	value = value[start:]
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
		switch {
		case multiline && r == '\r' && len(value) > size && value[size] == '\n':
			// Render CRLF as a newline while retaining the original value.
		case r == utf8.RuneError && size == 1:
			display.WriteString(`\x` + hex.EncodeToString([]byte{value[0]}))
		case (unicode.IsControl(r) && (!multiline || r != '\n')) ||
			(!multiline && (r == '\u2028' || r == '\u2029')):
			quoted := strconv.QuoteRune(r)
			display.WriteString(quoted[1 : len(quoted)-1])
		default:
			display.WriteString(value[:size])
		}
		value = value[size:]
	}
	return display.String()
}

// Bound the input to the renderer. A soft grapheme limit keeps normal text
// readable; the hard byte limit also bounds a single huge combining sequence.
func valueTextPage(value string, start int) (string, int) {
	start = max(0, min(start, len(value)))
	end := min(start+4096, len(value))
	for end < len(value) && end > start && !utf8.RuneStart(value[end]) {
		end--
	}
	if end == start && start < len(value) {
		// Malformed continuation bytes still need to remain reachable.
		end = min(start+4096, len(value))
	}
	preview, truncated := resultTextPreview(value[start:end], 259)
	if truncated {
		return preview[:len(preview)-3], start + len(preview) - 3
	}
	if end < len(value) {
		// Look past the byte cap to distinguish a real boundary from the
		// artificial end of the window. An oversized cluster must still advance.
		_, lookaheadSize := utf8.DecodeRuneInString(value[end:])
		window := value[start : end+lookaheadSize]
		if utf8.ValidString(window) {
			boundaries := uax29.FindGraphemeBreaks(window)
			if boundary := boundaries[len(boundaries)-2]; boundary > 0 {
				end = start + boundary
			}
		}
	}
	return value[start:end], end
}
