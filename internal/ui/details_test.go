package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func openTestRowInspector(t *testing.T, notes any) (*App, tcell.SimulationScreen, func(tcell.Key, rune)) {
	t.Helper()
	app := &App{app: tview.NewApplication(), store: &config.Store{}}
	app.setupUI()
	app.pages.ShowPage("main")
	app.app.SetRoot(app.pages, true)
	screen := tcell.NewSimulationScreen("UTF-8")
	app.app.SetScreen(screen)
	t.Cleanup(screen.Fini)

	for col, name := range []string{"label", "notes", "reviewed"} {
		app.results.SetCell(0, col, tview.NewTableCell(name).SetReference(name))
	}
	for row, values := range [][]any{
		{"No rows returned is text", notes, nil},
		{"Second label", "Second note", "Yes"},
	} {
		for col, value := range values {
			ref := newResultCellReference(value, "TEXT")
			preview, _ := ref.preview()
			app.results.SetCell(row+1, col, tview.NewTableCell(tview.Escape(preview)).SetReference(ref))
		}
	}
	app.results.Select(1, 1)
	app.setFocusWithColor(app.results)

	key := func(key tcell.Key, r rune) {
		app.app.GetFocus().InputHandler()(tcell.NewEventKey(key, r, tcell.ModNone), func(p tview.Primitive) {
			app.app.SetFocus(p)
		})
	}
	key(tcell.KeyEnter, 0)
	return app, screen, key
}

func TestRowInspectorOpensAtResultColumnAndRestoresGrid(t *testing.T) {
	queryValue := strings.Repeat("first page ", 24) + "[green] end of note [-]"
	app, screen, key := openTestRowInspector(t, queryValue)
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
	key(tcell.KeyRune, 'p')
	if !strings.Contains(view.GetText(false), "end of note") {
		t.Fatal("moving before the first loaded row lost the value page")
	}
	modified := tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModAlt)
	if view.GetInputCapture()(modified) != modified {
		t.Fatal("inspector consumed a modified workspace shortcut")
	}
	key(tcell.KeyRune, 'n')
	if app.app.GetFocus() != view || fields.GetCurrentItem() != 1 || view.GetText(false) != "Second note" {
		t.Fatalf("next row did not keep the field and restart the value: %q", view.GetText(false))
	}
	key(tcell.KeyRune, 'n')
	if got := view.GetText(false); got != "Second note" {
		t.Fatalf("moved past the last loaded row: %q", got)
	}
	key(tcell.KeyRune, 'P')
	if got := view.GetText(false); !strings.HasPrefix(got, "first page") {
		t.Fatalf("previous row did not restart at the first page: %q", got)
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
	key(tcell.KeyRune, 'n')
	if got := view.GetText(false); got != "Yes" || app.app.GetFocus() != fields {
		t.Fatalf("row change from Columns lost focus or picked the wrong value: %q", got)
	}
	key(tcell.KeyEscape, 0)
	if row, col := app.results.GetSelection(); app.app.GetFocus() != app.results || row != 2 || col != 2 {
		t.Fatalf("wanted the last inspected cell (2, 2) focused, got (%d, %d)", row, col)
	}
}

func TestRowInspectorMouseAfterResize(t *testing.T) {
	raw := "[" + strings.Repeat("1,", 60) + "2]"
	app, screen, key := openTestRowInspector(t, raw)
	key(tcell.KeyTab, 0)
	view := app.app.GetFocus().(*tview.TextView)
	click := func(label string) {
		t.Helper()
		app.app.ForceDraw()
		width, height := screen.Size()
		for y := range height {
			line := make([]rune, width)
			for x := range width {
				line[x], _, _, _ = screen.GetContent(x, y)
			}
			s := string(line)
			if at := strings.Index(s, label); at >= 0 {
				x := len([]rune(s[:at]))
				event := tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone)
				for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp, tview.MouseLeftClick} {
					app.pages.MouseHandler()(action, event, func(p tview.Primitive) { app.app.SetFocus(p) })
				}
				return
			}
		}
		t.Fatalf("%q is not visible at width %d", label, width)
	}
	screen.SetSize(80, 24)
	click("Format JSON")
	click("Next page")
	if got := view.GetText(false); !strings.HasSuffix(got, "2\n]") {
		t.Fatalf("clicking Next page did not move through formatted JSON: %q", got)
	}
	click("Raw JSON")
	if got := view.GetText(false); got != raw {
		t.Fatalf("clicking Raw JSON displayed %q", got)
	}
	screen.SetSize(120, 24)
	click("Next row")
	if got := view.GetText(false); got != "Second note" || app.app.GetFocus() != view {
		t.Fatalf("click did not advance from the value pane: %q", got)
	}
	screen.SetSize(40, 24)
	click("label")
	if got := view.GetText(false); got != "Second label" {
		t.Fatalf("clicking a column left a stale value: %q", got)
	}
	click("Prev")
	if got := view.GetText(false); got != "No rows returned is text" {
		t.Fatalf("clicking Prev after resize displayed %q", got)
	}
	click("Back")
	if row, col := app.results.GetSelection(); app.app.GetFocus() != app.results || row != 1 || col != 0 {
		t.Fatalf("clicking Back did not focus the inspected cell: (%d, %d)", row, col)
	}
}

