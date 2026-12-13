package ui

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

func TestLocalSortStableMixedPage(t *testing.T) {
	app := &App{results: newResultTable(), sortColumn: 1}
	app.results.SetCell(0, 0, tview.NewTableCell("ID").SetReference("id"))
	app.results.SetCell(0, 1, tview.NewTableCell("VALUE").SetReference("value"))
	for i, row := range []struct {
		id    string
		value any
	}{
		{"ten", "10"}, {"mixed", "1x"}, {"two", int64(2)},
		{"null1", nil}, {"upper", "Apple"}, {"twoAlt", " +02.00 "},
		{"lower", "apple"}, {"null2", nil}, {"literal", "NULL"},
		{"tenAgain", "10"}, {"empty", ""}, {"nan", "NaN"}, {"tenExp", "1.0E+1"},
	} {
		app.results.SetCell(i+1, 0, tview.NewTableCell(row.id))
		app.results.SetCell(i+1, 1, tview.NewTableCell("preview").SetReference(newResultCellReference(row.value, "")))
	}

	for _, tc := range []struct {
		asc  bool
		want []string
	}{
		{true, []string{"null1", "null2", "two", "twoAlt", "ten", "tenAgain", "tenExp", "empty", "mixed", "upper", "lower", "nan", "literal"}},
		{false, []string{"literal", "nan", "upper", "lower", "mixed", "empty", "ten", "tenAgain", "tenExp", "two", "twoAlt", "null1", "null2"}},
	} {
		app.sortAsc = tc.asc
		app.applySort()
		var got []string
		for r := 1; r < app.results.GetRowCount(); r++ {
			got = append(got, app.results.GetCell(r, 0).Text)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("ascending=%v: got %v, want %v", tc.asc, got, tc.want)
		}
		if app.sortMode != "page" || app.serverSortColumnName() != "" {
			t.Fatalf("local sort leaked into server order: %q", app.sortMode)
		}
	}
}

func TestLocalSortExactNumbers(t *testing.T) {
	ascending := []any{
		int64(-1 << 63), int64(-1<<63 + 1), "-2.1e1", "-20.99", "-.01",
		"-0", "1e-1000", ".005", "0.10", 1.234, int64(1 << 53), "9.0071992547409925e15",
		int64(1<<53 + 1), "18446744073709551614", []byte("18446744073709551615"),
	}
	app := &App{results: newResultTable(), sortColumn: 0, sortAsc: true}
	app.results.SetCell(0, 0, tview.NewTableCell("VALUE").SetReference("value"))
	for i, value := range ascending {
		ref := newResultCellReference(value, "NUMERIC")
		app.results.SetCell(len(ascending)-i, 0, tview.NewTableCell("preview").SetReference(ref))
	}
	app.applySort()
	for i, want := range ascending {
		cell := app.results.GetCell(i+1, 0)
		if got := resultExportCellText(cell); got != fullCellValue(want) {
			t.Errorf("row %d: got %q, want %q", i+1, got, fullCellValue(want))
		}
	}
}

func TestLocalSortKeepsDuplicateMarksAndRestylesRows(t *testing.T) {
	app := &App{results: newResultTable(), sortColumn: 1, sortAsc: true}
	app.results.SetCell(0, 0, tview.NewTableCell("LABEL").SetReference("label"))
	app.results.SetCell(0, 1, tview.NewTableCell("VALUE").SetReference("value"))
	var rows [4][2]*tview.TableCell
	for i, value := range []string{"2", "2", "1", "3"} {
		for c, raw := range []string{"same", value} {
			ref := newResultCellReference(raw, "")
			if value == "3" && c == 1 {
				ref.profilerKind, ref.profilerCell = string(profiler.DiffUpdated), true
			}
			rows[i][c] = tview.NewTableCell(raw).SetReference(ref).SetBackgroundColor(resultRowBackground(i + 1))
			app.results.SetCell(i+1, c, rows[i][c])
		}
	}
	app.setResultRowSelected(2, true) // only the second identical row
	app.applySort()
	if got := app.selectedResultRows(); !slices.Equal(got, []int{3}) {
		t.Fatalf("marked rows = %v, want [3]", got)
	}
	for i, source := range []int{2, 0, 1, 3} {
		for c, original := range rows[source] {
			cell := app.results.GetCell(i+1, c)
			if cell != original {
				t.Fatalf("cell (%d, %d) did not move with its row", i+1, c)
			}
			want := resultRowBackground(i + 1)
			if source == 1 {
				want = surface0
			} else if source == 3 && c == 1 {
				want = updateCellBG
			}
			if _, got, _ := cell.Style.Decompose(); got != want {
				t.Errorf("cell (%d, %d) background = %v, want %v", i+1, c, got, want)
			}
		}
	}
}

func BenchmarkLocalResultSort(b *testing.B) {
	const size = 1000
	var rows [size][3]*tview.TableCell
	for i, n := range rand.New(rand.NewPCG(1, 2)).Perm(size) {
		for col, value := range []any{int64(1<<53) + int64(n), "Customer " + strconv.Itoa(n), strconv.Itoa(n) + ".75"} {
			ref := newResultCellReference(value, "")
			rows[i][col] = tview.NewTableCell(ref.value).SetReference(ref)
		}
	}
	columns := []string{"id", "name", "amount"}
	for col, name := range columns {
		b.Run(name, func(b *testing.B) {
			app := &App{results: newResultTable(), sortColumn: col, sortAsc: true}
			for c, header := range columns {
				app.results.SetCell(0, c, tview.NewTableCell(header).SetReference(header))
			}
			b.ReportAllocs()
			for b.Loop() {
				// Give every timed sort the same shuffled page.
				b.StopTimer()
				for r, row := range rows {
					for c, cell := range row {
						app.results.SetCell(r+1, c, cell)
					}
				}
				b.StartTimer()
				app.applySort()
			}
		})
	}
}
