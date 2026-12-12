package ui

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/rivo/tview"
)

func TestManualQuerySelectsFirstCellOfNewResult(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	app := &App{db: db, pages: tview.NewPages(), results: newResultTable(), statusBar: tview.NewTextView()}
	app.results.Select(10, 5)
	generation := app.advanceResultGeneration()
	app.executeQueryWorker(context.Background(), func() {}, db, generation, 100, time.Now(),
		false, "fixture", "", "", "SELECT 'ready' AS status")
	row, col := app.results.GetSelection()
	if row != 1 || col != 0 || app.results.GetCell(row, col).Text != "ready" {
		t.Fatalf("expected first result cell selected, got (%d, %d) = %q", row, col, app.results.GetCell(row, col).Text)
	}
}

func TestSupersededWriteKeepsWarningAndNewerResults(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	app := &App{db: db, pages: tview.NewPages(), results: newResultTable(), statusBar: tview.NewTextView()}
	app.pages.AddPage("main", app.results, true, true)
	queryGeneration := app.advanceResultGeneration()
	app.advanceResultGeneration()
	app.results.SetCell(1, 0, tview.NewTableCell("newer value"))
	app.pages.AddPage("loading", tview.NewModal(), true, true)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	app.executeQueryWorker(ctx, func() {}, db, queryGeneration, 100, time.Now(),
		false, "previous connection", "", "", "UPDATE records SET status = 'done'")
	if len(app.queryWarnings) != 1 || !strings.Contains(app.queryWarnings[0], "Connection: previous connection") ||
		!strings.Contains(app.queryWarnings[0], "Verify its outcome") {
		t.Fatalf("expected a retained warning for the interrupted write, got %q", app.queryWarnings)
	}
	if app.queryWarningCanOpen() || app.pages.HasPage("alert") {
		t.Fatal("write warning interrupted the newer loader")
	}
	if got := app.results.GetCell(1, 0).Text; got != "newer value" {
		t.Fatalf("visible result = %q, want newer value", got)
	}
}

func TestIsReadSQLToken(t *testing.T) {
	for _, token := range []string{"SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA", "WITH", "VALUES", "TABLE"} {
		if !isReadSQLToken(token) {
			t.Fatalf("expected %q to be classified as readable by the first-token guard", token)
		}
	}

	for _, token := range []string{"INSERT", "UPDATE", "DELETE", "CREATE", ""} {
		if isReadSQLToken(token) {
			t.Fatalf("expected %q to be blocked by the first-token guard", token)
		}
	}
}

func TestReadOnlyGuardWarningNamesItsSecurityBoundary(t *testing.T) {
	message := readOnlyGuardBlockedMessage("production", "DELETE")
	for _, required := range []string{
		"first SQL token",
		"WITH, EXPLAIN, and PRAGMA",
		"not database-enforced",
		"database-enforced read-only credentials or grants",
	} {
		if !strings.Contains(message, required) {
			t.Fatalf("read-only guard warning %q is missing %q", message, required)
		}
	}
}

func TestQueryRunningStatus(t *testing.T) {
	app := &App{
		dbName:         "analytics-primary-connection",
		queryRunning:   true,
		queryStartedAt: time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
	}

	status := app.queryRunningStatus(100, app.queryStartedAt.Add(2500*time.Millisecond))
	if !strings.Contains(status, "Running 2.50s") {
		t.Fatalf("expected query age in status, got %q", status)
	}
	if !strings.Contains(status, "Esc/Ctrl+C cancel") {
		t.Fatalf("expected cancel shortcut in status, got %q", status)
	}
	if !strings.Contains(status, "analytics-primary") {
		t.Fatalf("expected connection name in status, got %q", status)
	}

	app.queryRunning = false
	if got := app.queryRunningStatus(100, time.Now()); got != "" {
		t.Fatalf("expected no status when query is not running, got %q", got)
	}
}

func TestStartQueryLifecyclePreventsDuplicateAndCancel(t *testing.T) {
	app := &App{
		app:       tview.NewApplication(),
		results:   tview.NewTable(),
		statusBar: tview.NewTextView(),
	}

	ctx, finish, ok := app.startQueryLifecycle()
	if !ok {
		t.Fatal("expected first query lifecycle to start")
	}
	if !app.isQueryRunning() {
		t.Fatal("expected query to be marked running")
	}

	_, duplicateFinish, ok := app.startQueryLifecycle()
	defer duplicateFinish()
	if ok {
		t.Fatal("expected duplicate query lifecycle to be rejected")
	}

	if !app.cancelActiveQuery() {
		t.Fatal("expected active query cancellation to be requested")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("expected query context to be canceled")
	}

	finish()
	if app.isQueryRunning() {
		t.Fatal("expected query to be marked idle after finish")
	}
}
