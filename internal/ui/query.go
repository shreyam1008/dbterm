package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rivo/tview"
)

// ExecuteQuery runs a SQL query and displays results or affected row count.
func (a *App) ExecuteQuery(query string) {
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
	readOnly := a.activeConn != nil && a.activeConn.ReadOnly
	connectionName := a.dbName
	connectionKey, _ := a.activeConnectionKey()

	go a.executeQueryWorker(ctx, finish, db, resultGeneration, requestedLimit, startedAt, readOnly, connectionName, connectionKey, query)
}

func (a *App) executeQueryWorker(ctx context.Context, finish func(), db *sql.DB, resultGeneration uint64, requestedLimit int, startedAt time.Time, readOnly bool, connectionName, connectionKey, query string) {
	finishOnReturn := true
	defer func() {
		if finishOnReturn {
			finish()
		}
	}()

	// Check connection health before executing.
	if db == nil {
		a.queueUpdateDraw(func() {
			a.ShowAlert(fmt.Sprintf("%s Not connected to any database.\n\nPress %s to go to Dashboard and connect.", iconWarn, a.escapedActionShortcut(actionDashboard)), "main")
		})
		return
	}

	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pingCancel()
	if err := db.PingContext(pingCtx); err != nil {
		if a.handleQueryCancellation(err) {
			return
		}
		a.queueUpdateDraw(func() {
			a.ShowAlert(fmt.Sprintf("%s Connection lost: %v\n\nPress %s to reconnect from Dashboard.", iconWarn, err, a.escapedActionShortcut(actionDashboard)), "main")
		})
		return
	}

	firstToken := firstSQLToken(query)
	isRead := isReadSQLToken(firstToken)

	if readOnly && !isRead {
		blockedToken := firstToken
		if blockedToken == "" {
			blockedToken = "UNKNOWN"
		}
		a.queueUpdateDraw(func() {
			a.ShowAlert(readOnlyGuardBlockedMessage(connectionName, blockedToken), "main")
		})
		return
	}

	if isRead {
		queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()

		rows, err := db.QueryContext(queryCtx, query)
		if err != nil {
			if a.handleQueryCancellation(err) {
				return
			}
			a.queueManualQueryUpdate(db, resultGeneration, func() { a.showQueryError(err, query) })
			return
		}
		defer rows.Close()

		columnNames, err := rows.Columns()
		if err != nil {
			if a.handleQueryCancellation(err) {
				return
			}
			a.queueManualQueryUpdate(db, resultGeneration, func() {
				a.ShowAlert(fmt.Sprintf("%s Could not read query columns:\n\n%v", iconWarn, err), "main")
			})
			return
		}

		previewLimit := resolvedResultLimit(requestedLimit, len(columnNames))
		newResults := newResultTable()
		rowCount, truncated, err := populateTableWithLimit(newResults, rows, previewLimit)
		if err != nil {
			if a.handleQueryCancellation(err) {
				return
			}
			a.queueManualQueryUpdate(db, resultGeneration, func() {
				a.ShowAlert(fmt.Sprintf("%s Error reading results:\n\n%v", iconWarn, err), "main")
			})
			return
		}

		elapsed := time.Since(startedAt)
		a.recordQueryHistoryForConnection(connectionKey, query)
		finishOnReturn = false
		a.queueManualQueryCompletion(db, resultGeneration, finish, func() {
			a.tableResultsActive = false
			a.activeTable = ""
			a.resultColumnSearch = ""
			a.refreshTableSidebarState()
			a.clearResultNavigation()
			a.resetSort()
			a.clearColumnOverrides()
			a.results.Clear()
			for r := 0; r < newResults.GetRowCount(); r++ {
				for c := 0; c < newResults.GetColumnCount(); c++ {
					a.results.SetCell(r, c, newResults.GetCell(r, c))
				}
			}
			previewBadge := ""
			if truncated {
				previewBadge = fmt.Sprintf(" [#a6adc8](showing %d)[-]", rowCount)
			}
			a.results.SetTitle(a.workspacePanelTitle(iconResults, "Results", actionFocusResults,
				fmt.Sprintf(" — [green]%d rows[-]%s in [teal]%s[-]", rowCount, previewBadge, formatDuration(elapsed))))
			a.results.ScrollToBeginning()
			// A new query may have a different shape from the previous grid.
			a.results.Select(min(rowCount, 1), 0)
			a.applyColumnWidths()
			a.updateStatusBar(fmt.Sprintf("[teal]%s[-]", formatDuration(elapsed)), rowCount)
			if truncated {
				a.flashStatus(fmt.Sprintf("[yellow]%s Showing first %d rows (%s). Refine with LIMIT/OFFSET or use Alt+0 for auto max.[-]", iconInfo, rowCount, a.resultLimitReadable()), rowCount, 2200*time.Millisecond)
			}
			if page, _ := a.pages.GetFrontPage(); page == "main" {
				a.setFocusWithColor(a.results)
			}
		})
		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := db.ExecContext(queryCtx, query)
	if err != nil {
		if a.handleQueryCancellation(err) {
			return
		}
		a.queueManualQueryUpdate(db, resultGeneration, func() { a.showQueryError(err, query) })
		return
	}

	rowsAffected, _ := res.RowsAffected()
	elapsed := time.Since(startedAt)
	a.recordQueryHistoryForConnection(connectionKey, query)
	finishOnReturn = false
	a.queueManualQueryCompletion(db, resultGeneration, finish, func() {
		a.recordProfilerActivity(query, rowsAffected)
		a.ShowAlert(fmt.Sprintf("%s Query executed successfully\n\nRows affected: %d\nTime: %s", iconSuccess, rowsAffected, formatDuration(elapsed)), "main")
		a.refreshDataAsync()
	})
}

func (a *App) manualQueryResultIsCurrent(db *sql.DB, generation uint64) bool {
	return a != nil && db != nil && a.db == db && a.currentResultGeneration() == generation
}

func (a *App) queueManualQueryUpdate(db *sql.DB, generation uint64, update func()) {
	if update == nil {
		return
	}
	a.queueUpdateDraw(func() {
		if a.manualQueryResultIsCurrent(db, generation) {
			update()
		}
	})
}

// queueManualQueryCompletion keeps the lifecycle marked running until the
// event loop applies (or rejects) the completed result. This prevents export
// and other result actions from observing the old grid during the handoff.
func (a *App) queueManualQueryCompletion(db *sql.DB, generation uint64, finish func(), update func()) {
	a.queueUpdateDraw(func() {
		if finish != nil {
			finish()
		}
		if update != nil && a.manualQueryResultIsCurrent(db, generation) {
			update()
		}
	})
}

func isReadSQLToken(firstToken string) bool {
	switch firstToken {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA", "WITH":
		return true
	default:
		return false
	}
}

func readOnlyGuardBlockedMessage(connectionName, blockedToken string) string {
	return fmt.Sprintf(
		"%s Read-Only Guard on \"%s\" blocked a statement beginning with %s.\n\nThis convenience check inspects only the first SQL token. WITH, EXPLAIN, and PRAGMA can still have side effects; it is not database-enforced.\n\nUse database-enforced read-only credentials or grants for protection, or disable the guard to run this statement.",
		iconWarn,
		connectionName,
		blockedToken,
	)
}

func (a *App) handleQueryCancellation(err error) bool {
	if err == nil || (!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)) {
		return false
	}
	a.queueUpdateDraw(func() { a.showQueryCanceled() })
	return true
}

