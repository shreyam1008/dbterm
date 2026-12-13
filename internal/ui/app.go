package ui

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	backupcore "github.com/shreyam1008/dbterm/internal/backup"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/history"
)

// ── Catppuccin Mocha ──────────────────────────────────────────────────
var (
	bg           = tcell.NewRGBColor(30, 30, 46)    // #1e1e2e  base
	mantle       = tcell.NewRGBColor(24, 24, 37)    // #181825  mantle
	crust        = tcell.NewRGBColor(17, 17, 27)    // #11111b  crust
	green        = tcell.NewRGBColor(166, 227, 161) // #a6e3a1  green
	surface0     = tcell.NewRGBColor(49, 50, 68)    // #313244  surface0
	surface1     = tcell.NewRGBColor(69, 71, 90)    // #45475a  surface1
	red          = tcell.NewRGBColor(243, 139, 168) // #f38ba8  red
	peach        = tcell.NewRGBColor(255, 180, 150) // #ffb496  peach
	blue         = tcell.NewRGBColor(137, 180, 250) // #89b4fa  blue
	mauve        = tcell.NewRGBColor(203, 166, 247) // #cba6f7  mauve
	yellow       = tcell.NewRGBColor(249, 226, 175) // #f9e2af  yellow
	teal         = tcell.NewRGBColor(148, 226, 213) // #94e2d5  teal
	text         = tcell.NewRGBColor(205, 214, 244) // #cdd6f4  text
	subtext0     = tcell.NewRGBColor(166, 173, 200) // #a6adc8  subtext0
	overlay0     = tcell.NewRGBColor(108, 112, 134) // #6c7086  overlay0
	insertRowBG  = tcell.NewRGBColor(32, 58, 43)
	updateRowBG  = tcell.NewRGBColor(61, 55, 31)
	updateCellBG = tcell.NewRGBColor(91, 75, 31)
	deleteRowBG  = tcell.NewRGBColor(63, 34, 43)
)

// App holds all TUI state for the dbterm application
type App struct {
	app                    *tview.Application
	db                     *sql.DB
	pages                  *tview.Pages
	store                  *config.Store
	settings               *config.Settings
	keymap                 *actionKeymap
	historyMgr             *history.Manager
	backupStore            *backupcore.Store
	profilerStore          *profiler.Store
	buildInfo              BuildInfo
	startupNotice          string
	startupNoticeRecovered bool

	// Backup Center keeps its original caller across internal refreshes and
	// nested forms so Esc returns to the exact panel that opened it.
	backupCenterReturnPage   string
	backupCenterReturnFocus  tview.Primitive
	backupCenterSelectedJob  string
	backupCenterSelectedCopy string
	profilerReturnPage       string
	profilerReturnFocus      tview.Primitive
	profilerSelectedAnchor   string
	profilerAnchorID         string
	profilerTableChanges     map[string]profiler.TableSummary
	helpReturnPage           string
	helpReturnFocus          tview.Primitive
	dbType                   config.DBType
	dbName                   string // name of current connection (from config)
	activeConn               *config.ConnectionConfig
	activeProfile            *config.ConnectionConfig // saved login before a picker chose a temporary database

	// Main UI components
	tables                *tview.List
	databaseObjects       map[int]databaseObjectListItem
	tableIdentifiers      map[int]string
	tableIndexes          map[string]int
	tableMatches          tableMatchCache
	tableColumnItems      map[int]sidebarColumnRef
	tableOrder            []string
	tableSidebarItems     int
	tableSearch           string
	expandedSidebarTable  string
	sidebarColumnMetadata map[string][]sidebarColumnMeta
	sidebarMetadataLoads  map[string]bool
	sidebarSearchIndex    []sidebarSearchEntry
	sidebarSearchLookup   sidebarSearchLookup
	sidebarRenderedSearch sidebarSelection
	databaseObjectCount   int
	selectedTable         string
	activeTable           string          // table whose rows are currently visible
	visitedTables         map[string]bool // tables opened during the active connection
	tableResultsActive    bool
	resultPositions       map[string]resultSelectionState // remembered cursor/scroll position per table
	resultColumnSearch    string                          // type-ahead search while the result header row is active
	resultFilter          *resultValueFilter
	resultFilters         map[string]*resultValueFilter // remembered per table for the active connection
	copiedCellValue       string
	hasCopiedCellValue    bool
	copiedCellSystem      bool
	copiedCellIsNull      bool
	clipboardGeneration   atomic.Uint64
	objectGeneration      atomic.Uint64
	loadingGeneration     atomic.Uint64
	loadingMu             sync.Mutex
	loadingReturns        map[uint64]loadingReturnState
	results               *tview.Table
	resultCaption         resultCaption
	resultFind            string
	queryInput            *tview.TextArea
	queryDrafts           map[queryDraftKey]queryNotebook
	notebook              queryNotebook
	queryTabBar           *actionBar
	sqlCompletionView     *tview.Table
	sqlCompletionState    sqlCompletionState
	sqlCompletionCatalog  sqlCompletionCatalog
	sqlCompletionRoutines []sqlCompletionRoutine
	sqlCompletionApplying bool
	workspaceBar          *actionBar
	statusBar             *actionBar
	statusGeneration      atomic.Uint64
	tableCount            int
	queryMu               sync.Mutex
	queryRunning          bool
	queryStartedAt        time.Time
	queryCancel           context.CancelFunc
	queryWarnings         []string
	queryWarningScheduled bool
	resultLimit           int // >0 preview rows, -1 means adaptive safe max
	resultExportMu        sync.Mutex
	resultExportRunning   bool
	resultExportCancel    context.CancelFunc

	// Pagination state
	pageProjection          *tableProjection // immutable shape of the currently displayed remote page
	pageOffset              int              // current OFFSET for paginated table browsing
	pageSize                int              // actual rows shown per page after safety limits
	totalRowCount           int              // exact when this read reaches the end; -1 otherwise
	resultGeneration        atomic.Uint64    // invalidates async result metadata updates
	sqlCompletionGeneration atomic.Uint64    // invalidates async autocomplete metadata
	sidebarSearchGeneration atomic.Uint64    // debounces lazy metadata while type-ahead changes
	resultNavStack          []resultNavigationState

	// Layout components for scaling
	rightFlex *tview.Flex
	mainFlex  *tview.Flex

	// Sidebar resizing is session-local. Dragging the Tables panel's right
	// border updates the fixed width without disturbing the responsive stack.
	sidebarWidth    int
	sidebarDragging bool
	lastClick       struct {
		x, y   int
		page   string
		action tview.MouseAction
	}

	// Sorting state
	sortColumn int    // current sort column index (-1 = none)
	sortAsc    bool   // true = ascending
	sortMode   string // "page" for local visible-row sort, "server" for table ORDER BY

	// UI state
	tableExpanded      bool // results fullscreen mode
	lastScreenW        int
	lastScreenH        int
	focusedPanel       tview.Primitive // cached focus target (avoids lock-unsafe GetFocus calls)
	paletteReturnFocus tview.Primitive
	paletteReturnPage  string
	guideResize        func(width int)
	dashboardResize    func(width int)
	dashboardSelection string

	// Import runtime state
	importMu              sync.Mutex
	importRunning         bool
	importCancelRequested bool
	importCancel          func()
	importCancelNotify    func()

	// Column width state
	colWidthOverrides map[string]int // per-column widths (column name → width)
}

