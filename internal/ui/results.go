package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/d1sql"
	"github.com/shreyam1008/dbterm/internal/database"
)

const (
	defaultTablePreviewLimit  = 100
	adaptiveTablePreviewLimit = -1

	maxResultRows           = 1000
	maxResultCells          = 12000
	maxEstimatedResultBytes = 2 * 1024 * 1024
	estimatedCellOverhead   = 96
)

var tablePreviewSteps = []int{50, 100, 250, 500, 1000}

type resultCellReference struct {
	// value remains the complete, lossless string representation used by
	// clipboard/export callers. Keep it separate from TableCell.Text, which is
	// intentionally shortened and formatted for terminal display.
	value string
	// rawValue and isNull preserve database semantics for typed operations. A
	// nil rawValue alone is not sufficient because legacy references only set
	// value, so isNull is the authoritative SQL NULL marker.
	rawValue     any
	isNull       bool
	databaseType string
	rowSelected  bool
	profilerKind string
	profilerCell bool
}

type resultSelectionState struct {
	row             int
	col             int
	offsetRow       int
	offsetCol       int
	hasDataRow      bool
	selectedRowText []resultCellSignature
}

// tableQuerySpec is captured on the UI thread. Browsing, End and full CSV
// export resolve the same predicates and native sort on their worker.
type tableQuerySpec struct {
	db             *sql.DB
	dbType         config.DBType
	selectedTable  string
	sortColumnName string
	sortAsc        bool
	filter         *resultValueFilter
	pageProjection *tableProjection
}

type tableResultRequest struct {
	tableQuerySpec
	requestedLimit int
	pageLimit      int
	hasColumnHint  bool
	pageOffset     int
	previousEnd    int
	lastPage       bool
	generation     uint64
	selection      resultSelectionState
	startedAt      time.Time
}

type tableResultSnapshot struct {
	request        *tableResultRequest
	pageProjection *tableProjection
	results        *tview.Table
	columnNames    []string
	rowCount       int
	pageLimit      int
	pageOffset     int
	hasMore        bool
	elapsed        time.Duration
}

type tableResultAsyncCallbacks struct {
	rollback  func()
	onCancel  func()
	onError   func(error)
	onSuccess func()
}

// LoadResults loads data from the selected table into the results view
// using OFFSET/LIMIT pagination to bound memory usage.
func (a *App) LoadResults() error {
	request, err := a.prepareTableResultRequest()
	if err != nil {
		return err
	}
	if request == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	snapshot, err := fetchTableResultSnapshot(ctx, request)
	if err != nil {
		a.resultCaption = resultCaption{}
		a.results.SetTitle(fmt.Sprintf(" %s Results — [red]%s error[-] ", iconResults, iconFail))
		return err
	}
	if !a.applyTableResultSnapshot(snapshot) {
		return fmt.Errorf("table results were superseded by a newer request")
	}
	return nil
}

func (a *App) prepareTableResultRequest() (*tableResultRequest, error) {
	if a.selectedTable == "" {
		return nil, nil
	}
	if a.db == nil {
		return nil, fmt.Errorf("not connected")
	}
	if a.results == nil {
		return nil, fmt.Errorf("results view is unavailable")
	}

	selectedTable := a.selectedTable
	requestedLimit := a.effectiveResultLimit()
	// Keep a reduced D1 page size through navigation, including refresh and
	// Backspace. Changing the preview setting or table resets pageSize.
	if a.dbType == config.CloudflareD1 && a.pageSize > 0 && a.pageSize < tablePreviewSteps[0] &&
		(requestedLimit <= 0 || requestedLimit > a.pageSize) {
		requestedLimit = a.pageSize
	}
	columnCount := 0
	if selectedTable == a.activeTable && a.tableResultsActive {
		columnCount = a.results.GetColumnCount()
	} else if relation, ok := findSQLCompletionRelation(a.sqlCompletionCatalog, selectedTable); ok && relation.name == selectedTable {
		columnCount = len(relation.columns)
	}
	pageLimit := resolvedResultLimit(requestedLimit, columnCount)

	selection := defaultResultSelectionState()
	// The visible grid still belongs to activeTable while a different table is
	// being fetched. Restore that destination table's own cursor/scroll state
	// instead of carrying the source table's coordinates across.
	if selectedTable == a.activeTable {
		selection = a.captureResultSelection()
	} else if remembered, ok := a.rememberedResultPosition(selectedTable); ok {
		selection = remembered
	}

	return &tableResultRequest{
		tableQuerySpec: a.currentTableQuery(),
		requestedLimit: requestedLimit,
		pageLimit:      pageLimit,
		hasColumnHint:  columnCount > 0,
		pageOffset:     a.pageOffset,
		// Every fetch owns a unique generation so a slower page, sort, or
		// filter request can never overwrite a newer result set.
		generation: a.advanceResultGeneration(),
		selection:  selection,
		startedAt:  time.Now(),
	}, nil
}

