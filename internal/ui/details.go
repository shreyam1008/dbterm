package ui

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SCKelemen/unicode/v6/uax29"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	pageRowDetails     = "row_details"
	maxInspectJSONSize = 16 << 10
)

// showRowDetail inspects a snapshot of the loaded row without querying the
// database or sending a whole large value through the terminal renderer.
func (a *App) showRowDetail(row int) {
	if !a.isSelectableResultRow(row) {
		return
	}

	fields := tview.NewList().ShowSecondaryText(false).
		SetMainTextColor(text).SetSelectedTextColor(crust).
		SetSelectedBackgroundColor(blue).SetHighlightFullLine(true)
	fields.SetBorder(true).SetTitle(" Columns ").SetTitleColor(mauve).
		SetBorderColor(surface1).SetBackgroundColor(mantle)
	grid, generation := a.results, a.currentResultGeneration()
	rowCount := a.currentResultRowCount()
	fieldNames := make([]string, grid.GetColumnCount())
	for i := range fieldNames {
		fieldNames[i] = a.resultColumnName(i)
		fields.AddItem(" "+tview.Escape(resultValuePreview(fieldNames[i], 100)), "", 0, nil)
	}

	view := tview.NewTextView().SetTextColor(text).SetWrap(true).SetWordWrap(false)
	view.SetBorder(true).SetBorderColor(surface1).SetTitleColor(teal).
		SetBorderPadding(1, 0, 1, 1).SetBackgroundColor(bg)
	footer := tview.NewTextView().SetDynamicColors(true).SetRegions(true).SetWrap(false).SetTextColor(text)
	footer.SetBackgroundColor(crust)

	// Stack the field selector above the value on narrow terminals.
	const inspectorSplitWidth = 84
	panels := tview.NewGrid().SetRows(-1, -2).SetColumns(-1, -3).
		AddItem(fields, 0, 0, 1, 2, 0, 0, true).
		AddItem(fields, 0, 0, 2, 1, 0, inspectorSplitWidth, true).
		AddItem(view, 1, 0, 1, 2, 0, 0, false).
		AddItem(view, 0, 1, 2, 1, 0, inspectorSplitWidth, false)
	inspector := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(panels, 0, 1, true).AddItem(footer, 2, 0, false)
	inspector.SetBorder(true).SetBorderColor(surface1).SetTitleColor(mauve)
	fields.SetFocusFunc(func() {
		fields.SetSelectedTextColor(crust).SetSelectedBackgroundColor(blue)
		fields.SetBorderColor(blue)
		view.SetBorderColor(surface1)
	})
	view.SetFocusFunc(func() {
		fields.SetSelectedTextColor(blue).SetSelectedBackgroundColor(surface0)
		fields.SetBorderColor(surface1)
		view.SetBorderColor(blue)
	})

	// A query already in flight when this opened can replace the cells in the
	// same table without another generation change. Keep the inspected row
	// readable, but don't cross into or move the cursor of its replacement.
	cells := make([]resultCellReference, len(fieldNames))
	var anchor *tview.TableCell
	sameResults := func() bool {
		return a.results == grid && a.currentResultGeneration() == generation &&
			grid.GetCell(row, 0) == anchor && grid.GetRowCount() == rowCount+1 &&
			grid.GetColumnCount() == len(fieldNames)
	}

	_, col := grid.GetSelection()
	fields.SetCurrentItem(clamp(col, 0, len(fieldNames)-1))
	var display resultCellReference
	var jsonSource string
	var pretty bool
	starts, page, end := []int{0}, 0, 0
	footerWidth, _ := a.getScreenSize()
	setStatus := func(message string) {
		title := fmt.Sprintf(" Row Inspector · %d/%d loaded ", row, rowCount)
		if message != "" {
			title = footerTextThatFits(footerWidth-2, title+"· "+message+" ",
				fmt.Sprintf(" %d/%d · %s ", row, rowCount, message), " "+message+" ")
		}
		inspector.SetTitle(title)
	}
	canAdvance := func() bool { return !display.isNull && end < len(display.value) }
	updateFooter := func() {
		width := footerWidth - 2
		footer.SetText(rowDetailFooterText(width) + "\n" +
			rowDetailValueFooterText(width, page > 0 || canAdvance(), jsonSource != "", pretty))
	}
	inspector.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if width != footerWidth {
			footerWidth = width
			updateFooter()
		}
		return x + 1, y + 1, max(0, width-2), max(0, height-2)
	})
	render := func() {
		start := starts[page]
		var content, kind string
		content, kind, end = resultCellPage(display, start)
		title := " " + tview.Escape(resultValuePreview(fieldNames[col], 24))
		units := "bytes"
		if pretty {
			title, units = " Pretty JSON ·"+title, "view bytes"
		} else if kind != "" {
			title += " · " + tview.Escape(kind)
		}
		if len(display.value) > 0 && !display.isNull {
			title += fmt.Sprintf(" · %s %d–%d/%d", units, start+1, end, len(display.value))
		}
		view.SetTitle(title + " ")
		view.SetText(content).ScrollToBeginning()
		setStatus("")
		updateFooter()
	}
	firstPage := func() {
		starts, page = starts[:1], 0
		render()
	}
	selectField := func(index int) {
		col = index
		display, pretty = cells[col], false
		jsonSource = rowDetailJSONSource(display)
		firstPage()
	}
	fields.SetChangedFunc(func(index int, _, _ string, _ rune) {
		// Mouse changes fire before List updates GetCurrentItem.
		selectField(index)
	})
	selectRow := func(index int) {
		row = index
		anchor = grid.GetCell(row, 0)
		for i := range cells {
			cell := grid.GetCell(row, i)
			ref, ok := cell.GetReference().(resultCellReference)
			if !ok {
				ref.value = tview.Unescape(cell.Text)
			}
			cells[i] = ref
		}
		selectField(fields.GetCurrentItem())
	}
	selectRow(row)

	run := func(action string) {
		switch action {
		case "back":
			if sameResults() {
				grid.Select(row, col)
			}
			a.pages.RemovePage(pageRowDetails)
			a.pages.ShowPage("main")
			a.setFocusWithColor(a.results)
		case "pane":
			if fields.HasFocus() {
				a.app.SetFocus(view)
			} else {
				a.app.SetFocus(fields)
			}
		case "prev", "next":
			switch {
			case !sameResults():
				setStatus("Results changed · Esc to return")
			case action == "prev" && row == 1:
				setStatus("First loaded row")
			case action == "next" && row == rowCount:
				setStatus("Last loaded row")
			case action == "prev":
				selectRow(row - 1)
			default:
				selectRow(row + 1)
			}
		case "earlier":
			if page > 0 {
				page--
				render()
			}
		case "later":
			if canAdvance() {
				if page+1 == len(starts) {
					starts = append(starts, end)
				}
				page++
				render()
			}
		case "format":
			if pretty {
				display, pretty = cells[col], false
			} else if len(display.value) > maxInspectJSONSize {
				setStatus("JSON formatting limit: 16 KiB")
				return
			} else if jsonSource == "" {
				setStatus("Not a JSON object or array")
				return
			} else if formatted, ok := prettyRowDetailJSON(jsonSource); ok {
				display.value, pretty = formatted, true
			} else {
				setStatus("JSON too deeply nested")
				return
			}
			firstPage()
		case "copy", "name":
			cell := cells[col]
			value, name, isNull := cell.value, "Full value", cell.isNull
			if action == "name" {
				value, name, isNull = fieldNames[col], "Column name", false
			}
			copiedRow, copiedCol := row, col
			setStatus(name + " copied in dbterm")
			a.copyValueAsync(value, func(err error) {
				if row != copiedRow || col != copiedCol {
					return
				}
				if err == nil {
					setStatus(name + " copied to clipboard")
				} else {
					setStatus(name + " copied in dbterm only")
				}
			})
			a.copiedCellIsNull = isNull
		}
	}
	bindActionBar(footer, run)
	shortcuts := map[rune]string{'p': "prev", 'n': "next", '[': "earlier", ']': "later", 'f': "format", 'c': "copy"}
	handleInput := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyEnter, tcell.KeyCtrlC:
			run("back")
		case tcell.KeyTab, tcell.KeyBacktab:
			run("pane")
		default:
			key, _ := plainShortcutRune(event)
			action := shortcuts[key]
			if action == "" {
				return event
			}
			if event.Rune() == 'C' {
				action = "name"
			}
			run(action)
		}
		return nil
	}
	fields.SetInputCapture(handleInput)
	view.SetInputCapture(handleInput)

	a.pages.AddAndSwitchToPage(pageRowDetails, inspector, true)
	a.app.SetFocus(fields)
}