// BuildInfo is immutable metadata shown by the in-app Version & Update page.
type BuildInfo struct {
	Version     string
	ReleaseName string
	Commit      string
	Repository  string
}

// NewApp creates a new dbterm application instance
func NewApp() *App {
	return NewAppWithBuildInfo(BuildInfo{
		Version:    "dev",
		Commit:     "dev",
		Repository: "shreyam1008/dbterm",
	})
}

// NewAppWithBuildInfo creates an application with release metadata supplied by
// the main package, which owns the embedded release manifest and linker values.
func NewAppWithBuildInfo(buildInfo BuildInfo) *App {
	store, err := config.LoadStore()
	if store == nil {
		store = &config.Store{}
	}
	startupNotice := store.RecoveryNotice()
	startupNoticeRecovered := startupNotice != ""
	if err != nil {
		fmt.Printf("⚠ Warning: could not safely load saved connections: %v\n", err)
		startupNotice = fmt.Sprintf("Saved connections need attention: %v", err)
		startupNoticeRecovered = false
	}

	historyMgr, historyErr := history.NewManager(history.DefaultMaxEntriesPerConnection)
	if historyErr != nil {
		fmt.Printf("⚠ Warning: query history disabled: %v\n", historyErr)
	}

	settings, settingsErr := config.LoadSettings()
	if settingsErr != nil {
		fmt.Printf("⚠ Warning: settings required attention: %v\n", settingsErr)
	}
	if settings == nil {
		settings = config.DefaultSettings()
	}

	keymap, keymapErr := newActionKeymap(settings)
	if keymapErr != nil {
		fmt.Printf("⚠ Warning: keymap config invalid, using defaults: %v\n", keymapErr)
		settings = config.DefaultSettings()
		keymap, keymapErr = newActionKeymap(settings)
		if keymapErr != nil {
			fmt.Printf("⚠ Warning: default keymap unavailable: %v\n", keymapErr)
		}
	}

	return &App{
		app:                    tview.NewApplication(),
		store:                  store,
		settings:               settings,
		keymap:                 keymap,
		historyMgr:             historyMgr,
		resultLimit:            defaultTablePreviewLimit,
		totalRowCount:          -1,
		buildInfo:              normalizeBuildInfo(buildInfo),
		startupNotice:          startupNotice,
		startupNoticeRecovered: startupNoticeRecovered,
	}
}

func (a *App) setupUI() {
	tview.Styles.PrimitiveBackgroundColor = bg
	tview.Styles.ContrastBackgroundColor = bg

	// init sorting state
	a.sortColumn = -1
	a.sortAsc = true

	// ── Results Table ──
	a.results = newResultTable()
	a.results.SetBorder(true).
		SetTitle(a.workspacePanelTitle(iconResults, "Results", actionFocusResults, "")).
		SetBorderColor(surface1).
		SetTitleColor(green)
	a.results.SetMouseCapture(a.handleResultMouse)
	a.results.SetDrawFunc(a.drawResultWelcome)

	// ── Tables List ──
	a.tables = tview.NewList().ShowSecondaryText(false)
	a.tables.SetBorder(true).
		SetTitle(a.workspacePanelTitle(iconTables, "Tables", actionFocusTables, "")).
		SetBorderColor(surface1).
		SetTitleColor(mauve)
	a.tables.SetInputCapture(a.handleTableListInput)
	a.tables.SetMouseCapture(a.handleTableListMouse)
	a.app.SetMouseCapture(a.handleWorkspaceMouse)

	// ── Query Input ──
	a.queryTabBar = newActionBar(a.runQueryTabAction)
	a.queryInput = a.newQueryEditor()
	a.notebook.appendEditor(a.queryInput)
	a.sqlCompletionView = newSQLCompletionView()
	a.sqlCompletionView.SetMouseCapture(a.handleCompletionMouse)

	// ── Status Bar ──
	a.workspaceBar = newActionBar(a.runWorkspaceAction)
	a.statusBar = newActionBar(a.runWorkspaceAction)
	a.updateStatusBar("", 0)

	// ── Layout ──
	a.rightFlex = tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(a.queryInput, 0, 1, false).
		AddItem(a.sqlCompletionView, 0, 0, false).
		AddItem(a.results, 0, 4, false) // Results get 80% vertical space

	a.mainFlex = tview.NewFlex().
		SetDirection(tview.FlexColumn)

	mainLayout := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(a.workspaceBar, 1, 0, false).
		AddItem(a.mainFlex, 0, 1, true).
		AddItem(a.statusBar, 1, 0, false)

	a.pages = tview.NewPages()
	a.pages.AddPage("main", mainLayout, true, false)
	a.applyResponsiveLayout(120, 40)

	// ── Results table input: sort on 's', key navigation, column width ──
	a.results.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyCtrlF {
			a.showResultFind()
			return nil
		}
		if a.handleResultColumnInput(event) {
			return nil
		}

		if shortcut, ok := plainShortcutRune(event); ok {
			switch shortcut {
			case 'n':
				a.findLoadedCell(event.Rune() == 'N')
				return nil
			case 'd':
				a.compareLoadedRows()
				return nil
			case 'y':
				a.showRowCopy()
				return nil
			case 'c':
				a.copyCurrentResultCell()
				return nil
			case 'a':
				a.autoFitResultColumns()
				return nil
			case '/':
				a.showResultFilterModal()
				return nil
			case 'v':
				a.filterSelectedResultColumnByClipboard()
				return nil
			case 'f':
				a.exploreSelectedRelationships()
				return nil
			case 's':
				// Sort by current column.
				row, col := a.results.GetSelection()
				a.toggleSort(col)
				if row <= 0 {
					row = 1
				}
				a.results.Select(row, col)
				return nil
			case ' ':
				a.toggleCurrentResultRowSelection()
				return nil
			case ']':
				a.nextPage()
				return nil
			case '[':
				a.prevPage()
				return nil
			}
		}

		// Pagination: PgDn/PgUp for next/prev page, Home/End for first/last page
		switch event.Key() {
		case tcell.KeyPgDn:
			a.nextPage()
			return nil
		case tcell.KeyPgUp:
			a.prevPage()
			return nil
		case tcell.KeyHome:
			a.firstPage()
			return nil
		case tcell.KeyEnd:
			a.lastPage()
			return nil
		}

		// Plain +/- adjusts one column. >/< and 0 remain terminal-safe
		// fallbacks for resizing/resetting all columns.
		switch resultSizeShortcutFor(event) {
		case resultSizeSelectedIncrease:
			_, col := a.results.GetSelection()
			a.adjustColumnWidth(col, colWidthStep)
			return nil
		case resultSizeSelectedDecrease:
			_, col := a.results.GetSelection()
			a.adjustColumnWidth(col, -colWidthStep)
			return nil
		case resultSizeAllIncrease:
			a.resizeAllColumns(1)
			return nil
		case resultSizeAllDecrease:
			a.resizeAllColumns(-1)
			return nil
		case resultSizeAllReset:
			a.resetColumnWidths()
			return nil
		}

		if event.Key() == tcell.KeyEnter {
			row, _ := a.results.GetSelection()
			if row > 0 {
				a.showRowDetail(row)
				return nil
			}
		}
		return event
	})
	header := false
	a.results.SetSelectionChangedFunc(func(row, _ int) {
		// Position is drawn on the grid border. Contextual commands only
		// change when crossing between the header and data.
		if header != (row == 0) {
			header = row == 0
			a.updateStatusBar("", a.currentResultRowCount())
		}
	})

}