func (a *App) currentTableQuery() tableQuerySpec {
	return tableQuerySpec{
		db: a.db, dbType: a.dbType, selectedTable: a.selectedTable,
		sortColumnName: a.serverSortColumnName(), sortAsc: a.sortAsc,
		filter: a.activeResultFilter(a.selectedTable),
	}
}

func (s tableQuerySpec) sql(columnTypes map[string]string) (query, countQuery string, args []any) {
	clause, args := resultFilterSQL(s.dbType, s.filter, columnTypes)
	from := " FROM " + quoteRelationIdentifier(s.dbType, s.selectedTable) + clause
	countExpression := "COUNT(*)"
	if s.dbType == config.CloudflareD1 {
		// The D1 client decodes JSON numbers as float64. Reading the count as
		// text keeps it exact and avoids a scan failure on values like 1e+06.
		countExpression = "CAST(COUNT(*) AS TEXT)"
	}
	query = "SELECT *" + from
	if s.sortColumnName != "" {
		direction := " ASC"
		if !s.sortAsc {
			direction = " DESC"
		}
		query += " ORDER BY " + quoteIdentifier(s.dbType, s.sortColumnName) + direction
	}
	return query, "SELECT " + countExpression + from, args
}

func defaultResultSelectionState() resultSelectionState {
	return resultSelectionState{row: 1, col: 0}
}

func cloneResultSelectionState(state resultSelectionState) resultSelectionState {
	state.selectedRowText = slices.Clone(state.selectedRowText)
	return state
}

func (a *App) rememberCurrentResultPosition() {
	if a == nil || a.results == nil || !a.tableResultsActive || strings.TrimSpace(a.activeTable) == "" {
		return
	}
	if a.resultPositions == nil {
		a.resultPositions = make(map[string]resultSelectionState)
	}
	a.resultPositions[a.activeTable] = cloneResultSelectionState(a.captureResultSelection())
}

func (a *App) rememberedResultPosition(table string) (resultSelectionState, bool) {
	if a == nil || strings.TrimSpace(table) == "" || a.resultPositions == nil {
		return resultSelectionState{}, false
	}
	state, ok := a.resultPositions[table]
	return cloneResultSelectionState(state), ok
}

func (a *App) resetCurrentResultPosition() {
	if a == nil {
		return
	}
	table := a.activeTable
	if table == "" {
		table = a.selectedTable
	}
	if table != "" && a.resultPositions != nil {
		delete(a.resultPositions, table)
	}
	if a.results == nil {
		return
	}
	row := 0
	if a.currentResultRowCount() > 0 {
		row = 1
	}
	a.results.Select(row, 0)
	a.results.SetOffset(0, 0)
}