// showQueryError formats SQL errors with helpful context
func (a *App) showQueryError(err error, query string) {
	errMsg := err.Error()

	// Truncate long query in error display
	displayQuery := query
	if len(displayQuery) > 80 {
		displayQuery = displayQuery[:77] + "..."
	}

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

	message := fmt.Sprintf("%s Query error:\n\n%s", iconFail, errMsg)
	if displayQuery != "" {
		message += fmt.Sprintf("\n\nQuery: %s", displayQuery)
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
	a.queryStart = started
	a.queryCancel = cancel
	a.queryMu.Unlock()

	a.queueUpdateDraw(func() { a.updateStatusBar("", a.currentResultRowCount()) })
	stopTicker := make(chan struct{})
	go a.tickQueryStatus(stopTicker)

	var finishOnce sync.Once
	finish := func() {
		finishOnce.Do(func() {
			close(stopTicker)
			canceled := ctx.Err() == context.Canceled
			a.queryMu.Lock()
			a.queryRunning = false
			a.queryCancel = nil
			a.queryMu.Unlock()
			a.queueUpdateDraw(func() {
				if canceled {
					a.showQueryCanceled()
					return
				}
				a.updateStatusBar("", a.currentResultRowCount())
			})
		})
	}
	return ctx, finish, true
}

func (a *App) tickQueryStatus(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if !a.isQueryRunning() {
				return
			}
			a.queueUpdateDraw(func() { a.updateStatusBar("", a.currentResultRowCount()) })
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
	if !a.requestActiveQueryCancel() {
		return false
	}
	a.showQueryCanceled()
	return true
}

func (a *App) requestActiveQueryCancel() bool {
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
	return fmt.Sprintf("[yellow]Running %s — Esc/Ctrl+C cancel — %s[-]", age, truncateForDisplay(name, 22))
}

func newResultTable() *tview.Table {
	return tview.NewTable().SetBorders(true).SetSelectable(true, true).SetFixed(1, 0)
}
