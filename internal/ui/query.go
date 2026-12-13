package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/readsql"
)

// Capture the history, checkpoint and warning destinations together before
// another connection can replace the workspace.
type queryTarget struct {
	name, historyKey, profilerLabel string
	engine                          config.DBType
	tab                             int
	checkpoint                      profiler.Target
	readOnly                        bool
	selection                       *config.ConnectionConfig
}

// ExecuteQuery runs a SQL query and displays results or affected row count.
func (a *App) ExecuteQuery(query string) {
	a.executeEditorQuery(query, false)
}

func (a *App) executeEditorQuery(query string, selection bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}

	ctx, finish, ok := a.startQueryLifecycle()
	if !ok {
		a.queueUpdateDraw(func() {
			a.flashStatus("[yellow]Query already running — press Esc or Ctrl+C to cancel[-]", a.currentResultRowCount(), 1800*time.Millisecond)
		})
		return
	}

	// Result ownership is shared by manual queries and table browsing. Capturing
	// a generation synchronously with the key action means a later table, page,
	// or filter action always wins. Do not move this claim into the worker: goroutine
	// scheduling must never reorder user intent.
	db := a.db
	resultGeneration := a.advanceResultGeneration()
	requestedLimit := a.effectiveResultLimit()
	startedAt := a.queryStartedAt
	historyKey, _ := a.activeConnectionKey()
	target := queryTarget{
		engine: a.dbType,
		tab:    a.notebook.activeID(),
		name:   a.dbName, historyKey: historyKey, profilerLabel: a.profilerConnectionLabel(),
		checkpoint: a.checkpointTarget(), readOnly: a.activeConn != nil && a.activeConn.ReadOnly,
	}
	if selection {
		target.selection = &config.ConnectionConfig{Type: a.dbType, ReadOnly: target.readOnly}
		if a.activeConn != nil {
			target.selection.ID = a.activeConn.ID
		}
	}
	go a.executeQueryWorker(ctx, finish, db, resultGeneration, requestedLimit, startedAt, target, query)
}