func fetchTableResultSnapshot(ctx context.Context, request *tableResultRequest) (*tableResultSnapshot, error) {
	if request == nil || request.db == nil {
		return nil, fmt.Errorf("table result request is unavailable")
	}
	offset := request.pageOffset
	limit := request.pageLimit
	projection, err := request.projection(ctx)
	if err != nil {
		return nil, err
	}
	query, countQuery, args := request.sql(projection.filterTypes)
	if projection.types != nil {
		limit = resolvedResultLimit(request.requestedLimit, len(projection.types))
	}
	// Before the catalog is ready, an expanded preview can otherwise send
	// hundreds of rows of a wide table to a buffering driver. Read the shape
	// without data first; the ordinary 100-row preview needs no extra trip.
	if !request.hasColumnHint && projection.types == nil && limit > defaultTablePreviewLimit {
		rows, columns, err := projection.page(ctx, request.db, query, args, 0, 0)
		if err != nil {
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		limit = resolvedResultLimit(request.requestedLimit, len(columns))
	}
	total := -1
	if request.lastPage {
		if err := request.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
			return nil, fmt.Errorf("could not count matching rows: %w", err)
		}
		offset = lastResultPageOffset(total, limit)
	}

	// One extra row detects the end even when the final page is exactly full.
	rows, columns, err := projection.page(ctx, request.db, query, args, limit+1, offset)
	// Retry only a generated D1 preview rejected for its response size.
	// Keep a single query per displayed page, including the lookahead row.
	// Backward navigation ends at the old boundary; End uses the new size.
	for _, smaller := range [...]int{10, 1} {
		if !errors.Is(err, d1sql.ErrResultTooLarge) || request.dbType != config.CloudflareD1 || ctx.Err() != nil {
			break
		}
		if smaller >= limit || (!request.lastPage && (request.pageOffset%smaller != 0 || request.previousEnd%smaller != 0)) {
			continue
		}
		limit = smaller
		switch {
		case request.lastPage:
			offset = lastResultPageOffset(total, limit)
		case request.previousEnd > 0:
			offset = request.previousEnd - limit
		}
		rows, columns, err = projection.page(ctx, request.db, query, args, limit+1, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	pageLimit := resolvedResultLimit(request.requestedLimit, len(columns))
	if request.dbType == config.CloudflareD1 {
		// The remote projection resolved the exact column count before the
		// query. Do not expand a successful retry back to the rejected size.
		pageLimit = min(pageLimit, limit)
	}
	pageOffset := offset
	if request.lastPage {
		pageOffset = lastResultPageOffset(total, pageLimit)
	}
	// The column hint can be stale after a schema change. If it requested too
	// few rows or put End on the wrong boundary, retry with the live shape.
	if pageLimit > limit || pageOffset != offset {
		if err := rows.Close(); err != nil {
			return nil, err
		}
		rows, columns, err = projection.page(ctx, request.db, query, args, pageLimit+1, pageOffset)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		if resolvedResultLimit(request.requestedLimit, len(columns)) != pageLimit {
			return nil, fmt.Errorf("table columns changed while loading results; try again")
		}
	}

	results := newResultTable()
	rowCount, hasMore, err := populateTableWithLimit(results, rows, pageLimit, request.dbType, projection)
	if err != nil {
		return nil, err
	}
	snapshot := &tableResultSnapshot{
		request:     request,
		results:     results,
		columnNames: columns,
		rowCount:    rowCount,
		pageLimit:   pageLimit,
		pageOffset:  pageOffset,
		hasMore:     hasMore,
		elapsed:     time.Since(request.startedAt),
	}
	if request.dbType.IsRemoteSQLite() {
		// Avoid a second HTTP round trip on every subsequent page.
		snapshot.pageProjection = &projection
	}
	return snapshot, nil
}

// Project outside the generated page so native sorting, scalar filters and
// limits precede conversion. Never describe or wrap arbitrary editor SQL.
type tableProjection struct {
	columns      string
	types        []string
	filterTypes  map[string]string
	remoteQuery  func(string) string
	remoteEngine config.DBType
}

func (s tableQuerySpec) projection(ctx context.Context) (tableProjection, error) {
	if s.pageProjection != nil {
		return *s.pageProjection, nil
	}
	switch s.dbType {
	case config.SQLite, config.Turso, config.CloudflareD1:
		return describeSQLiteTable(ctx, s.db, s.dbType, s.selectedTable)
	case config.DuckDB:
		return describeDuckTable(ctx, s.db, s.selectedTable)
	default:
		return tableProjection{}, nil
	}
}

func describeSQLiteTable(ctx context.Context, db *sql.DB, engine config.DBType, table string) (tableProjection, error) {
	// Local SQLite reports declared types. libSQL and D1 may only return
	// headers, so project all remote columns regardless of driver metadata.
	rows, err := db.QueryContext(ctx, "SELECT * FROM "+quoteIdentifier(config.SQLite, table)+" LIMIT 0")
	if err != nil {
		return tableProjection{}, err
	}
	defer rows.Close()
	fields, err := rows.ColumnTypes()
	if err != nil {
		return tableProjection{}, err
	}
	if len(fields) == 0 {
		return tableProjection{}, fmt.Errorf("no visible columns in %s", table)
	}
	types := make([]string, len(fields))
	var temporal bool
	for i, field := range fields {
		types[i] = field.DatabaseTypeName()
		switch types[i] {
		case "DATE", "DATETIME", "TIMESTAMP":
			temporal = true
		}
	}
	if engine.IsRemoteSQLite() {
		names, err := rows.Columns()
		if err != nil {
			return tableProjection{}, err
		}
		return tableProjection{types: types, remoteEngine: engine, remoteQuery: database.RemoteSQLiteProjection(engine, names)}, nil
	}
	if !temporal {
		return tableProjection{types: types}, nil
	}
	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = database.SQLiteValueSQL(engine, "s", field.Name()) + " AS " + quoteIdentifier(engine, field.Name())
	}
	return tableProjection{columns: strings.Join(columns, ", "), types: types}, nil
}

func describeDuckTable(ctx context.Context, db *sql.DB, table string) (tableProjection, error) {
	rows, err := db.QueryContext(ctx, "DESCRIBE SELECT * FROM "+quoteRelationIdentifier(config.DuckDB, table))
	if err != nil {
		return tableProjection{}, err
	}
	defer rows.Close()
	var columns, types []string
	filterTypes := make(map[string]string)
	for rows.Next() {
		var name, typ string
		var nullable, key, def, extra any
		if err := rows.Scan(&name, &typ, &nullable, &key, &def, &extra); err != nil {
			return tableProjection{}, err
		}
		columns = append(columns, database.DuckDBColumnSQL(name, typ))
		filterTypes[name] = typ
		types = append(types, typ)
	}
	if err := rows.Err(); err != nil {
		return tableProjection{}, err
	}
	if len(columns) == 0 {
		return tableProjection{}, fmt.Errorf("no visible DuckDB columns in %s", table)
	}
	return tableProjection{columns: strings.Join(columns, ", "), types: types, filterTypes: filterTypes}, nil
}

func (p tableProjection) apply(query string) string {
	if p.remoteQuery != nil {
		return p.remoteQuery(query)
	}
	if p.columns == "" {
		return query
	}
	return "SELECT " + p.columns + " FROM (" + query + ") AS s"
}

func (p tableProjection) scan(rows *sql.Rows, pointers, values []any) error {
	if err := rows.Scan(pointers...); err != nil {
		return err
	}
	if p.remoteQuery != nil {
		return database.DecodeRemoteSQLiteValues(p.remoteEngine, values)
	}
	return nil
}

func (p tableProjection) page(ctx context.Context, db *sql.DB, base string, args []any, limit, offset int) (*sql.Rows, []string, error) {
	query := fmt.Sprintf("%s LIMIT %d OFFSET %d", base, limit, offset)
	rows, err := db.QueryContext(ctx, p.apply(query), args...)
	if err != nil {
		return nil, nil, err
	}
	columns, err := rows.Columns()
	if err != nil {
		rows.Close()
		return nil, nil, fmt.Errorf("could not read columns: %w", err)
	}
	return rows, columns, nil
}

func (a *App) applyTableResultSnapshot(snapshot *tableResultSnapshot) bool {
	if snapshot == nil || snapshot.request == nil || snapshot.results == nil || a.results == nil {
		return false
	}
	request := snapshot.request
	if !a.tableResultRequestIsCurrent(request) {
		return false
	}

	if request.selectedTable != a.activeTable || !a.tableResultsActive {
		a.resultColumnSearch = ""
	}
	a.publishGrid(snapshot.results)
	a.pageProjection = snapshot.pageProjection
	a.pageSize = snapshot.pageLimit
	a.pageOffset = snapshot.pageOffset
	a.totalRowCount = -1
	// An empty page at a nonzero offset can mean concurrent deletes. The
	// offset alone is not an exact total, and End can find the new last page.
	if !snapshot.hasMore && (snapshot.rowCount > 0 || snapshot.pageOffset == 0) {
		a.totalRowCount = snapshot.pageOffset + snapshot.rowCount
	}
	previousTable := a.activeTable
	a.tableResultsActive = true
	a.activeTable = request.selectedTable
	if a.visitedTables == nil {
		a.visitedTables = make(map[string]bool)
	}
	a.visitedTables[request.selectedTable] = true
	if previousTable != a.activeTable {
		a.refreshTableMarker(previousTable)
	}
	a.refreshTableMarker(a.activeTable)
	// Only show the ordering that this request sent. A manual query can
	// have a local sort, and a schema refresh can move a column.
	a.resetSort()
	if name := request.sortColumnName; name != "" {
		if col := slices.Index(snapshot.columnNames, name); col >= 0 {
			a.sortColumn, a.sortMode, a.sortAsc = col, "server", request.sortAsc
			a.setSortHeaderIndicator()
		}
	}
	a.restoreColumnWidths(request.selectedTable)
	a.applyColumnWidths()
	a.applyProfilerHighlightsToResults(request.selectedTable)
	a.restoreResultSelection(request.selection, snapshot.rowCount)

	a.resultCaption = resultCaption{
		table: a.activeTable, filter: a.resultFilterBadge(), elapsed: formatDuration(snapshot.elapsed),
		page: snapshot.pageOffset/max(1, snapshot.pageLimit) + 1, offset: snapshot.pageOffset, total: a.totalRowCount,
	}
	a.updateResultTitle()
	a.updateStatusBar("", snapshot.rowCount)
	return true
}

func (a *App) tableResultRequestIsCurrent(request *tableResultRequest) bool {
	return a != nil && request != nil &&
		a.db == request.db &&
		a.dbType == request.dbType &&
		a.selectedTable == request.selectedTable &&
		a.pageOffset == request.pageOffset &&
		a.currentResultGeneration() == request.generation
}

func (a *App) runTableResultRequestAsync(request *tableResultRequest, loadingText, cancelText string, callbacks tableResultAsyncCallbacks) {
	if request == nil {
		if callbacks.onError != nil {
			callbacks.onError(fmt.Errorf("table result request is unavailable"))
		}
		return
	}
	// Any table-result request is a newer data intent than a manual SQL query
	// still running behind the visible grid.
	a.cancelActiveQuery()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	var canceledByUser atomic.Bool
	rollbackIfOwned := func() bool {
		if !a.tableResultRequestIsCurrent(request) {
			return false
		}
		if callbacks.rollback != nil {
			callbacks.rollback()
		}
		a.advanceResultGeneration()
		return true
	}

	loadingToken := a.showLoadingModal(loadingText, func(opts *loadingModalOptions) {
		opts.delay = 100 * time.Millisecond
	}, withLoadingCancel(cancelText, func() {
		canceledByUser.Store(true)
		cancel()
		if rollbackIfOwned() && callbacks.onCancel != nil {
			callbacks.onCancel()
		}
	}))

	go func() {
		defer cancel()
		snapshot, fetchErr := fetchTableResultSnapshot(ctx, request)
		a.queueUpdateDraw(func() {
			// A canceled or superseded worker must not remove another
			// operation's loading page or restore older state.
			if canceledByUser.Load() {
				return
			}
			if !a.tableResultRequestIsCurrent(request) {
				// Retire this loader only if it is still the visible one. A newer
				// operation has a different ownership token and remains untouched.
				a.finishLoadingModal(loadingToken)
				return
			}

			if !a.finishLoadingModal(loadingToken) {
				rollbackIfOwned()
				return
			}
			if fetchErr != nil {
				if !rollbackIfOwned() {
					return
				}
				if callbacks.onError != nil {
					callbacks.onError(fetchErr)
				}
				return
			}

			if !a.applyTableResultSnapshot(snapshot) {
				return
			}
			if callbacks.onSuccess != nil {
				callbacks.onSuccess()
			}
		})
	}()
}

// resetPagination resets page offset and cached total (call when switching tables).
func (a *App) resetPagination() {
	a.advanceResultGeneration()
	a.pageOffset = 0
	a.pageSize = 0
	a.totalRowCount = -1
}

func (a *App) serverSortColumnName() string {
	if a.sortColumn < 0 || a.sortMode != "server" {
		return ""
	}
	if a.activeTable == "" || a.activeTable == a.selectedTable {
		return a.resultColumnName(a.sortColumn)
	}
	// Backspace restores the sort before the related table leaves the grid.
	if n := len(a.resultNavStack); n > 0 {
		origin := a.resultNavStack[n-1]
		if origin.table == a.selectedTable && origin.sortColumn == a.sortColumn {
			return origin.sortColumnName
		}
	}
	return ""
}

// nextPage advances to the next page of results.
func (a *App) nextPage() {
	limit := a.currentPageLimit()
	if !a.isTableResultActive() || limit <= 0 || a.currentResultRowCount() < limit {
		return
	}
	// Don't advance past the last page
	if a.totalRowCount >= 0 && a.pageOffset+limit >= a.totalRowCount {
		return
	}
	a.loadResultPageAsync(a.pageOffset+limit, 0, "next page")
}

// prevPage goes back one page of results.
func (a *App) prevPage() {
	limit := a.currentPageLimit()
	if !a.isTableResultActive() || limit <= 0 || a.pageOffset <= 0 {
		return
	}
	a.loadResultPageAsync(max(0, a.pageOffset-limit), a.pageOffset, "previous page")
}

// firstPage jumps to the first page.
func (a *App) firstPage() {
	if !a.isTableResultActive() || a.pageOffset == 0 {
		return
	}
	a.loadResultPageAsync(0, 0, "first page")
}

// lastPage jumps to the last page.
func (a *App) lastPage() {
	if !a.isTableResultActive() || a.pageSize <= 0 || a.totalRowCount >= 0 {
		return
	}
	a.loadCurrentTableAsync(tableLoadOptions{
		lastPage:     true,
		loadingText:  "Counting matching rows and loading the last page...",
		cancelText:   "Press Esc to cancel going to the last page.",
		canceledText: "Last page canceled",
		errorText:    "Could not load the last page",
	})
}

func lastResultPageOffset(total, limit int) int {
	return max(0, total-1) / limit * limit
}

func (a *App) captureResultSelection() resultSelectionState {
	row, col := a.results.GetSelection()
	offsetRow, offsetCol := a.results.GetOffset()
	state := resultSelectionState{
		row:       row,
		col:       col,
		offsetRow: offsetRow,
		offsetCol: offsetCol,
	}

	rowCount := a.results.GetRowCount()
	colCount := a.results.GetColumnCount()
	if row > 0 && row < rowCount && colCount > 0 {
		state.hasDataRow = true
		state.selectedRowText = tableRowSignature(a.results, row, colCount)
	}

	return state
}

func (a *App) restoreResultSelection(state resultSelectionState, rowCount int) {
	colCount := a.results.GetColumnCount()
	if rowCount <= 0 || colCount == 0 {
		a.results.Select(0, 0)
		a.results.SetOffset(0, 0)
		return
	}

	targetRow := 1
	targetCol := clamp(state.col, 0, colCount-1)

	if state.row == 0 && !state.hasDataRow {
		targetRow = 0
	} else if state.hasDataRow {
		targetRow = clamp(state.row, 1, rowCount)
		if len(state.selectedRowText) > 0 {
			if matched := findMatchingRow(a.results, state.selectedRowText, rowCount, colCount); matched > 0 {
				targetRow = matched
			}
		}
	}

	a.results.Select(targetRow, targetCol)

	maxOffsetRow := rowCount - 1
	if maxOffsetRow < 0 {
		maxOffsetRow = 0
	}
	offsetRow := clamp(state.offsetRow, 0, maxOffsetRow)
	offsetCol := clamp(state.offsetCol, 0, max(0, colCount-1))
	a.results.SetOffset(offsetRow, offsetCol)
}

type resultCellSignature struct {
	value string
	kind  resultCellSignatureKind
}

type resultCellSignatureKind uint8

const (
	signatureMissing resultCellSignatureKind = iota
	signatureNull
	signatureValue
	signatureLegacy
)

func tableRowSignature(table *tview.Table, row, colCount int) []resultCellSignature {
	signature := make([]resultCellSignature, colCount)
	for c := 0; c < colCount; c++ {
		signature[c] = resultCellIdentity(table.GetCell(row, c))
	}
	return signature
}

func resultCellIdentity(cell *tview.TableCell) resultCellSignature {
	if cell == nil {
		return resultCellSignature{kind: signatureMissing}
	}
	if reference, ok := cell.GetReference().(resultCellReference); ok {
		if reference.isNull {
			return resultCellSignature{kind: signatureNull}
		}
		return resultCellSignature{kind: signatureValue, value: reference.value}
	}
	return resultCellSignature{kind: signatureLegacy, value: tview.Unescape(cell.Text)}
}

func findMatchingRow(table *tview.Table, signature []resultCellSignature, rowCount, colCount int) int {
	if len(signature) != colCount {
		return 0
	}
	for row := 1; row <= rowCount; row++ {
		match := true
		for c, want := range signature {
			if resultCellIdentity(table.GetCell(row, c)) != want {
				match = false
				break
			}
		}
		if match {
			return row
		}
	}
	return 0
}

func resolvedResultLimit(requestedLimit, columnCount int) int {
	if columnCount < 1 {
		columnCount = 1
	}

	limit := maxResultRows
	if requestedLimit > 0 && requestedLimit < limit {
		limit = requestedLimit
	}

	rowsByCells := maxResultCells / columnCount
	if rowsByCells > 0 && rowsByCells < limit {
		limit = rowsByCells
	}

	perCellEstimate := maxCellPreviewRunes + estimatedCellOverhead
	rowsByMemory := maxEstimatedResultBytes / max(1, columnCount*perCellEstimate)
	if rowsByMemory > 0 && rowsByMemory < limit {
		limit = rowsByMemory
	}

	if limit < 1 {
		return 1
	}
	return limit
}

func quoteIdentifier(dbType config.DBType, identifier string) string {
	if dbType == config.MySQL {
		return "`" + strings.ReplaceAll(identifier, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

func quoteRelationIdentifier(dbType config.DBType, identifier string) string {
	if dbType == config.PostgreSQL || dbType == config.MySQL || dbType == config.DuckDB {
		namespace, name := splitQualifiedIdentifier(identifier)
		if namespace != "" {
			return quoteIdentifier(dbType, namespace) + "." + quoteIdentifier(dbType, name)
		}
	}
	return quoteIdentifier(dbType, identifier)
}

func (a *App) hasResultDataRows() bool {
	return a.results != nil && a.results.GetColumnCount() > 0 && a.currentResultRowCount() > 0
}

func (a *App) isSelectableResultRow(row int) bool {
	return a.hasResultDataRows() && row > 0 && row < a.results.GetRowCount()
}

func (a *App) resultRowIsSelected(row int) bool {
	if !a.isSelectableResultRow(row) {
		return false
	}

	cell := a.results.GetCell(row, 0)
	if cell == nil {
		return false
	}

	ref, ok := cell.GetReference().(resultCellReference)
	return ok && ref.rowSelected
}

func (a *App) setResultRowSelected(row int, selected bool) bool {
	if !a.isSelectableResultRow(row) {
		return false
	}

	currentlySelected := a.resultRowIsSelected(row)
	if currentlySelected == selected {
		return false
	}

	colCount := a.results.GetColumnCount()
	var anchor *tview.TableCell
	for col := 0; col < colCount; col++ {
		cell := a.results.GetCell(row, col)
		if cell == nil {
			continue
		}
		if anchor == nil {
			anchor = cell
		}

		if selected {
			cell.SetBackgroundColor(surface0)
		} else {
			a.restoreProfilerCellStyle(cell, row)
		}
	}

	if anchor != nil {
		ref, ok := anchor.GetReference().(resultCellReference)
		if !ok {
			ref.value = anchor.Text
		}
		ref.rowSelected = selected
		anchor.SetReference(ref)
	}

	return true
}

func (a *App) toggleCurrentResultRowSelection() {
	if a.results == nil {
		return
	}
	row, _ := a.results.GetSelection()
	if !a.isSelectableResultRow(row) {
		return
	}

	_ = a.setResultRowSelected(row, !a.resultRowIsSelected(row))
	a.refreshResultSelectionIndicators()
}

func (a *App) selectAllResultRows() {
	if !a.hasResultDataRows() {
		return
	}

	for row := 1; row < a.results.GetRowCount(); row++ {
		_ = a.setResultRowSelected(row, true)
	}
	a.refreshResultSelectionIndicators()
}

func (a *App) clearResultRowSelection() {
	if a.results == nil {
		return
	}

	for row := 1; row < a.results.GetRowCount(); row++ {
		_ = a.setResultRowSelected(row, false)
	}
	a.refreshResultSelectionIndicators()
}

func (a *App) selectedResultRowCount() int {
	if !a.hasResultDataRows() {
		return 0
	}

	count := 0
	for row := 1; row < a.results.GetRowCount(); row++ {
		if a.resultRowIsSelected(row) {
			count++
		}
	}
	return count
}

func (a *App) selectedResultRows() []int {
	if !a.hasResultDataRows() {
		return nil
	}

	selectedRows := make([]int, 0, a.results.GetRowCount()-1)
	for row := 1; row < a.results.GetRowCount(); row++ {
		if a.resultRowIsSelected(row) {
			selectedRows = append(selectedRows, row)
		}
	}
	return selectedRows
}

func (a *App) refreshResultSelectionIndicators() {
	if a.results == nil {
		return
	}
	a.updateResultTitle()
	a.updateStatusBar("", a.currentResultRowCount())
}