func rowDetailFooterText(width int) string {
	rows := actionHint("prev", "P", "Prev row") + " │ " + actionHint("next", "N", "Next row")
	short := actionHint("prev", "P", "Prev") + "  " + actionHint("next", "N", "Next")
	pane, back := actionHint("pane", "Tab", "Pane"), actionHint("back", "Esc", "Back")
	return footerTextThatFits(width,
		" "+rows+" │ "+actionHint("pane", "Tab", "Columns / value")+" │ "+back,
		" "+rows+" │ "+pane+" │ "+back,
		" "+short+"  "+pane+"  "+back,
		" "+short+" "+back,
		` ["prev"][yellow]P[-][""]/["next"][yellow]N[-][""] Row  `+back, back)
}

func rowDetailValueFooterText(width int, paged, hasJSON, pretty bool) string {
	copyLabel, formatLabel, toggle := "Copy value", "Format JSON", "JSON"
	if pretty {
		copyLabel, formatLabel, toggle = "Copy raw", "Raw JSON", "Raw"
	}
	full := " " + actionHint("copy", "C", copyLabel)
	short := " " + actionHint("copy", "C", "Copy")
	if hasJSON {
		full += " │ " + actionHint("format", "F", formatLabel)
		short += "  " + actionHint("format", "F", toggle)
	}
	if paged {
		full += " │ " + actionHint("earlier", "[", "Prev page") + " │ " + actionHint("later", "]", "Next page")
		short += `  ["earlier"][yellow][[-][""] / ["later"][yellow]][-] Page[""]`
	}
	return footerTextThatFits(width, full+" │ "+actionHint("name", "Shift+C", "Copy name"),
		short+"  "+actionHint("name", "Shift+C", "Name"), full, short, actionHint("copy", "C", "Copy"))
}