func TestRowInspectorDoesNotCrossIntoReplacedResults(t *testing.T) {
	app, _, key := openTestRowInspector(t, "First note")
	key(tcell.KeyRune, 'n')
	// Manual queries claim their generation before dispatch. A query finishing
	// behind the inspector can replace all cells without changing shape or generation.
	for row := 1; row <= 2; row++ {
		for col := range 3 {
			app.results.SetCellSimple(row, col, "new query")
		}
	}
	app.results.Select(1, 0)
	key(tcell.KeyRune, 'p')
	key(tcell.KeyTab, 0)
	if got := app.app.GetFocus().(*tview.TextView).GetText(false); got != "Second note" {
		t.Fatalf("inspector navigated into different results: %q", got)
	}
	key(tcell.KeyEnter, 0)
	if row, col := app.results.GetSelection(); app.app.GetFocus() != app.results || row != 1 || col != 0 {
		t.Fatalf("closing overwrote the new grid cursor: (%d, %d)", row, col)
	}
}

func TestRowInspectorPrettyJSONPagesAndCopiesRawValue(t *testing.T) {
	t.Setenv("PATH", "") // Exercise the in-app clipboard without touching the host.
	raw := ` {"z":9007199254740993,"a":"[green]","a":[` + strings.Repeat("1,", 40) + `2]} `
	app, _, key := openTestRowInspector(t, []byte(raw))
	key(tcell.KeyTab, 0)
	view := app.app.GetFocus().(*tview.TextView)
	if got := view.GetText(false); got != raw {
		t.Fatalf("JSON was not raw by default: %q", got)
	}
	key(tcell.KeyRune, 'f')
	const prefix = `{
  "z": 9007199254740993,
  "a": "[green]",
  "a": [`
	if got := view.GetText(false); !strings.HasPrefix(got, prefix) || strings.Contains(got, "\n}") {
		t.Fatalf("formatted JSON lost precision, key order, literal text or paging: %q", got)
	}
	key(tcell.KeyRune, ']')
	if got := view.GetText(false); !strings.HasSuffix(got, "2\n  ]\n}") {
		t.Fatalf("formatted value was paged using raw offsets: %q", got)
	}
	key(tcell.KeyRune, 'c')
	if got, ok := app.cachedCopiedCellValue(); !ok || got != raw || app.cachedCopiedCellIsNull() {
		t.Fatalf("copy from a formatted page did not preserve the original bytes: %q", got)
	}
	key(tcell.KeyRune, 'f')
	if got := view.GetText(false); got != raw {
		t.Fatalf("returning to raw did not reset the page: %q", got)
	}
	// Drain the asynchronous clipboard completion on the UI loop.
	inspector := app.pages.GetPage(pageRowDetails).(*tview.Flex)
	app.app.SetAfterDrawFunc(func(tcell.Screen) {
		if strings.Contains(inspector.GetTitle(), "dbterm only") {
			go app.app.Stop()
		}
	})
	done := make(chan error, 1)
	go func() { done <- app.app.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		app.app.Stop()
		t.Fatal("clipboard completion did not reach the inspector")
	}
}

func TestRowInspectorJSONLimits(t *testing.T) {
	for _, cell := range []resultCellReference{
		newResultCellReference(nil, "JSON"),
		newResultCellReference([]byte("[1]"), "BLOB"),
		newResultCellReference(`{"x":`, "TEXT"),
		newResultCellReference("[\"\xff\"]", "JSON"),
		newResultCellReference(strings.Repeat(" ", 1<<20)+"[]", "TEXT"),
	} {
		if rowDetailJSONSource(cell) != "" {
			t.Fatalf("offered JSON formatting for %s (%d bytes)", cell.databaseType, len(cell.value))
		}
	}
	deep := strings.Repeat("[", 4096) + strings.Repeat("]", 4096)
	if _, ok := prettyRowDetailJSON(deep); ok {
		t.Fatal("expanded a deeply nested document")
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