func (a *App) executeQueryWorker(ctx context.Context, finish func(), db *sql.DB, resultGeneration uint64, requestedLimit int, startedAt time.Time, target queryTarget, query string) {
	connectionName := target.name
	firstToken := firstSQLToken(query)
	isRead := target.selection != nil || isReadSQLToken(firstToken)
	var update func()
	var readSucceeded, writeSucceeded bool
	var interruptionWarning string
	var writeOutcome string
	var rowsAffected int64
	defer func() {
		// Keep the lifecycle running until the event loop can publish the
		// outcome. Row cleanup has also finished before we queue this update.
		a.queueUpdateDraw(func() {
			canceled := errors.Is(ctx.Err(), context.Canceled)
			finish()
			a.updateStatusBar("", a.currentResultRowCount())
			if writeSucceeded {
				a.recordProfilerActivity(target.checkpoint, target.profilerLabel, query, rowsAffected)
			}
			current := a.manualQueryResultIsCurrent(db, resultGeneration)
			// An interrupted write may have committed even if a newer action
			// owns Results. Preserve that warning across navigation.
			if interruptionWarning != "" && (current || !isRead) {
				a.queryWarnings = append(a.queryWarnings, interruptionWarning)
			}
			if !current {
				if writeOutcome != "" {
					a.queryWarnings = append(a.queryWarnings, writeOutcome+"\n\nConnection: "+tview.Escape(connectionName))
				}
				return
			}
			if canceled && readSucceeded {
				a.showQueryCanceled()
			} else if update != nil {
				update()
			}
		})
	}()

	// QueryContext/ExecContext report connection failures and let
	// database/sql replace a bad connection. A preflight ping can add a
	// round trip without guaranteeing the next statement succeeds.
	if db == nil {
		update = func() {
			a.ShowAlert(fmt.Sprintf("%s Not connected to any database.\n\nPress %s to go to Dashboard and connect.", iconWarn, a.escapedActionShortcut(actionDashboard)), "main")
		}
		return
	}

	if target.readOnly && !isRead {
		blockedToken := firstToken
		if blockedToken == "" {
			blockedToken = "UNKNOWN"
		}
		update = func() {
			a.ShowAlert(readOnlyGuardBlockedMessage(connectionName, blockedToken), "main")
		}
		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	failure := func(err error, report func()) {
		if ctxErr := queryCtx.Err(); ctxErr != nil {
			err = ctxErr
		}
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			interruptionWarning = fmt.Sprintf("%s Query timed out.\n\nConnection: %s\n\nIf the statement changes data, verify its outcome before retrying.", iconWarn, tview.Escape(connectionName))
		case errors.Is(err, context.Canceled) && !isRead:
			interruptionWarning = fmt.Sprintf("%s Stopped waiting for the query.\n\nConnection: %s\n\nVerify its outcome before retrying.", iconWarn, tview.Escape(connectionName))
		case errors.Is(err, context.Canceled):
			update = a.showQueryCanceled
		default:
			if !isRead {
				writeOutcome = "Query failed:\n" + tview.Escape(err.Error())
			}
			update = report
		}
	}
	if isRead {
		var rows *sql.Rows
		var err error
		if target.selection != nil {
			var release func()
			rows, release, err = readsql.Query(queryCtx, db, *target.selection, query)
			if err == nil {
				defer release()
			}
		} else {
			rows, err = db.QueryContext(queryCtx, query)
		}
		if err != nil {
			failure(err, func() { a.showQueryError(err, query) })
			return
		}
		defer rows.Close()

		columnNames, err := rows.Columns()
		if err != nil {
			failure(err, func() {
				a.ShowAlert(fmt.Sprintf("%s Could not read query columns:\n\n%s", iconWarn, tview.Escape(err.Error())), "main")
			})
			return
		}

		previewLimit := resolvedResultLimit(requestedLimit, len(columnNames))
		newResults := newResultTable()
		rowCount, truncated, err := populateTableWithLimit(newResults, rows, previewLimit, target.engine, tableProjection{})
		if err != nil {
			failure(err, func() {
				a.ShowAlert(fmt.Sprintf("%s Error reading results:\n\n%s", iconWarn, tview.Escape(err.Error())), "main")
			})
			return
		}

		elapsed := time.Since(startedAt)
		a.recordQueryHistoryForConnection(target.historyKey, query)
		readSucceeded = true
		update = func() {
			a.tableResultsActive = false
			a.refreshTableMarker(a.activeTable)
			a.activeTable = ""
			a.pageProjection = nil
			a.resultColumnSearch = ""
			a.clearResultNavigation()
			a.resetSort()
			a.clearColumnOverrides()
			a.publishGrid(newResults)
			a.resultCaption = resultCaption{elapsed: formatDuration(elapsed), truncated: truncated, queryTab: target.tab}
			a.updateResultTitle()
			a.results.ScrollToBeginning()
			// A new query may have a different shape from the previous grid.
			a.results.Select(min(rowCount, 1), 0)
			a.applyColumnWidths()
			if page, _ := a.pages.GetFrontPage(); page == "main" && target.tab == a.notebook.activeID() {
				a.setFocusWithColor(a.results)
			}
			if truncated {
				a.flashStatus("[#f9e2af]Preview only · Adjust LIMIT/OFFSET or use Alt+0 and rerun[-]", rowCount, 2600*time.Millisecond)
			}
		}
		return
	}

	res, err := db.ExecContext(queryCtx, query)
	if err != nil {
		failure(err, func() { a.showQueryError(err, query) })
		return
	}

	rowsAffected, _ = res.RowsAffected()
	writeSucceeded = true
	elapsed := time.Since(startedAt)
	writeOutcome = fmt.Sprintf("%s Query executed successfully\n\nRows affected: %d\nTime: %s", iconSuccess, rowsAffected, formatDuration(elapsed))
	a.recordQueryHistoryForConnection(target.historyKey, query)
	update = func() {
		a.ShowAlert(writeOutcome, "main")
		a.refreshDataAsync()
	}
}