func (a *App) newQueryEditor() *tview.TextArea {
	editor := tview.NewTextArea().
		SetPlaceholder(" Write SQL here  ·  Enter to run  ·  Ctrl+Space for ideas").
		SetTextStyle(tcell.StyleDefault.Foreground(text).Background(mantle)).
		SetSelectedStyle(tcell.StyleDefault.Foreground(crust).Background(blue)).
		SetPlaceholderStyle(tcell.StyleDefault.Foreground(subtext0).Background(mantle))
	editor.SetBorder(true).
		SetTitle(a.workspacePanelTitle(iconQuery, "Query", actionFocusQuery, "")).
		SetBorderColor(surface1).
		SetTitleColor(blue).
		SetBackgroundColor(mantle)
	editor.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEnter {
			// Alt+Enter or Shift+Enter = insert newline (let tview handle it)
			if event.Modifiers()&tcell.ModAlt != 0 || event.Modifiers()&tcell.ModShift != 0 {
				return event
			}
			// Plain Enter = execute query
			a.hideSQLCompletions()
			query := editor.GetText()
			if query == "" {
				a.ShowAlert(fmt.Sprintf("%s No query to execute.\n\nType a SQL query and press Enter.", iconInfo), "main")
				return nil
			}
			a.ExecuteQuery(query)
			return nil
		}
		return event
	})
	editor.SetChangedFunc(func() { a.refreshSQLCompletions(false) })
	editor.SetMovedFunc(func() { a.refreshSQLCompletions(false) })
	return editor
}

// updateStatusBar refreshes the bottom status bar with current state
func (a *App) updateStatusBar(extra string, rowCount int) {
	if a.statusBar == nil {
		return
	}
	a.statusGeneration.Add(1)
	width, _ := a.getScreenSize()
	if a.workspaceBar != nil {
		a.workspaceBar.SetText(a.workspaceBarText(width))
	}
	if running := a.queryRunningStatus(width, time.Now()); running != "" {
		a.statusBar.SetText(` ["cancel"]` + running + `[""]`)
		return
	}
	if extra != "" {
		remaining := width - tview.TaggedStringWidth(extra) - 4
		if remaining >= 25 {
			extra += "  " + a.statusActionText(remaining)
		}
		a.statusBar.SetText(" " + extra)
		return
	}
	a.statusBar.SetText(" " + a.statusActionText(width))
}

// setFocusWithColor sets focus to a panel and updates border colors to indicate active panel
func (a *App) setFocusWithColor(target tview.Primitive) {
	if a.tableExpanded && (target == a.tables || target == a.queryInput) {
		a.setResultsExpanded(false)
	}
	// Reset all panel borders to inactive color
	a.tables.SetBorderColor(surface1)
	a.queryInput.SetBorderColor(surface1)
	a.results.SetBorderColor(surface1)

	// Set the focused panel border to its accent color
	switch target {
	case a.tables:
		a.tables.SetBorderColor(mauve)
	case a.queryInput:
		a.queryInput.SetBorderColor(blue)
	case a.results:
		a.results.SetBorderColor(green)
	}

	a.app.SetFocus(target)
	a.focusedPanel = target
	if target == a.queryInput {
		a.refreshSQLCompletions(false)
	} else {
		a.hideSQLCompletions()
	}
	// Refresh status bar so context-sensitive footer hints update
	a.updateStatusBar("", a.currentResultRowCount())
}

func (a *App) restorePageFocus(page string, focus tview.Primitive) {
	if a.app == nil || (page != "" && a.pages != nil && !a.pages.HasPage(page)) {
		return
	}
	if page == "main" {
		switch focus {
		case a.tables, a.queryInput, a.results:
			if focus != nil {
				a.setFocusWithColor(focus)
				return
			}
		}
		if a.tableExpanded {
			a.setFocusWithColor(a.results)
		} else if a.focusedPanel != nil {
			a.setFocusWithColor(a.focusedPanel)
		} else if a.tables != nil {
			a.setFocusWithColor(a.tables)
		}
		return
	}
	if focus != nil {
		a.app.SetFocus(focus)
	}
}

// cycleFocus cycles Tab focus: Tables → Query → Results → Tables
func (a *App) cycleFocus() {
	current := a.app.GetFocus()
	switch current {
	case a.tables:
		a.setFocusWithColor(a.queryInput)
	case a.queryInput:
		a.setFocusWithColor(a.results)
	default:
		a.setFocusWithColor(a.tables)
	}
}

// cycleFocusReverse mirrors the standard Shift+Tab convention while keeping
// each panel's cursor and type-ahead search exactly where the user left it.
func (a *App) cycleFocusReverse() {
	current := a.app.GetFocus()
	switch current {
	case a.tables:
		a.setFocusWithColor(a.results)
	case a.results:
		a.setFocusWithColor(a.queryInput)
	default:
		a.setFocusWithColor(a.tables)
	}
}

// toggleExpandResults toggles between fullscreen results and normal layout
func (a *App) toggleExpandResults() {
	a.setResultsExpanded(!a.tableExpanded)
	a.setFocusWithColor(a.results)
}

func (a *App) setResultsExpanded(expanded bool) {
	if a.tableExpanded == expanded {
		return
	}
	a.tableExpanded = expanded
	if !expanded {
		w, h := a.getScreenSize()
		a.lastScreenW = 0
		a.lastScreenH = 0
		a.applyResponsiveLayout(w, h)
		return
	}
	a.mainFlex.Clear()
	a.mainFlex.SetDirection(tview.FlexColumn)
	a.mainFlex.AddItem(a.results, 0, 1, true)
	a.updateResultTitle()
}

