package ui

import (
	"context"
	"slices"

	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

func (a *App) applyProfilerHighlightsToResults(table string) {
	if a == nil || a.results == nil || a.profilerStore == nil || a.profilerAnchorID == "" {
		return
	}
	for row := 1; row < a.results.GetRowCount(); row++ {
		for col := 0; col < a.results.GetColumnCount(); col++ {
			cell := a.results.GetCell(row, col)
			if cell == nil {
				continue
			}
			if ref, ok := cell.GetReference().(resultCellReference); ok && ref.profilerKind != "" {
				ref.profilerKind, ref.profilerCell = "", false
				cell.SetReference(ref)
				a.restoreProfilerCellStyle(cell, row)
			}
		}
	}
	summary, ok := a.profilerTableChanges[table]
	keys := summary.KeyColumns
	if !ok || len(keys) == 0 || summary.KeyKind == profiler.KeyFullRow || summary.KeyKind == profiler.KeyRowID {
		return
	}
	names := make([]string, a.results.GetColumnCount())
	for col := range names {
		names[col] = a.resultColumnName(col)
	}
	indexes := make([]int, len(keys))
	for i, key := range keys {
		indexes[i] = slices.Index(names, key)
		if indexes[i] < 0 {
			return
		}
	}
	// Keep only the keys. The catalog matches their exact stored types and
	// returns row offsets, so no display-string or binary conversions are needed.
	types := make([]string, len(keys))
	values := make([][]any, a.currentResultRowCount())
	for i := range values {
		values[i] = make([]any, len(keys))
		for j, col := range indexes {
			cell := a.results.GetCell(i+1, col)
			if cell == nil {
				return
			}
			ref, ok := cell.GetReference().(resultCellReference)
			if !ok {
				return
			}
			if !ref.isNull {
				values[i][j] = ref.rawValue
			}
			if a.pageProjection != nil && col < len(a.pageProjection.types) {
				// Legacy remote keys used driver metadata. An HTTP column can
				// be untyped even if the first cell is displayed as a BLOB.
				types[j] = a.pageProjection.types[col]
			} else if types[j] == "" {
				types[j] = ref.databaseType
			}
		}
	}
	highlights, err := a.profilerStore.HighlightsForValues(context.Background(), a.profilerAnchorID, table, keys, types, values)
	if err != nil {
		return
	}
	for _, change := range highlights {
		row := change.Index + 1
		changed := make(map[string]bool, len(change.ChangedColumns))
		for _, name := range change.ChangedColumns {
			changed[name] = true
		}
		for col, name := range names {
			cell := a.results.GetCell(row, col)
			if cell == nil {
				continue
			}
			ref, ok := cell.GetReference().(resultCellReference)
			if !ok {
				continue
			}
			ref.profilerKind = string(change.Kind)
			ref.profilerCell = changed[name]
			cell.SetReference(ref)
			a.restoreProfilerCellStyle(cell, row)
		}
	}
}

func (a *App) restoreProfilerCellStyle(cell *tview.TableCell, row int) {
	if cell == nil {
		return
	}
	ref, _ := cell.GetReference().(resultCellReference)
	switch profiler.DiffKind(ref.profilerKind) {
	case profiler.DiffInserted:
		cell.SetBackgroundColor(insertRowBG)
	case profiler.DiffUpdated:
		if ref.profilerCell {
			cell.SetBackgroundColor(updateCellBG)
		} else {
			cell.SetBackgroundColor(updateRowBG)
		}
	default:
		cell.SetBackgroundColor(resultRowBackground(row))
	}
}