func (a *App) scheduleQueryWarning() {
	if len(a.queryWarnings) == 0 || a.queryWarningScheduled || !a.queryWarningCanOpen() {
		return
	}
	a.queryWarningScheduled = true
	// Drawing holds tview's application lock. Open on the event loop after
	// drawing, once no loader or modal owns focus.
	a.queueUpdateDraw(func() {
		a.queryWarningScheduled = false
		if !a.queryWarningCanOpen() {
			return
		}
		warning := a.queryWarnings[0]
		a.queryWarnings[0] = ""
		a.queryWarnings = a.queryWarnings[1:]
		a.ShowAlert(warning, "")
	})
}

func (a *App) queryWarningCanOpen() bool {
	page, _ := a.pages.GetFrontPage()
	return page == "main" || page == "dashboard"
}

func (a *App) manualQueryResultIsCurrent(db *sql.DB, generation uint64) bool {
	return a != nil && a.db == db && a.currentResultGeneration() == generation
}

func isReadSQLToken(firstToken string) bool {
	switch firstToken {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA", "WITH", "VALUES", "TABLE":
		return true
	default:
		return false
	}
}

func readOnlyGuardBlockedMessage(connectionName, blockedToken string) string {
	return fmt.Sprintf(
		"%s Read-Only Guard on \"%s\" blocked a statement beginning with %s.\n\nThe guard checks only the first SQL token. WITH, EXPLAIN, and PRAGMA can have side effects. This check is not database-enforced.\n\nSQLite also opens the main file read-only. For servers, use database-enforced read-only credentials or grants.",
		iconWarn,
		tview.Escape(connectionName),
		blockedToken,
	)
}

// showQueryError formats SQL errors with helpful context
func (a *App) showQueryError(err error, query string) {
	errMsg := err.Error()

	// Truncate long query in error display
	displayQuery := truncateForDisplay(query, 80)

	var hint string
	errLower := strings.ToLower(errMsg)
	missingColumn := sqlErrorMatchesAnyPattern(errMsg, sqlMissingColumnPatterns)
	missingRelation := sqlErrorMatchesAnyPattern(errMsg, sqlMissingRelationPatterns)

	switch {
	case missingColumn:
		if suggestion, ok := sqlMissingColumnSuggestion(errMsg, query, a.sqlCompletionCatalog, a.selectedTable); ok {
			hint = fmt.Sprintf("\n\n💡 Did you mean column %s? Correct it, or press Ctrl+Space in this expression for ranked columns.", tview.Escape(suggestion))
		} else {
			hint = "\n\n💡 Hint: Check the column name, then press Ctrl+Space in this expression for columns from the referenced or selected table."
		}
	case missingRelation:
		if suggestion, ok := sqlMissingRelationSuggestion(errMsg, a.sqlCompletionCatalog); ok {
			hint = fmt.Sprintf("\n\n💡 Did you mean %s? Correct the table name, or press Ctrl+Space after FROM for ranked matches.", tview.Escape(suggestion))
		} else {
			hint = fmt.Sprintf("\n\n💡 Hint: Check table name spelling. Press %s to see available tables, or Ctrl+Space after FROM for matches.", a.escapedActionShortcut(actionFocusTables))
		}
	case strings.Contains(errLower, "does not exist"):
		hint = "\n\n💡 Hint: Check the referenced database object name and schema. Ctrl+Space can show local catalog matches."
	case strings.Contains(errLower, "syntax error") || strings.Contains(errLower, "near"):
		hint = fmt.Sprintf("\n\n💡 Hint: Check your SQL syntax. Press %s for the Guide & SQL Reference.", a.escapedActionShortcut(actionHelp))
	case strings.Contains(errLower, "permission denied") || strings.Contains(errLower, "access denied"):
		hint = "\n\n💡 Hint: Your user may not have sufficient privileges for this operation."
	case strings.Contains(errLower, "duplicate") || strings.Contains(errLower, "unique constraint"):
		hint = "\n\n💡 Hint: A record with this key already exists."
	case strings.Contains(errLower, "connection") || strings.Contains(errLower, "refused"):
		hint = fmt.Sprintf("\n\n💡 Hint: Connection issue. Press %s to check your connection.", a.escapedActionShortcut(actionDashboard))
	}

	message := fmt.Sprintf("%s Query error:\n\n%s", iconFail, tview.Escape(errMsg))
	if displayQuery != "" {
		message += fmt.Sprintf("\n\nQuery: %s", tview.Escape(displayQuery))
	}
	message += hint

	a.ShowAlert(message, "main")
}