// toggleSort updates sort state and applies it
func (a *App) toggleSort(col int) {
	if a.results == nil || col < 0 || col >= a.results.GetColumnCount() {
		a.resetSort()
		a.updateStatusBar("", a.currentResultRowCount())
		return
	}

	previous := a.captureResultNavigationState()

	// Toggle sort direction if same column, else reset to ascending.
	if a.sortColumn == col {
		a.sortAsc = !a.sortAsc
	} else {
		a.sortColumn = col
		a.sortAsc = true
	}

	// Table browsing can be safely re-issued with ORDER BY so pagination is sorted
	// across the full table, not just the rows currently loaded in the UI.
	if a.isTableResultActive() {
		a.sortMode = "server"
		a.pageOffset = 0
		direction := "ascending"
		if !a.sortAsc {
			direction = "descending"
		}
		a.loadCurrentTableAsync(tableLoadOptions{
			loadingText:  fmt.Sprintf("Sorting %s...", direction),
			cancelText:   "Press Esc to cancel sorting.",
			canceledText: "Sort canceled",
			errorText:    "Could not sort table results",
			rollback: func() {
				a.restoreResultNavigationState(previous)
			},
		})
		return
	}

	a.applySort()
	a.updateStatusBar("", a.currentResultRowCount())
}

func (a *App) resetSort() {
	a.sortColumn = -1
	a.sortAsc = true
	a.sortMode = ""
}

func (a *App) isTableResultActive() bool {
	return a.selectedTable != "" && a.tableResultsActive
}

func (a *App) effectiveResultLimit() int {
	if a.resultLimit == 0 {
		return defaultTablePreviewLimit
	}
	return a.resultLimit
}

func (a *App) currentPageLimit() int {
	if a.pageSize > 0 {
		return a.pageSize
	}
	limit := a.effectiveResultLimit()
	if limit > 0 {
		return limit
	}
	return 0
}

func (a *App) setResultLimit(limit int) {
	if limit == 0 {
		limit = defaultTablePreviewLimit
	}
	if limit != adaptiveTablePreviewLimit && limit < tablePreviewSteps[0] {
		limit = tablePreviewSteps[0]
	}
	if a.resultLimit == limit {
		return
	}

	prevLimit := a.resultLimit
	prevOffset := a.pageOffset
	prevPageSize := a.pageSize
	prevTotal := a.totalRowCount
	restorePrevious := func() {
		a.resultLimit = prevLimit
		a.pageOffset = prevOffset
		a.pageSize = prevPageSize
		a.totalRowCount = prevTotal
	}
	a.resultLimit = limit
	if a.isQueryRunning() || !a.isTableResultActive() {
		// The current query owns its captured limit. Changing a preference
		// must not claim its result generation or replay the SQL.
		a.flashStatus("[#94e2d5]Next query: "+a.resultLimitReadable()+" · Run again to apply[-]", a.currentResultRowCount(), 2500*time.Millisecond)
		return
	}
	a.pageOffset = 0 // reset to first page when page size changes
	a.pageSize = 0
	a.totalRowCount = -1
	if a.db == nil {
		a.advanceResultGeneration()
		a.updateStatusBar("", a.currentResultRowCount())
		return
	}

	request, err := a.prepareTableResultRequest()
	if err != nil || request == nil {
		restorePrevious()
		a.advanceResultGeneration()
		if err == nil {
			err = fmt.Errorf("table result request is unavailable")
		}
		a.ShowAlert(fmt.Sprintf("%s Could not change preview rows:\n\n%v", iconWarn, err), "main")
		return
	}

	returnFocus := a.app.GetFocus()
	restoreFocus := func() {
		switch returnFocus {
		case a.tables, a.queryInput, a.results:
			a.setFocusWithColor(returnFocus)
		case nil:
			return
		default:
			a.app.SetFocus(returnFocus)
		}
	}
	a.runTableResultRequestAsync(
		request,
		fmt.Sprintf("Loading %s...", a.resultLimitReadable()),
		"Press Esc to cancel changing preview rows.",
		tableResultAsyncCallbacks{
			rollback: restorePrevious,
			onCancel: func() {
				restoreFocus()
				a.flashStatus("[yellow]Preview row change canceled[-]", a.currentResultRowCount(), 1400*time.Millisecond)
			},
			onError: func(loadErr error) {
				restoreFocus()
				a.ShowAlert(fmt.Sprintf("%s Could not change preview rows:\n\n%v", iconWarn, loadErr), "main")
			},
			onSuccess: func() {
				restoreFocus()
				label := a.resultLimitReadable()
				if a.dbType == config.CloudflareD1 && a.pageSize > 0 && a.pageSize < tablePreviewSteps[0] {
					label = fmt.Sprintf("%d per page (D1 response limit)", a.pageSize)
				}
				a.flashStatus(fmt.Sprintf("[green]%s Preview %s[-]", iconRefresh, label), a.currentResultRowCount(), 1400*time.Millisecond)
			},
		},
	)
}

func (a *App) increaseResultLimit() {
	current := a.effectiveResultLimit()
	if current == adaptiveTablePreviewLimit {
		return
	}
	next := adaptiveTablePreviewLimit
	for _, step := range tablePreviewSteps {
		if step > current {
			next = step
			break
		}
	}
	a.setResultLimit(next)
}

func (a *App) decreaseResultLimit() {
	current := a.effectiveResultLimit()
	if current == adaptiveTablePreviewLimit {
		a.setResultLimit(tablePreviewSteps[len(tablePreviewSteps)-1])
		return
	}

	prev := tablePreviewSteps[0]
	for _, step := range tablePreviewSteps {
		if step >= current {
			break
		}
		prev = step
	}
	a.setResultLimit(prev)
}

func (a *App) toggleAdaptiveResultLimit() {
	if a.effectiveResultLimit() == adaptiveTablePreviewLimit {
		a.setResultLimit(defaultTablePreviewLimit)
		return
	}
	a.setResultLimit(adaptiveTablePreviewLimit)
}

func (a *App) resultLimitReadable() string {
	if a.effectiveResultLimit() == adaptiveTablePreviewLimit {
		return "safe max"
	}
	return fmt.Sprintf("%d rows", a.effectiveResultLimit())
}

func (a *App) setSortHeaderIndicator() {
	a.refreshResultColumnHeaders()
}

func stripSortIndicator(text string) string {
	name := strings.TrimSpace(text)
	name = strings.TrimSuffix(strings.TrimSuffix(name, " ▲"), " ▼")
	return name
}

