package ui

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	_ "modernc.org/sqlite"
)

func TestProfilerMarkersRemainReadableWithoutColor(t *testing.T) {
	tests := []struct {
		summary profiler.TableSummary
		marker  string
	}{
		{summary: profiler.TableSummary{Inserted: 1}, marker: "+"},
		{summary: profiler.TableSummary{Updated: 1}, marker: "~"},
		{summary: profiler.TableSummary{Deleted: 1}, marker: "-"},
		{summary: profiler.TableSummary{SchemaChanged: true}, marker: "Δ"},
	}
	for _, test := range tests {
		if got := profilerTableMarker(test.summary); !strings.Contains(got, test.marker) {
			t.Fatalf("marker %q does not contain %q", got, test.marker)
		}
	}
}

func TestProfilerHighlightsVisibleUpdatedAndInsertedRows(t *testing.T) {
	ctx := context.Background()
	source, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = source.Close() })
	for _, statement := range []string{
		`CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`INSERT INTO users VALUES(1,'before')`,
	} {
		if _, err := source.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	store, err := profiler.OpenStore(filepath.Join(t.TempDir(), "profiler.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	plans, err := profiler.Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	plans[0].Included = true
	anchor, err := store.Start(ctx, source, profiler.StartRequest{Name: "visual", ConnectionKey: "visual-db", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`UPDATE users SET name='after' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Exec(`INSERT INTO users VALUES(2,'new')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	summaries, err := store.TableSummaries(ctx, anchor.ID)
	if err != nil || len(summaries) != 1 {
		t.Fatalf("summaries=%#v err=%v", summaries, err)
	}

	results := newResultTable()
	results.SetCell(0, 0, tview.NewTableCell("ID").SetReference("id"))
	results.SetCell(0, 1, tview.NewTableCell("NAME").SetReference("name"))
	results.SetCell(1, 0, tview.NewTableCell("1").SetReference(newResultCellReference(int64(1), "")))
	results.SetCell(1, 1, tview.NewTableCell("after").SetReference(newResultCellReference("after", "")))
	results.SetCell(2, 0, tview.NewTableCell("2").SetReference(newResultCellReference(int64(2), "")))
	results.SetCell(2, 1, tview.NewTableCell("new").SetReference(newResultCellReference("new", "")))
	app := &App{results: results, profilerStore: store, profilerAnchorID: anchor.ID,
		profilerTableChanges: map[string]profiler.TableSummary{"users": summaries[0]}}
	app.applyProfilerHighlightsToResults("users")

	_, updatedIDBackground, _ := results.GetCell(1, 0).Style.Decompose()
	_, updatedNameBackground, _ := results.GetCell(1, 1).Style.Decompose()
	_, insertedBackground, _ := results.GetCell(2, 0).Style.Decompose()
	if updatedIDBackground != updateRowBG {
		t.Fatalf("updated row background = %v", updatedIDBackground)
	}
	if updatedNameBackground != updateCellBG {
		t.Fatalf("changed cell background = %v", updatedNameBackground)
	}
	if insertedBackground != insertRowBG {
		t.Fatalf("inserted row background = %v", insertedBackground)
	}

	if !app.setResultRowSelected(1, true) || !app.setResultRowSelected(1, false) {
		t.Fatal("row selection did not toggle")
	}
	_, restoredBackground, _ := results.GetCell(1, 1).Style.Decompose()
	if restoredBackground != updateCellBG {
		t.Fatalf("deselect lost profiler background: %v", restoredBackground)
	}
	label := app.tableSidebarLabel("users", "users")
	if !strings.Contains(label, "~") {
		t.Fatalf("changed table label = %q", label)
	}
	if !isSelectableTableLabel(label) {
		t.Fatalf("changed table became non-selectable: %q", label)
	}
}

func TestProfilerProgressRendersPercentAndPosition(t *testing.T) {
	text := strings.Join(profilerProgressLines(profiler.Progress{
		Phase: "capturing", Table: "registrations", TableIndex: 2, TableCount: 5,
		Rows: 500, EstimatedRows: 1000, Bytes: 4096, Percent: 40, Approximate: true,
	}, 12*time.Second, 2*time.Second, 20), "\n")
	for _, wanted := range []string{"CAPTURING", "table 2/5", "registrations", "~40%", "500 / ~1000 rows", "4.0 KB", "elapsed 12s", "250 rows/s", "table ETA 2s"} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("progress missing %q:\n%s", wanted, text)
		}
	}
}

func TestBackupComparisonFitsSmallTerminal(t *testing.T) {
	a, screen := simulatedWorkspace(t)
	a.showBackupComparison()
	a.app.ForceDraw()
	setFocus := func(p tview.Primitive) { a.app.SetFocus(p) }
	key := func(k tcell.Key) {
		a.pages.InputHandler()(tcell.NewEventKey(k, 0, tcell.ModNone), setFocus)
	}
	for _, name := range []string{"before.db", "after.db"} {
		a.pages.PasteHandler()(name, setFocus)
		key(tcell.KeyTab)
	}
	key(tcell.KeyTab)
	for _, size := range [][2]int{{60, 16}, {40, 12}, {80, 24}} {
		screen.SetSize(size[0], size[1])
		a.applyResponsiveLayout(size[0], size[1])
		a.app.ForceDraw()
		text := backupSimulationScreenText(screen)
		for _, want := range []string{"before.db", "after.db", "For encrypted files", "locally", "No restore", "Compare     Cancel", "Esc Cancel"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q at the point of confirmation:\n%s", want, text)
			}
		}
		for y, line := range strings.Split(text, "\n") {
			if x := strings.Index(line, "For encrypted files"); x >= 0 {
				_, _, style, _ := screen.GetContent(tview.TaggedStringWidth(line[:x]), y)
				if _, background, _ := style.Decompose(); background != mantle {
					t.Errorf("age placeholder lost its input field background at %v", size)
				}
			}
		}
	}
}

func TestProfilerProgressCoalescesBurstsAndPreservesCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		screen := tcell.NewSimulationScreen("UTF-8")
		a := &App{app: tview.NewApplication(), pages: tview.NewPages()}
		draws := 0
		a.app.SetScreen(screen).SetRoot(a.pages, true).SetAfterDrawFunc(func(tcell.Screen) { draws++ })
		screen.SetSize(60, 16)
		a.lastScreenW, a.lastScreenH = screen.Size()
		const hint = "Esc cancels comparison. Both backups stay unchanged."
		token := a.showLoadingModal("Comparing backups", withLoadingCancelOutcome(hint, cancel))
		publish := a.profilerLoadingProgress(ctx, token, "Comparing backups", hint)
		done := make(chan error, 1)
		go func() { done <- a.app.Run() }()
		defer func() {
			a.app.Stop()
			if err := <-done; err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		initial := draws
		for i := 1; i <= 100; i++ {
			publish(profiler.Progress{Phase: "inspecting", TableIndex: i, TableCount: 100, Percent: i})
		}
		time.Sleep(time.Second) // Virtual time; allow one frame after a burst.
		synctest.Wait()
		if got := draws - initial; got != 1 {
			t.Fatalf("100 progress events triggered %d redraws, want 1", got)
		}
		if text := backupSimulationScreenText(screen); !strings.Contains(text, "table 100/100") || !strings.Contains(text, "|  100%") || !strings.Contains(text, "Esc cancels") {
			t.Fatalf("latest progress was lost:\n%s", text)
		}

		// Checking an encrypted image may emit nothing until the next phase.
		publish(profiler.Progress{Phase: "checking after backup"})
		time.Sleep(2500 * time.Millisecond)
		synctest.Wait()
		if text := backupSimulationScreenText(screen); !strings.Contains(text, "elapsed 3s") || strings.Contains(text, "0%") {
			t.Fatalf("elapsed time froze or showed a fabricated percentage:\n%s", text)
		}
		a.app.QueueUpdateDraw(func() {
			screen.SetSize(40, 12)
			a.lastScreenW, a.lastScreenH = screen.Size()
		})
		publish(profiler.Progress{
			Phase: "comparing", Table: "order_details", TableIndex: 1713, TableCount: 4000,
			Rows: 400, EstimatedRows: 1000, Bytes: 4096, Percent: 43,
		})
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		for _, want := range []string{"1713/4000", "43%", "elapsed 4s", "Esc cancels"} {
			if text := backupSimulationScreenText(screen); !strings.Contains(text, want) {
				t.Fatalf("missing %q after resize:\n%s", want, text)
			}
		}
		publish(profiler.Progress{Phase: "recording committed changes", TableCount: 50, Percent: 100, Complete: true})
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		if text := backupSimulationScreenText(screen); !strings.Contains(text, "100%") || !strings.Contains(text, "50 tables") || !strings.Contains(text, "Esc cancels") {
			t.Errorf("long checkpoint phase hid progress:\n%s", text)
		}

		// A slow terminal can have a paint queued while Esc is being handled.
		release := make(chan struct{})
		go a.app.QueueUpdateDraw(func() {
			<-release
			a.pages.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), func(p tview.Primitive) { a.app.SetFocus(p) })
		})
		synctest.Wait()
		publish(profiler.Progress{Phase: "capturing", Table: "stale"})
		time.Sleep(time.Second)
		synctest.Wait()
		close(release)
		synctest.Wait()
		if text := backupSimulationScreenText(screen); !strings.Contains(text, "Cancel") || !strings.Contains(text, "requested") || strings.Contains(text, "stale") {
			t.Fatalf("late progress replaced the cancellation notice:\n%s", text)
		}

		// A replacement owns the overlay even if the previous worker is still running.
		var old profiler.ProgressFunc
		a.app.QueueUpdateDraw(func() {
			screen.SetSize(80, 24)
			a.lastScreenW, a.lastScreenH = screen.Size()
			token := a.showLoadingModal("First operation")
			old = a.profilerLoadingProgress(t.Context(), token, "First operation", "Esc cancels")
		})
		replace := make(chan struct{})
		go a.app.QueueUpdateDraw(func() {
			<-replace
			a.showLoadingModal("New operation")
		})
		synctest.Wait()
		old(profiler.Progress{Phase: "comparing", Table: "stale"})
		time.Sleep(time.Second)
		synctest.Wait()
		close(replace)
		synctest.Wait()
		if text := backupSimulationScreenText(screen); !strings.Contains(text, "New operation") || strings.Contains(text, "stale") {
			t.Fatalf("old progress replaced a newer operation:\n%s", text)
		}
	})
}