// Reject large values before even trimming whitespace or converting to bytes.
func rowDetailJSONSource(cell resultCellReference) string {
	if cell.isNull || len(cell.value) > maxInspectJSONSize {
		return ""
	}
	if _, ok := cell.rawValue.([]byte); ok && !databaseByteValueIsText(cell.databaseType) {
		return ""
	}
	src := strings.Trim(cell.value, " \t\r\n")
	if len(src) == 0 || (src[0] != '{' && src[0] != '[') || !utf8.ValidString(src) || !json.Valid([]byte(src)) {
		return ""
	}
	return src
}

// Indentation can grow quadratically even for small, deeply nested documents.
// Check depth before expanding; Indent retains key order, escapes and numbers.
func prettyRowDetailJSON(src string) (string, bool) {
	decoder := json.NewDecoder(strings.NewReader(src))
	decoder.UseNumber()
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
			if depth > 32 {
				return "", false
			}
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(src), "", "  "); err != nil {
		return "", false
	}
	return out.String(), true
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
	// Most grid previews are printable ASCII. Skip that prefix without
	// decoding each byte or doing a Unicode property lookup.
	start := 0
	for start < len(value) && value[start] >= ' ' && value[start] < 0x7f {
		start++
	}
	if start == len(value) {
		return value
	}
	if value[start] >= utf8.RuneSelf {
		offset := strings.IndexFunc(value[start:], func(r rune) bool {
			return r == utf8.RuneError || unicode.IsControl(r) || (!multiline && (r == '\u2028' || r == '\u2029'))
		})
		if offset < 0 {
			return value
		}
		start += offset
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