func (a *App) setupKeyBindings() {
	a.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		page, _ := a.pages.GetFrontPage()
		action, hasAction := a.resolveAction(event)

		// Ctrl+C cancels active work before quitting (except row details modal).
		if event.Key() == tcell.KeyCtrlC {
			if a.isQueryRunning() {
				a.cancelActiveQuery()
				return nil
			}

			if a.isImportRunning() {
				a.requestImportCancel()
				return nil
			}

			if a.cancelActiveResultExport() {
				return nil
			}

			// Cancellable loading overlays handle Ctrl+C exactly like Esc and
			// remain visible until their worker reports the final safe outcome.
			if page == "loading" || page == pageRowDetails {
				// tview treats the original Ctrl+C as an application quit.
				return tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)
			}

			a.cleanup()
			a.app.Stop()
			return nil
		}

		// Escape Handling
		if event.Key() == tcell.KeyEscape {
			// The visible workspace owns query cancellation. Front overlays such as
			// the palette, filter builder, and loading modal must receive the Esc
			// promised by their own footer/cancel text.
			if page == "main" && a.isQueryRunning() {
				a.cancelActiveQuery()
				return nil
			}

			current := a.app.GetFocus()
			if page == "main" && current == a.queryInput && a.handleSQLCompletionKey(event) {
				return nil
			}
			if page == "main" && current == a.results && a.hasActiveResultColumnSearch() {
				a.clearResultColumnSearch()
				return nil
			}
			// Let the Tables list clear an active type-ahead search first.
			if current == a.tables && a.hasActiveTableSearch() {
				return event
			}
			if page == "main" && a.tableExpanded {
				a.toggleExpandResults()
				return nil
			}
			// In filtered table results, Esc removes the filter before
			// returning to the Dashboard.
			if page == "main" && current == a.results && a.isTableResultActive() && a.activeResultFilter(a.selectedTable) != nil {
				a.clearResultFilterAndReload()
				return nil
			}
			// If in query input, unfocus to tables
			if current == a.queryInput {
				a.setFocusWithColor(a.tables)
				return nil
			}
			// If anywhere else in main view, go back to dashboard
			if page == "main" {
				if current == a.results {
					a.resetCurrentResultPosition()
				}
				a.pages.HidePage("main")
				a.showDashboard()
				return nil
			}
			return event
		}

		// Backspace Handling
		if event.Key() == tcell.KeyBackspace || event.Key() == tcell.KeyBackspace2 {
			current := a.app.GetFocus()
			// Let the Tables list edit an active type-ahead search.
			if current == a.tables && a.hasActiveTableSearch() {
				return event
			}
			// If in query input, let it delete text
			if current == a.queryInput {
				return event
			}
			if page == "main" && current == a.results && a.hasActiveResultColumnSearch() {
				return event
			}
			// Related-row hops keep a navigation stack. In Results,
			// Backspace returns through it before using the normal Dashboard path.
			if page == "main" && current == a.results && a.navigateBackFromRelationship() {
				return nil
			}
			// If anywhere else (tables/results), go back to dashboard
			if page == "main" {
				a.pages.HidePage("main")
				a.showDashboard()
				return nil
			}
		}

		// Loading overlays own the keyboard until they finish or Esc cancels.
		// This prevents a background completion from stealing focus from a
		// page opened on top of the operation.
		if page == "loading" || page == "createSQLite" || page == instantBackupPage || page == pageBackupForm || page == pageBackupConnectionPicker || page == pageBackupCopies || page == pageBackupCopyForm || page == pageBackupCopyHistory || page == pageBackupCopyRetention || page == pageBackupCopyInspect || page == pageBackupFileSets || page == pageBackupFileSetForm || page == pageBackupFileSetDelete || page == pageImportProgressModal || page == pageResultExport || page == pageResultExportProgress {
			return event
		}

		if page == "main" && a.app.GetFocus() == a.queryInput && a.handleSQLCompletionKey(event) {
			return nil
		}

		// Backup views own their refresh, filter, and navigation keys.
		if page == pageBackupCenter || page == "backupActivity" || page == "backupAgentLogs" || page == "backupRunDetails" {
			return event
		}

		// Keep commands scoped to their visible owner. In particular Ctrl+F5
		// must not replace a form, inspector or pending confirmation.
		switch page {
		case pageResultFilter, pageRowDetails, pageCloseQueryTab, pageResultFind, pageRowCopy, pageProfilerDiffDetail, pageProfilerCellDetail, pageBackupComparison, "confirmDelete", "alert":
			return event
		case pageCommandPalette:
			if !hasAction || action != actionCommandPalette {
				return event
			}
		}
		// F5 — Refresh currently selected table results (preserve selection/sort)
		// Ctrl+F5 — Full refresh (reload table list + results)
		if event.Key() == tcell.KeyF5 && page == "main" {
			if event.Modifiers()&tcell.ModCtrl != 0 {
				a.refreshDataAsync()
				return nil
			}
			if a.selectedTable != "" {
				a.refreshCurrentTableAsync()
				return nil
			}
			return nil
		}

		if hasAction {
			switch action {
			case actionCommandPalette:
				a.showCommandPalette()
				return nil
			case actionHelp:
				if page == "help" {
					a.closeHelp()
				} else {
					a.showHelp()
				}
				return nil
			case actionDashboard:
				if page != "dashboard" {
					if page == "main" {
						a.pages.HidePage(page)
					} else {
						if page == "help" {
							a.guideResize = nil
						}
						a.pages.RemovePage(page)
					}
					a.showDashboard()
				}
				return nil
			case actionSettings:
				if page != pageSettings {
					a.showSettings()
				}
				return nil
			case actionServices:
				// Show service dashboard from anywhere.
				a.showServiceDashboard()
				return nil
			case actionBackupCenter:
				a.showBackupCenter()
				return nil
			case actionChangeProfiler:
				a.showChangeProfiler()
				return nil
			}
		}

		if page != "main" {
			return event
		}

		if !hasAction && a.handleQueryTabKey(event) {
			return nil
		}

		// Tab — cycle focus between panels
		if event.Key() == tcell.KeyTab {
			a.cycleFocus()
			return nil
		}
		if event.Key() == tcell.KeyBacktab {
			a.cycleFocusReverse()
			return nil
		}

		// Modifier-aware result sizing. Ctrl changes every column; Alt changes
		// the number of rows fetched per page. Plain keys continue to the
		// Results primitive, where they resize only the selected column.
		switch resultSizeShortcutFor(event) {
		case resultSizeAllIncrease:
			if resultSizeHasControlModifier(event) {
				a.resizeAllColumns(1)
				return nil
			}
		case resultSizeAllDecrease:
			if resultSizeHasControlModifier(event) {
				a.resizeAllColumns(-1)
				return nil
			}
		case resultSizeAllReset:
			if resultSizeHasControlModifier(event) {
				a.resetColumnWidths()
				return nil
			}
		case resultSizeRowsIncrease:
			a.increaseResultLimit()
			return nil
		case resultSizeRowsDecrease:
			a.decreaseResultLimit()
			return nil
		case resultSizeRowsToggle:
			a.toggleAdaptiveResultLimit()
			return nil
		}

		if hasAction {
			switch action {
			case actionFocusTables:
				a.setFocusWithColor(a.tables)
				return nil
			case actionFocusQuery:
				// If query editor is already focused, let the event pass through.
				// This helps international keyboard layouts that rely on AltGr combos.
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.setFocusWithColor(a.queryInput)
				return nil
			case actionFocusResults:
				a.setFocusWithColor(a.results)
				return nil
			case actionFullscreen:
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.toggleExpandResults()
				return nil
			case actionBackup:
				a.showBackupModal()
				return nil
			case actionImportDump:
				a.showImportModal()
				return nil
			case actionInspectSchema:
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.showSelectedTableMetadata()
				return nil
			case actionSelectAll:
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.selectAllResultRows()
				return nil
			case actionClearSelection:
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.clearResultRowSelection()
				return nil
			case actionExportCSV:
				if a.app.GetFocus() == a.queryInput {
					return event
				}
				a.exportCurrentResultsToCSV()
				return nil
			case actionHistory:
				a.showHistoryModal()
				return nil
			}
		}

		return event
	})
}

