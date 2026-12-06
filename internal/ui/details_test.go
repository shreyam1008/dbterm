package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestRowInspectorOpensAtResultColumnAndRestoresGrid(t *testing.T) {
	app := &App{app: tview.NewApplication(), store: &config.Store{}}
	app.setupUI()
	app.pages.ShowPage("main")
	app.app.SetRoot(app.pages, true)
	screen := tcell.NewSimulationScreen("UTF-8")
	app.app.SetScreen(screen)
	t.Cleanup(screen.Fini)

	queryValue := strings.Repeat("first page ", 24) + "[green] end of note [-]"
	for col, field := range []struct {
		name  string
		value any
	}{
		{"label", "No rows returned is text"},
		{"notes", queryValue},
		{"reviewed", nil},
	} {
		app.results.SetCell(0, col, tview.NewTableCell(field.name).SetReference(field.name))
		ref := newResultCellReference(field.value, "TEXT")
		preview, _ := ref.preview()
		app.results.SetCell(1, col, tview.NewTableCell(preview).
			SetReference(ref))
	}
	app.results.Select(1, 1)
	app.setFocusWithColor(app.results)

	key := func(key tcell.Key, r rune) {
		app.app.GetFocus().InputHandler()(tcell.NewEventKey(key, r, tcell.ModNone), func(p tview.Primitive) {
			app.app.SetFocus(p)
		})
	}
	key(tcell.KeyEnter, 0)
	fields, ok := app.app.GetFocus().(*tview.List)
	if !ok || fields.GetCurrentItem() != 1 {
		t.Fatalf("expected notes selected in inspector, got focus %T", app.app.GetFocus())
	}
	key(tcell.KeyTab, 0)
	view, ok := app.app.GetFocus().(*tview.TextView)
	if !ok || strings.Contains(view.GetText(false), "end of note") {
		t.Fatalf("expected the bounded first value page, got %T", app.app.GetFocus())
	}
	key(tcell.KeyRune, ']')
	if !strings.Contains(view.GetText(false), "[green] end of note [-]") {
		t.Fatalf("expected literal content on next page: %q", view.GetText(false))
	}
	for _, width := range []int{120, 80} {
		screen.SetSize(width, 24)
		app.app.ForceDraw()
		fx, fy, _, _ := fields.GetRect()
		vx, vy, _, _ := view.GetRect()
		if width == 80 && (fy >= vy || fx != vx) {
			t.Fatal("value should stack below fields at 80 columns")
		}
		if width == 120 && (fx >= vx || fy != vy) {
			t.Fatal("value should sit beside fields at 120 columns")
		}
	}
	key(tcell.KeyBacktab, 0)
	key(tcell.KeyDown, 0)
	if got := view.GetText(false); got != "NULL (SQL)" {
		t.Fatalf("changing columns did not reset the value page: %q", got)
	}
	key(tcell.KeyEscape, 0)
	if row, col := app.results.GetSelection(); app.app.GetFocus() != app.results || row != 1 || col != 1 {
		t.Fatalf("closing inspector lost grid focus or moved selection to (%d, %d)", row, col)
	}
}

func TestResultCellPageDistinguishesTextNullAndBinary(t *testing.T) {
	for _, test := range []struct {
		name     string
		raw      any
		sqlType  string
		want     string
		wantKind string
	}{
		{"SQL null", nil, "TEXT", "NULL (SQL)", "TEXT"},
		{"text null", "NULL", "TEXT", "NULL", "TEXT"},
		{"empty text", "", "TEXT", `"" (empty text)`, "TEXT"},
		{"empty blob", []byte{}, "BLOB", "Empty BLOB (0 bytes)", "BLOB"},
		{"control and invalid bytes", "\n[red]\t\x00\x1b\xff", "TEXT", "\n[red]\\t\\x00\\x1b\\xff", "TEXT"},
		{"windows line endings", "first\r\nsecond\rremaining", "TEXT", "first\nsecond\\rremaining", "TEXT"},
		{"text returned as bytes", []byte("क्ष"), "TEXT", "क्ष", "TEXT"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cell := newResultCellReference(test.raw, test.sqlType)
			got, kind, _ := resultCellPage(cell, 0)
			if got != test.want || kind != test.wantKind {
				t.Fatalf("value = %q (%s), want %q (%s)", got, kind, test.want, test.wantKind)
			}
		})
	}
	cell := newResultCellReference(bytes.Repeat([]byte{0xff, 0}, 70), "BYTEA")
	_, _, end := resultCellPage(cell, 0)
	next, kind, last := resultCellPage(cell, end)
	if end != 128 || last != 140 || kind != "BLOB (hex)" || !strings.HasPrefix(next, "00000080  ff 00") {
		t.Fatalf("binary pages at %d–%d: %q (%s)", end, last, next, kind)
	}
}

func TestResultTextPagesKeepCompleteLinesWhenPossible(t *testing.T) {
	raw := strings.Repeat("Reference: [green] express · नेपाली [-]\n", 40)
	cell := newResultCellReference(raw, "TEXT")
	var restored strings.Builder
	for start := 0; start < len(raw); {
		content, _, end := resultCellPage(cell, start)
		if end <= start || !strings.HasSuffix(content, "\n") {
			t.Fatalf("page %d–%d didn't advance to a line boundary: %q", start, end, content)
		}
		restored.WriteString(content)
		start = end
	}
	if restored.String() != raw {
		t.Fatal("paging changed the text")
	}
}

func TestResultTextPageByteLimitKeepsGraphemeClusters(t *testing.T) {
	cluster := "👩‍👩‍👧‍👦"
	value := strings.Repeat(cluster, 330)
	for start := 0; start < len(value); {
		page, end := valueTextPage(value, start)
		if end <= start || len(page) > 4096 || len(page)%len(cluster) != 0 || page != value[start:end] {
			t.Fatalf("page %d–%d split a grapheme or exceeded the page limit", start, end)
		}
		start = end
	}

	oversizedCluster := "a" + strings.Repeat("\u0301", 4100)
	if _, end := valueTextPage(oversizedCluster, 0); end <= 0 || end > 4096 {
		t.Fatalf("oversized grapheme page end = %d, want a bounded advance", end)
	}
}
