package ui

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/database"
)

const (
	pageRowCopy = "rowCopy"
	rowCopyMax  = 1 << 20
)

var errRowCopySize = errors.New("copy exceeds 1 MiB; select fewer rows or use CSV export")

type rowCopyData struct {
	headers []string
	rows    [][]*string // nil is SQL NULL; strings preserve numeric precision.
}

func (a *App) rowCopySnapshot() (rowCopyData, error) {
	rows := a.selectedResultRows()
	if len(rows) == 0 {
		current, _ := a.results.GetSelection()
		if !a.isSelectableResultRow(current) {
			return rowCopyData{}, errors.New("select a data row to copy")
		}
		rows = []int{current}
	}
	headers := make([]string, a.results.GetColumnCount())
	remaining := rowCopyMax
	for i := range headers {
		headers[i] = a.resultColumnName(i)
		remaining -= len(headers[i])
	}
	data := rowCopyData{headers: headers}
	for _, r := range rows {
		values := make([]*string, len(headers))
		for c := range headers {
			cell := a.results.GetCell(r, c)
			entry := resultCellIdentity(cell)
			remaining -= len(entry.value) + 1
			if remaining < 0 {
				return rowCopyData{}, errRowCopySize
			}
			if entry.kind == signatureNull {
				continue
			}
			ref, _ := cell.GetReference().(resultCellReference)
			_, bytes := ref.rawValue.([]byte)
			if (bytes && !databaseByteValueIsText(ref.databaseType)) || !utf8.ValidString(entry.value) || strings.IndexByte(entry.value, 0) >= 0 {
				entry.value = "0x" + hex.EncodeToString([]byte(entry.value))
			}
			values[c] = &entry.value
		}
		data.rows = append(data.rows, values)
	}
	return data, nil
}

var markdownCellEscape = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r\n", "<br>", "\r", "<br>", "\n", "<br>")

func (d rowCopyData) format(name string) (string, error) {
	var b strings.Builder
	writer := csv.NewWriter(&b)
	write := func(row []string) {
		if name == "CSV" {
			_ = writer.Write(row)
			return
		}
		b.WriteString("|")
		for _, s := range row {
			b.WriteString(" " + markdownCellEscape.Replace(html.EscapeString(s)) + " |")
		}
		b.WriteByte('\n')
	}
	var keys [][]byte
	if name == "JSON" {
		for _, key := range database.UniqueColumnNames(d.headers) {
			encoded, err := json.Marshal(key)
			if err != nil {
				return "", err
			}
			keys = append(keys, encoded)
		}
		b.WriteString("[\n")
	} else {
		write(d.headers)
		if name == "Markdown" {
			b.WriteString("|" + strings.Repeat(" --- |", len(d.headers)) + "\n")
		}
	}
	for i, row := range d.rows {
		if name == "JSON" {
			if i != 0 {
				b.WriteString(",\n")
			}
			// Emit fields in grid order, including disambiguated aliases.
			b.WriteString("  {\n")
			for j, key := range keys {
				if j > 0 {
					b.WriteString(",\n")
				}
				b.WriteString("    ")
				b.Write(key)
				b.WriteString(": ")
				encoded, err := json.Marshal(row[j])
				if err != nil {
					return "", err
				}
				b.Write(encoded)
				if b.Len() > rowCopyMax {
					return "", errRowCopySize
				}
			}
			b.WriteString("\n  }")
		} else {
			values := make([]string, len(row))
			for j, v := range row {
				if v == nil {
					values[j] = "NULL"
				} else {
					values[j] = *v
				}
			}
			write(values)
		}
		if b.Len() > rowCopyMax {
			return "", errRowCopySize
		}
	}
	writer.Flush()
	if name == "JSON" {
		b.WriteString("\n]\n")
	}
	if b.Len() > rowCopyMax {
		return "", errRowCopySize
	}
	return b.String(), nil
}

func (a *App) showRowCopy() {
	data, err := a.rowCopySnapshot()
	if err != nil {
		a.flashStatus("[yellow]"+err.Error()+"[-]", a.currentResultRowCount(), 2*time.Second)
		return
	}
	list := tview.NewList().ShowSecondaryText(false).SetSelectedBackgroundColor(blue).SetSelectedTextColor(crust)
	list.SetBackgroundColor(mantle)
	preview := tview.NewTextView().SetWordWrap(false).SetTextColor(text)
	preview.SetBorder(true).SetBorderColor(surface1).SetBackgroundColor(bg)
	for _, label := range []string{"JSON", "CSV", "Markdown"} {
		list.AddItem(label, "", 0, nil)
	}
	var output, shown string
	update := func(_ int, label, _ string, _ rune) {
		shown = label
		output, err = data.format(label)
		preview.SetTitle(fmt.Sprintf(" %s preview · %d B ", label, len(output)))
		if err != nil {
			preview.SetText(err.Error())
			return
		}
		content, end := valueTextPage(output, 0)
		if end < len(output) {
			content += "\n…"
		}
		preview.SetText(content).ScrollToBeginning()
	}
	list.SetChangedFunc(update)
	update(0, "JSON", "", 0)
	closeDialog := func() {
		a.pages.RemovePage(pageRowCopy)
		a.setFocusWithColor(a.results)
	}
	list.SetDoneFunc(closeDialog)
	preview.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			closeDialog()
		} else {
			a.app.SetFocus(list)
		}
	})
	list.SetSelectedFunc(func(i int, label, _ string, _ rune) {
		// tview calls Selected before Changed on a mouse click.
		if label != shown {
			update(i, label, "", 0)
		}
		if err != nil {
			return
		}
		closeDialog()
		a.copyValueAsync(output, func(err error) {
			message := "[green]Copied " + label + "[-]"
			if err != nil {
				message = "[yellow]Copied " + label + " inside dbterm · system clipboard unavailable[-]"
			}
			a.flashStatus(message, a.currentResultRowCount(), 2*time.Second)
		})
	})
	body := tview.NewFlex().AddItem(list, 13, 0, true).AddItem(preview, 0, 1, false)
	body.SetBorder(true).SetTitleColor(mauve).SetBorderColor(blue).
		SetTitle(fmt.Sprintf(" Copy rows · %d · Enter copy · Esc back ", len(data.rows)))
	w, h := a.modalSize(60, 106, 10, 25)
	grid := tview.NewGrid().SetColumns(0, w, 0).SetRows(0, h, 0).AddItem(body, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage(pageRowCopy, grid, true, true)
	a.app.SetFocus(list)
}