func (a *App) resolveAction(event *tcell.EventKey) (keymapAction, bool) {
	if a == nil || a.keymap == nil {
		return "", false
	}
	return a.keymap.Resolve(event)
}

func isIncreaseKey(event *tcell.EventKey) bool {
	r := event.Rune()
	return r == '+' || r == '='
}

func isDecreaseKey(event *tcell.EventKey) bool {
	if event.Key() == tcell.KeyCtrlUnderscore {
		return true
	}
	r := event.Rune()
	return r == '-' || r == '_'
}

func isZeroKey(event *tcell.EventKey) bool {
	return event.Rune() == '0'
}

type resultSizeShortcut uint8

const (
	resultSizeNone resultSizeShortcut = iota
	resultSizeSelectedIncrease
	resultSizeSelectedDecrease
	resultSizeAllIncrease
	resultSizeAllDecrease
	resultSizeAllReset
	resultSizeRowsIncrease
	resultSizeRowsDecrease
	resultSizeRowsToggle
)

func resultSizeHasControlModifier(event *tcell.EventKey) bool {
	return event != nil && (event.Modifiers()&tcell.ModCtrl != 0 || event.Key() == tcell.KeyCtrlUnderscore)
}

func resultSizeShortcutFor(event *tcell.EventKey) resultSizeShortcut {
	if event == nil {
		return resultSizeNone
	}

	modifiers := event.Modifiers()
	hasCtrl := resultSizeHasControlModifier(event)
	hasAlt := modifiers&tcell.ModAlt != 0
	hasMeta := modifiers&tcell.ModMeta != 0

	if hasCtrl && !hasAlt && !hasMeta {
		switch {
		case isIncreaseKey(event):
			return resultSizeAllIncrease
		case isDecreaseKey(event):
			return resultSizeAllDecrease
		case isZeroKey(event):
			return resultSizeAllReset
		}
		return resultSizeNone
	}

	if hasAlt && !hasCtrl && !hasMeta {
		switch {
		case isIncreaseKey(event):
			return resultSizeRowsIncrease
		case isDecreaseKey(event):
			return resultSizeRowsDecrease
		case isZeroKey(event):
			return resultSizeRowsToggle
		}
		return resultSizeNone
	}

	if hasCtrl || hasAlt || hasMeta {
		return resultSizeNone
	}

	switch event.Rune() {
	case '+', '=':
		return resultSizeSelectedIncrease
	case '-', '_':
		return resultSizeSelectedDecrease
	case '>':
		return resultSizeAllIncrease
	case '<':
		return resultSizeAllDecrease
	case '0':
		return resultSizeAllReset
	default:
		return resultSizeNone
	}
}

// ── Column width helpers ──

const (
	colWidthStep   = 4
	minColWidth    = 8
	defaultColBase = 30
)

// Resolve widths once per loaded page so scrolling does not move columns.
func (a *App) applyColumnWidths() {
	if a == nil || a.results == nil {
		return
	}
	rowCount := a.results.GetRowCount()
	colCount := a.results.GetColumnCount()
	if rowCount == 0 || colCount == 0 {
		return
	}

	screenW, _ := a.getScreenSize()
	maxW := max(minColWidth, screenW)

	for c := 0; c < colCount; c++ {
		name := a.resultColumnName(c)
		w, manual := a.colWidthOverrides[name]
		expansion := 0
		if !manual {
			w = a.fittedColumnWidth(c, name)
			if c == colCount-1 {
				expansion = 1 // Extend the last field into unused space.
			}
		}
		w = clamp(w, minColWidth, maxW)
		for r := 0; r < rowCount; r++ {
			if cell := a.results.GetCell(r, c); cell != nil {
				cell.SetMaxWidth(w).SetExpansion(expansion)
			}
		}
	}
	a.refreshResultColumnHeaders()
}

// adjustColumnWidth changes the width of a single column by delta characters.
func (a *App) adjustColumnWidth(col, delta int) {
	name := a.resultColumnName(col)
	if name == "" {
		return
	}
	if a.colWidthOverrides == nil {
		a.colWidthOverrides = make(map[string]int)
	}
	screenW, _ := a.getScreenSize()
	maxW := max(minColWidth, screenW)

	current := a.results.GetCell(0, col).MaxWidth
	newW := clamp(current+delta, minColWidth, maxW)
	a.colWidthOverrides[name] = newW
	a.applyColumnWidths()

	message := fmt.Sprintf("[teal]%s width → %d[-]", tview.Escape(name), newW)
	if err := a.persistColumnWidths(); err != nil {
		message = "[yellow]Width changed for this session, but could not be saved[-]"
	}
	a.flashStatus(message, a.currentResultRowCount(), 1200*time.Millisecond)
}

// resizeAllColumns adjusts every visible column by one step.
func (a *App) resizeAllColumns(delta int) {
	if a == nil || a.results == nil || delta == 0 {
		return
	}
	if a.colWidthOverrides == nil {
		a.colWidthOverrides = make(map[string]int)
	}
	screenW, _ := a.getScreenSize()
	maxW := max(minColWidth, screenW)
	changed := false
	for col := 0; col < a.results.GetColumnCount(); col++ {
		name := a.resultColumnName(col)
		if name == "" {
			continue
		}
		current := a.results.GetCell(0, col).MaxWidth
		width := clamp(current+delta*colWidthStep, minColWidth, maxW)
		if width != current {
			changed = true
		}
		a.colWidthOverrides[name] = width
	}
	if !changed {
		return
	}
	a.applyColumnWidths()

	message := "[teal]All columns narrowed[-]"
	if delta > 0 {
		message = "[teal]All columns widened[-]"
	}
	if err := a.persistColumnWidths(); err != nil {
		message = "[yellow]Widths changed for this session, but could not be saved[-]"
	}
	a.flashStatus(message, a.currentResultRowCount(), 1200*time.Millisecond)
}

// resetColumnWidths returns to automatic page sizing.
func (a *App) resetColumnWidths() {
	a.colWidthOverrides = nil
	a.applyColumnWidths()
	message := "[green]Column widths reset[-]"
	if err := a.persistColumnWidths(); err != nil {
		message = "[yellow]Widths reset for this session, but could not be saved[-]"
	}
	a.flashStatus(message, a.currentResultRowCount(), 1200*time.Millisecond)
}

// clearColumnOverrides resets widths for non-table query results.
func (a *App) clearColumnOverrides() {
	a.colWidthOverrides = nil
}