// formatDuration formats a duration in a human-friendly way
func formatDuration(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.0fμs", float64(d.Microseconds()))
	}
	if d < time.Second {
		return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func firstSQLToken(query string) string {
	remaining := strings.TrimSpace(query)
	for remaining != "" {
		switch {
		case strings.HasPrefix(remaining, "--"):
			nextLine := strings.IndexByte(remaining, '\n')
			if nextLine < 0 {
				return ""
			}
			remaining = strings.TrimSpace(remaining[nextLine+1:])
		case strings.HasPrefix(remaining, "/*"):
			commentEnd := strings.Index(remaining, "*/")
			if commentEnd < 0 {
				return ""
			}
			remaining = strings.TrimSpace(remaining[commentEnd+2:])
		default:
			end := 0
			for end < len(remaining) {
				ch := remaining[end]
				if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
					end++
					continue
				}
				break
			}
			if end == 0 {
				return ""
			}
			return strings.ToUpper(remaining[:end])
		}
	}
	return ""
}

func (a *App) startQueryLifecycle() (context.Context, func(), bool) {
	a.queryMu.Lock()
	if a.queryRunning {
		a.queryMu.Unlock()
		return nil, func() {}, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	started := time.Now()
	a.queryRunning = true
	a.queryStartedAt = started
	a.queryCancel = cancel
	a.queryMu.Unlock()

	stopTicker := make(chan struct{})
	refreshStatus := func() {
		select {
		case <-stopTicker:
			return
		default:
			a.updateStatusBar("", a.currentResultRowCount())
		}
	}
	a.queueUpdateDraw(refreshStatus)
	go a.tickQueryStatus(stopTicker, refreshStatus)

	var finishOnce sync.Once
	finish := func() {
		finishOnce.Do(func() {
			close(stopTicker)
			cancel()
			a.queryMu.Lock()
			a.queryRunning = false
			a.queryCancel = nil
			a.queryMu.Unlock()
		})
	}
	return ctx, finish, true
}

func (a *App) tickQueryStatus(stop <-chan struct{}, refreshStatus func()) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.queueUpdateDraw(refreshStatus)
		case <-stop:
			return
		}
	}
}

func (a *App) isQueryRunning() bool {
	a.queryMu.Lock()
	defer a.queryMu.Unlock()
	return a.queryRunning
}

func (a *App) cancelActiveQuery() bool {
	a.queryMu.Lock()
	cancel := a.queryCancel
	running := a.queryRunning
	a.queryMu.Unlock()
	if !running || cancel == nil {
		return false
	}
	cancel()
	return true
}

func (a *App) showQueryCanceled() {
	a.updateStatusBar("[yellow]Query canceled[-]", a.currentResultRowCount())
}

func (a *App) queryRunningStatus(width int, now time.Time) string {
	a.queryMu.Lock()
	running := a.queryRunning
	started := a.queryStartedAt
	name := a.dbName
	a.queryMu.Unlock()
	if !running {
		return ""
	}
	if name == "" {
		name = "current connection"
	}
	age := formatDuration(now.Sub(started))
	if width < 72 {
		return fmt.Sprintf("[yellow]Running %s — Esc cancels[-]", age)
	}
	return fmt.Sprintf("[yellow]Running %s — Esc/Ctrl+C cancel — %s[-]", age, tview.Escape(truncateForDisplay(name, 22)))
}

func newResultTable() *tview.Table {
	// One line per record. Keep a quiet vertical rule between fields, with a
	// frozen header and a high-contrast cursor independent of the value type.
	return tview.NewTable().SetSeparator('│').SetBordersColor(surface1).
		SetSelectable(true, true).SetFixed(1, 0).
		SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(crust).Bold(true))
}