func (a *App) restoreColumnWidths(table string) {
	a.colWidthOverrides = nil
	if a == nil || a.settings == nil {
		return
	}
	connection, ok := a.tablePreferenceKey()
	if !ok {
		return
	}
	columns := a.settings.TableColumnWidths[connection][table]
	if len(columns) == 0 {
		return
	}
	a.colWidthOverrides = make(map[string]int, len(columns))
	for column, width := range columns {
		a.colWidthOverrides[column] = width
	}
}

func (a *App) persistColumnWidths() error {
	if a == nil || a.settings == nil || !a.isTableResultActive() {
		return nil
	}
	connection, ok := a.tablePreferenceKey()
	if !ok {
		return nil
	}
	if a.settings.TableColumnWidths == nil {
		a.settings.TableColumnWidths = make(map[string]map[string]map[string]int)
	}
	if len(a.colWidthOverrides) == 0 {
		if tables := a.settings.TableColumnWidths[connection]; tables != nil {
			delete(tables, a.selectedTable)
			if len(tables) == 0 {
				delete(a.settings.TableColumnWidths, connection)
			}
		}
	} else {
		if a.settings.TableColumnWidths[connection] == nil {
			a.settings.TableColumnWidths[connection] = make(map[string]map[string]int)
		}
		columns := make(map[string]int, len(a.colWidthOverrides))
		for column, width := range a.colWidthOverrides {
			columns[column] = width
		}
		a.settings.TableColumnWidths[connection][a.selectedTable] = columns
	}
	return config.SaveTablePreferences(a.settings)
}

// cleanup gracefully closes the database connection
func (a *App) cleanup() {
	a.saveQueryDraft()
	a.resetPagination()
	a.objectGeneration.Add(1)
	a.resetSQLCompletionCatalog()
	a.cancelActiveQuery()
	a.cancelActiveResultExport()
	a.profilerAnchorID = ""
	a.profilerTableChanges = nil
	a.clearTableSessionState()
	a.clearResultNavigation()
	a.resetSort()
	a.clearColumnOverrides()
	if a.results != nil {
		a.results.Clear()
		a.resultCaption = resultCaption{}
		a.resultFind = ""
		a.results.ScrollToBeginning()
		a.results.Select(0, 0)
		a.results.SetTitle(a.workspacePanelTitle(iconResults, "Results", actionFocusResults, ""))
	}
	a.setResultsExpanded(false)
	if a.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		profiler.ReleaseJournalConnections(ctx, a.db)
		cancel()
		a.db.Close()
		a.db = nil
	}
	a.activeConn = nil
	a.activeProfile = nil
	a.dbName, a.dbType = "", ""
}

// clearTableSessionState drops visual browsing history and remembered filters.
// These hints describe only the active database connection and must never leak
// into the next connection.
func (a *App) clearTableSessionState() {
	if a == nil {
		return
	}
	a.activeTable = ""
	a.pageProjection = nil
	a.visitedTables = nil
	a.selectedTable = ""
	a.tableSearch = ""
	a.sidebarSearchGeneration.Add(1)
	a.expandedSidebarTable = ""
	a.sidebarSearchIndex = nil
	a.sidebarSearchLookup = sidebarSearchLookup{}
	a.sidebarRenderedSearch = sidebarSelection{}
	a.sidebarColumnMetadata = nil
	a.sidebarMetadataLoads = nil
	a.tableResultsActive = false
	a.resultPositions = nil
	a.resultColumnSearch = ""
	a.resultFilter = nil
	a.resultFilters = nil
	a.refreshTableSidebarState()
}

func (a *App) advanceResultGeneration() uint64 {
	if a == nil {
		return 0
	}
	return a.resultGeneration.Add(1)
}

func (a *App) currentResultGeneration() uint64 {
	if a == nil {
		return 0
	}
	return a.resultGeneration.Load()
}

// Run starts the application
func (a *App) Run() error {
	// The backup catalog is intentionally opened on first use. Keep this as a
	// closure so a store opened after Run starts is still closed on exit.
	defer func() {
		if a.db != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			profiler.ReleaseJournalConnections(ctx, a.db)
			cancel()
		}
		if a.backupStore != nil {
			_ = a.backupStore.Close()
		}
		if a.profilerStore != nil {
			_ = a.profilerStore.Close()
		}
	}()
	a.setupUI()
	a.setupKeyBindings()
	a.showDashboard()
	if strings.TrimSpace(a.startupNotice) != "" {
		icon := iconWarn
		suffix := "\n\nThe unreadable file was not silently discarded. Open an issue if you need help recovering it."
		if a.startupNoticeRecovered {
			icon = iconSuccess
			suffix = "\n\nA new private recovery mirror is already in place."
		}
		a.ShowAlert(fmt.Sprintf("%s %s%s", icon, tview.Escape(a.startupNotice), suffix), "dashboard")
		a.startupNotice = ""
	}

	a.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		w, h := screen.Size()
		a.applyResponsiveLayout(w, h)
		a.scheduleQueryWarning()
		return false
	})

	return a.app.SetRoot(workbenchRoot{a.pages}, true).
		EnableMouse(true).
		EnablePaste(true).
		Run()
}

func (a *App) applyResponsiveLayout(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	if a.lastScreenW == width && a.lastScreenH == height {
		return
	}
	a.lastScreenW = width
	a.lastScreenH = height
	a.updateResultTitle()
	if a.guideResize != nil {
		if a.pages != nil && a.pages.HasPage("help") {
			a.guideResize(width)
		} else {
			a.guideResize = nil
		}
	}
	if a.dashboardResize != nil {
		if a.pages != nil && a.pages.HasPage("dashboard") {
			a.dashboardResize(width)
		} else {
			a.dashboardResize = nil
		}
	}

	if a.tableExpanded {
		a.updateStatusBar("", a.currentResultRowCount())
		return
	}

	a.mainFlex.Clear()
	a.rightFlex.Clear()

	queryHeight := clamp(height/6, 3, 9)
	if height <= 24 {
		queryHeight = 3
	}

	a.rightFlex.SetDirection(tview.FlexRow)
	if len(a.notebook.tabs) > 1 {
		a.renderQueryTabs(width)
		a.rightFlex.AddItem(a.queryTabBar, 1, 0, false)
		queryHeight = max(3, queryHeight-1)
	}
	a.rightFlex.AddItem(a.queryInput, queryHeight, 0, false)
	completionHeight := 0
	if a.sqlCompletionState.visible && a.sqlCompletionView != nil {
		completionHeight = a.sqlCompletionPopupHeight()
	}
	a.rightFlex.AddItem(a.sqlCompletionView, completionHeight, 0, false)
	a.rightFlex.AddItem(a.results, 0, 1, false)

	a.updateTableListTitle()
	if a.stackedWorkspace(width) {
		tablesHeight := clamp(height/5, 4, 10)
		minResultsHeight := 8
		usedHeight := tablesHeight + queryHeight + completionHeight
		if len(a.notebook.tabs) > 1 {
			usedHeight++
		}
		if remaining := (height - 2) - usedHeight; remaining < minResultsHeight {
			reduceBy := min(minResultsHeight-remaining, tablesHeight-3)
			if reduceBy > 0 {
				tablesHeight -= reduceBy
			}
		}

		a.mainFlex.SetDirection(tview.FlexRow)
		a.mainFlex.AddItem(a.tables, tablesHeight, 0, true)
		a.mainFlex.AddItem(a.rightFlex, 0, 1, false)
		a.updateStatusBar("", a.currentResultRowCount())
		return
	}

	a.mainFlex.SetDirection(tview.FlexColumn)
	a.mainFlex.AddItem(a.tables, a.workspaceTablesWidth(width), 0, true)
	a.mainFlex.AddItem(a.rightFlex, 0, 1, false)
	a.updateStatusBar("", a.currentResultRowCount())
}

func (a *App) stackedWorkspace(width int) bool {
	return width < 110 && (width < 76 || a.lastScreenH >= 21)
}

func (a *App) workspaceTablesWidth(width int) int {
	if a.stackedWorkspace(width) {
		return width
	}
	tablesWidth := a.sidebarWidth
	if tablesWidth <= 0 {
		tablesWidth = clamp(width/4, 24, 38)
	}
	return clamp(tablesWidth, 18, max(18, width-48))
}

func (a *App) statusActionText(width int) string {
	available := width - 2
	if a.focusedPanel == a.queryInput && a.queryInput != nil {
		if a.sqlCompletionState.visible {
			return fitActions(available, "↑/↓ Choose", actionHint("insert", "Tab/Enter", "Insert"), actionHint("close", "Esc", "Close"))
		}
		return fitActions(available, "[#f9e2af]Enter[-] Run all", a.tabHint("selection", "F6", "Run selection"), a.tabHint("new", "F2", "New tab"),
			a.tabHint("next", "F3", "Next"), a.tabHint("close", "F4", "Close"), a.tabHint("plan", "F7", "Plan"),
			a.tabHint("favorite", "F8", "Favorite"), actionHint("suggest", "Ctrl+Space", "Suggest"),
			actionHint("tables", "Esc", "Tables"), "[#f9e2af]Shift+Enter[-] New line",
			actionHint("history", a.effectiveActionShortcut(actionHistory), "History"))
	}
	if a.focusedPanel == a.tables && a.tables != nil {
		copyKey, find, pin := "Shift+C", "", actionHint("pin", "Space", "Pin")
		if width >= 90 {
			find = "Type + ↑/↓ Find"
		}
		if width >= 140 {
			copyKey = "Shift+C/Right-click"
		}
		back := actionHint("dashboard", "Esc", "Back")
		if a.hasActiveTableSearch() {
			back = actionHint("clear-search", "Esc", "Clear")
			copyKey = "Right-click"
			pin = ""
		}
		if _, ok := a.tableColumnItems[a.tables.GetCurrentItem()]; ok {
			pin = ""
		}
		return fitActions(available, actionHint("open", "Enter", "Open"), actionHint("tree", "→/←", "Schema"),
			pin, actionHint("copy-name", copyKey, "Copy"), back, find,
			actionHint("palette", a.commandPaletteShortcutHint(), "Palette"),
			actionHint("schema", a.effectiveActionShortcut(actionInspectSchema), "Schema"), "Drag edge to resize")
	}
	tables := actionHint("tables", "Tab", "Tables")
	filter, clear, next, prev, related := "", "", "", "", ""
	expand := actionHint("expand", a.effectiveActionShortcut(actionFullscreen), "Expand")
	if a.tableExpanded {
		expand = actionHint("expand", "Esc", "Restore")
	}
	if a.isTableResultActive() {
		filter = actionHint("filter", "/", "Filter")
		if a.activeResultFilter(a.selectedTable) != nil && !a.tableExpanded && !a.hasActiveResultColumnSearch() {
			clear = actionHint("clear", "Esc", "Clear filters")
		}
		if a.totalRowCount < 0 && a.currentPageLimit() > 0 && a.currentResultRowCount() >= a.currentPageLimit() {
			next = actionHint("next", "PgDn", "Next")
		}
		if a.pageOffset > 0 {
			prev = actionHint("prev", "PgUp", "Prev")
		}
		related = actionHint("related", "F", "Related")
	}
	if !a.hasResultDataRows() {
		return fitActions(available, clear, filter, prev, tables, expand, actionHint("palette", a.commandPaletteShortcutHint(), "Palette"))
	}
	if a.resultHeaderSelected() {
		find := "Type to Find column"
		if a.resultColumnSearch != "" {
			find += " · find: " + tview.Escape(truncateForDisplay(a.resultColumnSearch, 16))
		}
		return fitActions(available, find, actionHint("data", "↓/Enter", "Data"), filter,
			actionHint("column", "Shift+C", "Copy name"), tables, "Double-click to sort")
	}
	compare := ""
	if marks := a.selectedResultRowCount(); marks == 1 || marks == 2 {
		compare = actionHint("compare", "D", "Compare")
	}
	find := actionHint("find", "Ctrl+F", "Find")
	if a.resultFind != "" {
		find = actionHint("find-next", "n/N", "Match")
	} else if a.keymap != nil && a.keymap.actionByBinding["ctrl+f"] != "" {
		find = ""
	}
	return fitActions(available, actionHint("inspect", "Enter", "Inspect row"), actionHint("copy", "C", "Copy"),
		compare, filter, clear, prev, next, find, actionHint("sort", "S", "Sort"), actionHint("copy-rows", "Y", "Copy rows"), actionHint("fit", "A", "Fit"),
		actionHint("export", a.effectiveActionShortcut(actionExportCSV), "CSV"), related, expand,
		actionHint("select", "Space", "Select"))
}

func (a *App) currentResultRowCount() int {
	if a.results == nil {
		return 0
	}

	return max(0, a.results.GetRowCount()-1)
}

func (a *App) flashStatus(extra string, rowCount int, duration time.Duration) {
	if a == nil || a.statusBar == nil {
		return
	}
	a.updateStatusBar(extra, rowCount)
	if a.app == nil {
		return
	}
	generation := a.statusGeneration.Load()
	time.AfterFunc(duration, func() {
		a.app.QueueUpdateDraw(func() {
			if a.statusGeneration.Load() == generation {
				a.updateStatusBar("", a.currentResultRowCount())
			}
		})
	})
}

func (a *App) getScreenSize() (int, int) {
	if a.lastScreenW > 0 && a.lastScreenH > 0 {
		return a.lastScreenW, a.lastScreenH
	}
	return 120, 40
}

func (a *App) modalSize(minW, maxW, minH, maxH int) (int, int) {
	w, h := a.getScreenSize()
	availableW := max(30, w-4)
	availableH := max(10, h-2)

	if minW > availableW {
		minW = availableW
	}
	if minH > availableH {
		minH = availableH
	}

	return clamp(availableW, minW, maxW), clamp(availableH, minH, maxH)
}

func clamp(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (a *App) queueUpdateDraw(fn func()) {
	if fn == nil {
		return
	}
	if a.app == nil {
		fn()
		return
	}
	go a.app.QueueUpdateDraw(fn)
}
