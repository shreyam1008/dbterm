package ui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
)

const (
	pageCommandPalette       = "commandPalette"
	commandPaletteQueryLimit = 24
	commandPaletteMatchLimit = 80

	paletteActionConnectSQLite        keymapAction = "palette_connect_sqlite"
	paletteActionNewConnection        keymapAction = "palette_new_connection"
	paletteActionRunQuery             keymapAction = "palette_run_query"
	paletteActionRunSelection         keymapAction = "palette_run_selection"
	paletteActionPlan                 keymapAction = "palette_query_plan"
	paletteActionFavorite             keymapAction = "palette_favorite_sql"
	paletteActionNewTab               keymapAction = "palette_new_tab"
	paletteActionNextTab              keymapAction = "palette_next_tab"
	paletteActionPreviousTab          keymapAction = "palette_previous_tab"
	paletteActionCloseTab             keymapAction = "palette_close_tab"
	paletteActionSQLSuggestions       keymapAction = "palette_sql_suggestions"
	paletteActionRefreshTable         keymapAction = "palette_refresh_table"
	paletteActionRefreshDatabase      keymapAction = "palette_refresh_database"
	paletteActionFilterColumn         keymapAction = "palette_filter_column"
	paletteActionFilterClipboard      keymapAction = "palette_filter_clipboard"
	paletteActionClearFilters         keymapAction = "palette_clear_filters"
	paletteActionCopyCell             keymapAction = "palette_copy_cell"
	paletteActionCopyRows             keymapAction = "palette_copy_rows"
	paletteActionFindResultColumn     keymapAction = "palette_find_result_column"
	paletteActionFindCell             keymapAction = "palette_find_cell"
	paletteActionCompareRows          keymapAction = "palette_compare_rows"
	paletteActionCopyColumnName       keymapAction = "palette_copy_column_name"
	paletteActionExploreRelationships keymapAction = "palette_explore_relationships"
	paletteActionSortColumn           keymapAction = "palette_sort_column"
	paletteActionOpenRowDetail        keymapAction = "palette_open_row_detail"
	paletteActionFitResultColumns     keymapAction = "palette_fit_result_columns"
	paletteActionNextPage             keymapAction = "palette_next_page"
	paletteActionPreviousPage         keymapAction = "palette_previous_page"
	paletteActionFirstPage            keymapAction = "palette_first_page"
	paletteActionLastPage             keymapAction = "palette_last_page"
	paletteActionToggleTablePin       keymapAction = "palette_toggle_table_pin"
	paletteActionCopyTableName        keymapAction = "palette_copy_table_name"
	paletteActionUpdates              keymapAction = "palette_updates"
)

type commandPaletteItemKind string

const (
	commandPaletteAction    commandPaletteItemKind = "action"
	commandPaletteTable     commandPaletteItemKind = "table"
	commandPaletteColumn    commandPaletteItemKind = "column"
	commandPaletteView      commandPaletteItemKind = "view"
	commandPaletteFunction  commandPaletteItemKind = "function"
	commandPaletteProcedure commandPaletteItemKind = "procedure"
	commandPaletteTrigger   commandPaletteItemKind = "trigger"
	commandPaletteQuery     commandPaletteItemKind = "recent query"
	commandPaletteFavorite  commandPaletteItemKind = "favorite query"
	commandPaletteBackupJob commandPaletteItemKind = "backup job"
)

type commandPaletteItem struct {
	id          string
	kind        commandPaletteItemKind
	title       string
	description string
	keywords    string
	objectName  string
	columnName  string
	shortcut    string
	action      keymapAction
	objectType  database.DBObjectType
	query       string
	sortOrder   int
}

type commandPaletteMatch struct {
	item           commandPaletteItem
	score          int
	titlePositions []int
	sourceIndex    int
}

type commandPaletteActionSpec struct {
	action      keymapAction
	title       string
	description string
	keywords    string
	shortcut    string
}

var commandPaletteActionSpecs = []commandPaletteActionSpec{
	{paletteActionConnectSQLite, "Connect a SQLite File", "Open a local SQLite file with the SQLite connection form.", "open local file sqlite database quick start", "O (Dashboard)"},
	{paletteActionNewConnection, "New Database Connection", "Set up a saved connection to a local database, server, or cloud service.", "connect new saved login mysql mariadb postgres sqlite turso d1", "N (Dashboard)"},
	{actionFocusTables, "Focus Tables & Schema", "Move focus to the searchable schema tree so you can expand tables and open columns.", "sidebar objects columns navigation browse", ""},
	{actionFocusQuery, "Focus Query Editor", "Move focus to the SQL editor and keep the current query text intact.", "sql statement editor write", ""},
	{actionFocusResults, "Focus Results", "Move focus to the result grid for cell navigation, filtering, and row actions.", "data grid cells rows navigation", ""},
	{actionDashboard, "Open Dashboard", "Open saved connections, connection health, and connection management.", "connections home back manage", ""},
	{actionHelp, "Open Guide & SQL Reference", "Open the complete offline manual, effective shortcuts, troubleshooting, CLI, and database-specific SQL references.", "help manual shortcuts keys documentation postgres mysql sqlite mcp backup", ""},
	{actionServices, "Open Database Services", "Inspect and manage supported local MySQL and PostgreSQL services.", "system local mysql postgresql start stop status", ""},
	{actionBackupCenter, "Open Backup Center", "Create schedules, run or prune backups, manage independent local/SFTP/rclone-pull copies, restore artifacts, and manage the agent. N creates a plan; C opens Copies.", "new saved database connection scheduled automatic copy push pull sftp rclone restore agent history retention encryption zstd zip", ""},
	{actionChangeProfiler, "Open Change Profiler", "Create named anchors, scan for row and schema changes, and inspect saved before/after reports.", "diff snapshot anchor track changes inserted updated deleted audit", ""},
	{actionFullscreen, "Toggle Fullscreen Results", "Expand the result grid to the full workspace or restore the normal layout.", "maximize expand data grid", ""},
	{actionInspectSchema, "Inspect Selected Table Schema", "Show columns, keys, foreign keys, and indexes for the selected table.", "metadata structure columns constraints indexes foreign keys", ""},
	{actionHistory, "Open Query History", "Browse successful queries saved for the active connection and load one into the editor.", "recent sql previous statements", ""},
	{actionExportCSV, "Export Results to CSV", "Choose selected rows, the current page, or all table rows matching the active filters and stream them safely to CSV.", "download save spreadsheet comma separated all filtered matching stream", ""},
	{actionBackup, "Back Up Current Database", "From any workspace panel, create an engine-appropriate backup of the active database. F2 chooses a folder and F3 refreshes destination and staging capacity.", "dump snapshot save restore folder chooser destination staging capacity disk f2 f3", ""},
	{actionImportDump, "Import SQL Dump", "Import a supported PostgreSQL or MySQL dump into the active connection.", "restore upload sql file", ""},
	{actionSelectAll, "Select All Displayed Rows", "Select every currently displayed data row for a bulk result action.", "mark rows bulk csv", ""},
	{actionClearSelection, "Clear Result Row Selection", "Remove the selection marker from all currently displayed result rows.", "unselect deselect rows bulk", ""},
	{actionSettings, "Open Settings", "Configure effective keyboard shortcuts and dashboard health-check behavior.", "preferences keymap bindings configuration", ""},
	{paletteActionUpdates, "Version & Update", "Show the current build, check the latest GitHub release, and install it with checksum verification while preserving the user profile.", "about upgrade latest release current version", "U (Dashboard)"},
	{paletteActionSQLSuggestions, "Open Smart SQL Suggestions", "Focus Query and show context-ranked SQL, typo-tolerant tables, selected-table columns, and ready read-only query templates.", "autocomplete completion template preview count columns typo", "Ctrl+Space"},
	{paletteActionRunQuery, "Run Current SQL", "Execute the SQL currently in the Query editor against the active connection.", "execute statement editor", "Enter"},
	{paletteActionRunSelection, "Run Selected SQL", "Run one highlighted read query. The rest of the draft is never sent.", "execute statement selection editor", "F6"},
	{paletteActionPlan, "Explain Query Plan", "Show a plan for the selection or a single read draft, without ANALYZE.", "index scan explain sql performance", "F7"},
	{paletteActionFavorite, "Save / Remove SQL Favorite", "Save the full draft locally for this connection, or remove the matching favorite. Does not run SQL.", "bookmark favourite snippet pin saved query", "F8"},
	{paletteActionNewTab, "New SQL Tab", "Open a blank draft on this database. Results stay visible.", "query buffer editor", "F2"},
	{paletteActionNextTab, "Next SQL Tab", "Switch to the next draft without running it.", "query buffer editor", "F3"},
	{paletteActionPreviousTab, "Previous SQL Tab", "Switch to the previous draft without running it.", "query buffer editor", "Shift+F3"},
	{paletteActionCloseTab, "Close SQL Tab", "Close the current draft. Nonempty tabs ask before discarding.", "query buffer editor", "F4"},
	{paletteActionRefreshTable, "Refresh Current Table", "Reload the active table page without blocking the interface; Esc cancels safely.", "reload data rows", "F5"},
	{paletteActionRefreshDatabase, "Refresh Database Objects and Data", "Reload tables and objects, then reload the active table with cancellable progress.", "full reload schema sidebar", "Ctrl+F5"},
	{paletteActionToggleTablePin, "Pin / Unpin Selected Table", "Move the selected sidebar table into or out of the persistent pinned section for this database connection.", "favorite favourite top sidebar table", "Space (Tables)"},
	{paletteActionCopyTableName, "Copy Selected Table Name", "Copy the complete selected table identifier without opening it.", "clipboard relation identifier sidebar", "Shift+C / Right-click (Tables)"},
	{paletteActionFindResultColumn, "Find a Result Column", "Focus the selectable header row; type to find and highlight a column, then press Down or Enter for its data.", "header field name jump search highlight columns", "↑ from first data row"},
	{paletteActionCopyColumnName, "Copy Selected Column Name", "Copy the complete name of the selected result column.", "clipboard header field identifier", "Shift+C (Headers)"},
	{paletteActionFilterColumn, "Filter Selected Column", "Open the typed filter builder for the selected result column; Apply updates and Add AND composes.", "where search operator contains starts null", "/"},
	{paletteActionFilterClipboard, "Filter Column by Clipboard", "Apply or update equality on the selected column using the copied value; SQL NULL becomes IS NULL.", "paste value cross table lookup", "V"},
	{paletteActionClearFilters, "Clear All Active Filters", "Remove every active table predicate and reload the first page.", "reset where predicates", "Esc"},
	{paletteActionCopyCell, "Copy Selected Cell", "Copy the complete selected cell value, even when its visible preview is shortened.", "clipboard full raw value", "C"},
	{paletteActionCopyRows, "Copy Rows as JSON, CSV or Markdown", "Preview and copy marked rows, or the current record when none are marked.", "clipboard yank table records", "Y (Results)"},
	{paletteActionExploreRelationships, "Explore Related Rows", "Open parent or child rows using every component of a declared key; repeat across a chain and use Backspace to return.", "relationship parent child join reference navigation composite chain", "F"},
	{paletteActionSortColumn, "Sort by Selected Column", "Toggle the sort order. Table browsing sorts on the server; manual SQL results sort the loaded rows.", "order ascending descending", "S"},
	{paletteActionOpenRowDetail, "Open Row Inspector", "Read and copy full values from the selected row, including multiline text, SQL NULL, and binary data.", "details inspect record full json blob", "Enter"},
	{paletteActionFindCell, "Find in Loaded Results", "Search complete values across this grid. Use n and N to jump between matches.", "search data page cell text value", "Ctrl+F"},
	{paletteActionCompareRows, "Compare Two Rows", "Mark one row with Space and move to another, or mark both. Compare every column side by side.", "diff results values selection", "D (Results)"},
	{paletteActionFitResultColumns, "Fit Result Columns", "Size columns to the loaded page with a cap for long values. Table widths are remembered.", "fit resize width compact columns data grid", "A (Results)"},
	{paletteActionNextPage, "Go to Next Result Page", "Load the next bounded page of the active table with cancellable progress.", "pagination forward", "PgDn / ]"},
	{paletteActionPreviousPage, "Go to Previous Result Page", "Return to the previous bounded page of the active table.", "pagination back", "PgUp / ["},
	{paletteActionFirstPage, "Go to First Result Page", "Jump to the first page of the active table.", "pagination beginning", "Home"},
	{paletteActionLastPage, "Go to Last Result Page", "Count rows matching the active filters and open the final page. Press Esc to cancel.", "pagination end", "End"},
}

func (a *App) showCommandPalette() {
	if a == nil || a.app == nil || a.pages == nil {
		return
	}
	if a.pages.HasPage(pageCommandPalette) {
		a.dismissCommandPalette(true)
		return
	}

	a.paletteReturnPage, _ = a.pages.GetFrontPage()
	a.paletteReturnFocus = a.app.GetFocus()
	a.ensureSidebarSearchIndex()
	items := a.buildCommandPaletteItems()
	paletteShortcut := a.effectiveActionShortcut(actionCommandPalette)
	if paletteShortcut == "" {
		paletteShortcut = "Ctrl+P"
	}

	searchInput := tview.NewInputField().
		SetLabel(" Search ").
		SetPlaceholderTextColor(subtext0).
		SetPlaceholder("commands, tables, columns, views, routines, or recent SQL…")
	searchInput.SetBorder(true).
		SetTitle(fmt.Sprintf(" Command & Object Palette [yellow](%s)[-] ", tview.Escape(paletteShortcut))).
		SetTitleColor(mauve).
		SetBorderColor(blue).
		SetBackgroundColor(bg)
	searchInput.SetFieldBackgroundColor(mantle).
		SetFieldTextColor(text).
		SetLabelColor(peach)

	list := tview.NewList().ShowSecondaryText(false)
	list.SetBorder(true).
		SetTitle(" Matches ").
		SetTitleColor(mauve).
		SetBorderColor(surface1).
		SetBackgroundColor(bg)
	list.SetMainTextColor(text).
		SetSelectedBackgroundColor(surface0).
		SetSelectedTextColor(green)

	detail := tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(true).
		SetWordWrap(true).
		SetScrollable(true)
	detail.SetBorder(true).
		SetTitle(" Selected Item ").
		SetTitleColor(mauve).
		SetBorderColor(surface1).
		SetBackgroundColor(mantle)

	modalW, modalH := a.modalSize(68, 112, 15, 30)
	footer := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter).
		SetText(footerTextThatFits(modalW,
			" [yellow]Type[-] Search  │  [yellow]↑/↓[-] Navigate  │  [yellow]PgUp/PgDn[-] Page  │  [yellow]Enter[-] Open  │  [yellow]Esc[-] Close ",
			"[yellow]↑/↓[-] Move │ [yellow]PgUp/PgDn[-] Page │ [yellow]Enter[-] Open │ [yellow]Esc[-] Close",
			"[yellow]↑/↓[-] Move  [yellow]Enter[-] Open  [yellow]Esc[-] Back"))
	footer.SetBackgroundColor(crust)

	detailHeight := 6
	if modalH < 20 {
		detailHeight = 4
	}
	if modalH < 16 {
		detailHeight = 3
	}
	titleWidth := max(8, modalW-32)

	var matches []commandPaletteMatch
	updateDetail := func(index int) {
		if index < 0 || index >= len(matches) {
			detail.SetText(" [#a6adc8]No matching command or object. Try a shorter search.[-]")
			return
		}
		item := matches[index].item
		shortcut := ""
		if item.shortcut != "" {
			shortcut = fmt.Sprintf("\n [#a6adc8]Shortcut:[-] [yellow]%s[-]", tview.Escape(item.shortcut))
		}
		detail.SetText(fmt.Sprintf(
			" [::b]%s  [#cdd6f4]%s[-][-]%s\n [#a6adc8]%s[-]",
			commandPaletteCategoryTag(item.kind),
			tview.Escape(item.title),
			shortcut,
			tview.Escape(item.description),
		))
		detail.ScrollToBeginning()
	}

	refreshMatches := func(query string) {
		matches = a.searchCommandPaletteItemsWithColumns(items, query, commandPaletteMatchLimit)
		list.Clear().SetOffset(0, 0)
		if strings.TrimSpace(query) == "" {
			list.SetTitle(" Start here · type to search ")
		} else if len(matches) == commandPaletteMatchLimit {
			list.SetTitle(fmt.Sprintf(" Top %d matches · type to narrow ", len(matches)))
		} else {
			list.SetTitle(fmt.Sprintf(" Matches (%d) ", len(matches)))
		}
		// Adding the first row fires the list's changed callback, including
		// when it is the empty-state row.
		if len(matches) == 0 {
			list.AddItem("  [#a6adc8]No matches[-]", "", 0, nil)
			return
		}
		for _, match := range matches {
			item := match.item
			displayTitle, positions := truncateCommandPaletteTitle(item.title, match.titlePositions, titleWidth)
			shortcut := ""
			if item.shortcut != "" {
				shortcut = "  [#a6adc8]" + tview.Escape(item.shortcut) + "[-]"
			}
			list.AddItem(fmt.Sprintf("  %s  %s%s",
				commandPaletteCategoryTag(item.kind),
				highlightCommandPaletteTitle(displayTitle, positions),
				shortcut,
			), "", 0, nil)
		}
	}

	executeSelected := func(index int) {
		if index < 0 || index >= len(matches) {
			return
		}
		a.executeCommandPaletteSelection(matches[index].item)
	}

	moveSelection := func(delta int) {
		if len(matches) == 0 {
			return
		}
		list.SetCurrentItem(clamp(list.GetCurrentItem()+delta, 0, len(matches)-1))
	}

	searchInput.SetChangedFunc(refreshMatches)
	searchInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			a.dismissCommandPalette(true)
			return nil
		case tcell.KeyUp:
			moveSelection(-1)
			return nil
		case tcell.KeyDown:
			moveSelection(1)
			return nil
		case tcell.KeyPgUp, tcell.KeyPgDn:
			_, _, _, height := list.GetInnerRect()
			step := max(1, height)
			if event.Key() == tcell.KeyPgUp {
				step = -step
			}
			moveSelection(step)
			return nil
		case tcell.KeyEnter:
			executeSelected(list.GetCurrentItem())
			return nil
		}
		return event
	})
	list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		updateDetail(index)
	})
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		// A mouse selection arrives before tview updates GetCurrentItem.
		executeSelected(index)
	})
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.dismissCommandPalette(true)
			return nil
		}
		return event
	})

	container := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(searchInput, 3, 0, true).
		AddItem(list, 0, 1, false).
		AddItem(detail, detailHeight, 0, false).
		AddItem(footer, 1, 0, false)
	// Reading the preview or clicking an empty area must not take focus
	// away from Search. Ignore the border, which List treats as an item.
	container.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		x, y := event.Position()
		if action == tview.MouseLeftDown && !searchInput.InRect(x, y) ||
			action == tview.MouseLeftClick && list.InRect(x, y) && (len(matches) == 0 || tableListIndexAtPoint(list, x, y) < 0) {
			return tview.MouseConsumed, nil
		}
		return action, event
	})
	grid := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(container, 1, 1, 1, 1, 0, 0, true)

	refreshMatches("")
	a.pages.AddPage(pageCommandPalette, grid, true, true)
	a.app.SetFocus(searchInput)
}

func (a *App) executeCommandPaletteSelection(item commandPaletteItem) {
	guideAlreadyOpen := item.kind == commandPaletteAction && item.action == actionHelp && a.paletteReturnPage == "help"
	restoreFocus := item.kind == commandPaletteAction && item.action == actionHelp
	a.dismissCommandPalette(restoreFocus)
	if guideAlreadyOpen {
		return
	}
	a.executeCommandPaletteItem(item)
}

func (a *App) dismissCommandPalette(restoreFocus bool) {
	if a == nil || a.pages == nil {
		return
	}
	returnPage := a.paletteReturnPage
	returnFocus := a.paletteReturnFocus
	a.paletteReturnPage = ""
	a.paletteReturnFocus = nil
	a.pages.RemovePage(pageCommandPalette)
	if !restoreFocus || a.app == nil {
		return
	}
	if returnPage != "" && a.pages.HasPage(returnPage) {
		a.pages.ShowPage(returnPage).SendToFront(returnPage)
	}
	if returnFocus != nil {
		a.app.SetFocus(returnFocus)
		return
	}
	if a.db != nil && a.tables != nil {
		a.setFocusWithColor(a.tables)
	}
}

func (a *App) buildCommandPaletteItems() []commandPaletteItem {
	connectionCount := 0
	if a.store != nil {
		connectionCount = len(a.store.Connections)
	}
	items := make([]commandPaletteItem, 0, len(commandPaletteActionSpecs)+connectionCount+len(a.tableIdentifiers)+len(a.databaseObjects)+commandPaletteQueryLimit)
	for index, spec := range commandPaletteActionSpecs {
		shortcut := spec.shortcut
		if a.keymap != nil && a.keymap.actionByBinding[strings.ToLower(shortcut)] != "" {
			shortcut = ""
		}
		if shortcut == "" {
			shortcut = a.effectiveActionShortcut(spec.action)
		}
		items = append(items, commandPaletteItem{
			id:          "action:" + string(spec.action),
			kind:        commandPaletteAction,
			title:       spec.title,
			description: spec.description,
			keywords:    spec.keywords + " " + string(spec.action),
			shortcut:    shortcut,
			action:      spec.action,
			sortOrder:   index,
		})
	}
	if a.store != nil {
		for index, connection := range a.store.Connections {
			if strings.TrimSpace(connection.ID) == "" {
				continue
			}
			name := nonEmptyOr(strings.TrimSpace(connection.Name), string(connection.Type))
			items = append(items, commandPaletteItem{
				id:          "backup-connection:" + connection.ID,
				kind:        commandPaletteBackupJob,
				title:       "Schedule backup · " + name,
				description: fmt.Sprintf("Create a backup job with saved %s connection %s already selected. Safe defaults are ready to save or refine.", connection.TypeLabel(), name),
				keywords:    "saved connection schedule automatic backup destination retention",
				shortcut:    "Dashboard Ctrl+B",
				objectName:  connection.ID,
				sortOrder:   70 + index,
			})
		}
	}

	tableNames := make([]string, 0, len(a.tableIdentifiers))
	for _, name := range a.tableIdentifiers {
		if strings.TrimSpace(name) != "" {
			tableNames = append(tableNames, name)
		}
	}
	sort.Strings(tableNames)
	for index, name := range uniqueCommandPaletteStrings(tableNames) {
		items = append(items, commandPaletteItem{
			id:          "table:" + name,
			kind:        commandPaletteTable,
			title:       name,
			description: fmt.Sprintf("Open table %s and browse its rows in the Results panel.", name),
			keywords:    "database relation records rows data",
			objectName:  name,
			sortOrder:   100 + index,
		})
	}

	type paletteObject struct {
		kind    commandPaletteItemKind
		objType database.DBObjectType
		name    string
	}
	objects := make([]paletteObject, 0, len(a.databaseObjects))
	for _, object := range a.databaseObjects {
		kind, ok := commandPaletteKindForObjectType(object.objType)
		if !ok || strings.TrimSpace(object.name) == "" {
			continue
		}
		objects = append(objects, paletteObject{kind: kind, objType: object.objType, name: object.name})
	}
	sort.SliceStable(objects, func(i, j int) bool {
		if objects[i].kind == objects[j].kind {
			return objects[i].name < objects[j].name
		}
		return objects[i].kind < objects[j].kind
	})
	seenObjects := map[string]struct{}{}
	for index, object := range objects {
		id := string(object.kind) + ":" + object.name
		if _, seen := seenObjects[id]; seen {
			continue
		}
		seenObjects[id] = struct{}{}
		description := fmt.Sprintf("Inspect the read-only definition for %s %s.", object.kind, object.name)
		if object.kind == commandPaletteView {
			description = fmt.Sprintf("Open view %s and browse its rows in the Results panel.", object.name)
		}
		items = append(items, commandPaletteItem{
			id:          id,
			kind:        object.kind,
			title:       object.name,
			description: description,
			keywords:    "database object schema definition ddl metadata",
			objectName:  object.name,
			objectType:  object.objType,
			sortOrder:   200 + index,
		})
	}

	if a.historyMgr != nil {
		if connectionKey, ok := a.activeConnectionKey(); ok {
			favorites, _ := a.historyMgr.Favorites(connectionKey)
			for i, entry := range favorites {
				items = append(items, commandPaletteItem{
					id:          fmt.Sprintf("favorite:%d", i),
					kind:        commandPaletteFavorite,
					title:       truncateForDisplay(compactSQL(entry.SQL), 100),
					description: "Load this saved draft without running it:\n\n" + entry.SQL,
					keywords:    "favorite favourite saved sql snippet bookmark",
					query:       entry.SQL,
				})
			}
			entries := a.historyMgr.Entries(connectionKey)
			sort.SliceStable(entries, func(i, j int) bool {
				return entries[i].Timestamp.After(entries[j].Timestamp)
			})
			seenQueries := map[string]struct{}{}
			for _, entry := range entries {
				query := strings.TrimSpace(entry.SQL)
				if query == "" {
					continue
				}
				if _, seen := seenQueries[query]; seen {
					continue
				}
				seenQueries[query] = struct{}{}
				timestamp := "Recorded in query history"
				if !entry.Timestamp.IsZero() {
					timestamp = "Executed " + entry.Timestamp.Local().Format("2006-01-02 15:04:05")
				}
				items = append(items, commandPaletteItem{
					id:          fmt.Sprintf("query:%d", len(seenQueries)),
					kind:        commandPaletteQuery,
					title:       truncateForDisplay(compactSQL(query), 100),
					description: timestamp + ". Load this SQL into the Query editor:\n\n" + query,
					keywords:    "recent previous history sql statement",
					query:       query,
					sortOrder:   300 + len(seenQueries),
				})
				if len(seenQueries) >= commandPaletteQueryLimit {
					break
				}
			}
		}
	}

	return items
}

func (a *App) effectiveActionShortcut(action keymapAction) string {
	var bindings []string
	if a != nil && a.settings != nil {
		bindings = cleanBindings(a.settings.Keymap[string(action)])
	}
	if len(bindings) == 0 {
		bindings = cleanBindings(config.DefaultKeymapBindings()[string(action)])
	}
	if len(bindings) > 2 {
		bindings = bindings[:2]
	}
	formatted := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		formatted = append(formatted, formatCommandPaletteShortcut(binding))
	}
	return strings.Join(formatted, " / ")
}

func (a *App) commandPaletteShortcutHint() string {
	if shortcut := a.effectiveActionShortcut(actionCommandPalette); shortcut != "" {
		return shortcut
	}
	return "Ctrl+P"
}

func formatCommandPaletteShortcut(binding string) string {
	formatted := strings.ToUpper(strings.TrimSpace(binding))
	replacer := strings.NewReplacer(
		"CONTROL", "Ctrl",
		"CTRL", "Ctrl",
		"COMMAND", "Cmd",
		"CMD", "Cmd",
		"OPTION", "Alt",
		"ALT", "Alt",
		"SHIFT", "Shift",
	)
	return replacer.Replace(formatted)
}

func commandPaletteKindForObjectType(objectType database.DBObjectType) (commandPaletteItemKind, bool) {
	switch objectType {
	case database.ObjViews:
		return commandPaletteView, true
	case database.ObjFunctions:
		return commandPaletteFunction, true
	case database.ObjStoredProcedures:
		return commandPaletteProcedure, true
	case database.ObjTriggers:
		return commandPaletteTrigger, true
	default:
		return "", false
	}
}

func uniqueCommandPaletteStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	result := make([]string, 0, len(values))
	last := ""
	for _, value := range values {
		if len(result) > 0 && value == last {
			continue
		}
		result = append(result, value)
		last = value
	}
	return result
}

func searchCommandPaletteItems(items []commandPaletteItem, query string) []commandPaletteMatch {
	return searchCommandPaletteItemsLimit(items, query, 0)
}

func searchCommandPaletteItemsLimit(items []commandPaletteItem, query string, limit int) []commandPaletteMatch {
	return searchPalette(items, nil, sidebarSearchLookup{}, query, limit)
}

func (a *App) searchCommandPaletteItemsWithColumns(items []commandPaletteItem, query string, limit int) []commandPaletteMatch {
	if strings.TrimSpace(query) == "" {
		return a.commandPaletteStartMatches(items, limit)
	}
	return searchPalette(items, a.sidebarSearchIndex, a.sidebarSearchLookup, query, limit)
}

// Rank references from both sources together. A broad search can match every
// column in the catalog; only the final rows need labels and highlights.
type paletteHit struct {
	score, sortOrder, sourceIndex int
	column                        *sidebarSearchEntry // nil for an item in the base palette
}

func comparePaletteHits(a, b paletteHit) int {
	if a.score != b.score {
		return cmp.Compare(a.score, b.score)
	}
	if a.sortOrder != b.sortOrder {
		return cmp.Compare(a.sortOrder, b.sortOrder)
	}
	return cmp.Compare(a.sourceIndex, b.sourceIndex)
}

type paletteRanking struct {
	limit int
	hits  []paletteHit
}

func (r *paletteRanking) add(hit paletteHit) {
	if r.limit <= 0 || len(r.hits) < r.limit {
		r.hits = append(r.hits, hit)
		if len(r.hits) == r.limit {
			slices.SortFunc(r.hits, comparePaletteHits)
		}
		return
	}
	// Once full, reject worse hits in constant time. Ties still use the
	// original sort order and source index, independent of traversal order.
	if comparePaletteHits(hit, r.hits[r.limit-1]) >= 0 {
		return
	}
	at, _ := slices.BinarySearchFunc(r.hits[:r.limit-1], hit, comparePaletteHits)
	copy(r.hits[at+1:], r.hits[at:])
	r.hits[at] = hit
}

func (r *paletteRanking) matches(items []commandPaletteItem, terms []string) []commandPaletteMatch {
	if len(r.hits) != r.limit {
		slices.SortFunc(r.hits, comparePaletteHits)
	}
	highlightSize := 0
	for _, term := range terms {
		highlightSize += utf8.RuneCountInString(term)
	}
	matches := make([]commandPaletteMatch, len(r.hits))
	for index, hit := range r.hits {
		match := &matches[index]
		match.score, match.sourceIndex = hit.score, hit.sourceIndex
		if entry := hit.column; entry != nil {
			title := entry.table + "." + entry.column
			match.item = commandPaletteItem{
				id: "column:" + title, kind: commandPaletteColumn, title: title,
				description: "Open table " + entry.table + " and select column " + entry.column + " in the Results header.",
				keywords:    "field schema table column", objectName: entry.table, columnName: entry.column,
				sortOrder: hit.sortOrder,
			}
		} else {
			match.item = items[hit.sourceIndex]
		}
		positions := make([]int, 0, min(highlightSize, len(match.item.title)))
		for _, term := range terms {
			positions = appendPalettePositions(positions, match.item.title, term)
		}
		if len(terms) > 1 {
			slices.Sort(positions)
			positions = slices.Compact(positions)
		}
		if len(positions) > 0 {
			match.titlePositions = positions
		}
	}
	return matches
}

func searchPalette(items []commandPaletteItem, entries []sidebarSearchEntry, lookup sidebarSearchLookup, query string, limit int) []commandPaletteMatch {
	terms := strings.Fields(strings.ToLower(query))
	ranking := paletteRanking{limit: limit}
	if len(entries) > 0 && len(terms) > 0 && limit > 0 {
		ranking.searchColumns(entries, lookup, terms)
	}
	// A column match does not imply that commands, history or tables can
	// be skipped. Each term can match a different field on the same item.
	if len(items) > 0 {
		ranking.searchItems(items, terms)
	}
	return ranking.matches(items, terms)
}

// Tables and routines share long runs of identical keywords, kinds and
// sometimes descriptions. Reuse only the last score for each field and term;
// no catalog-sized cache or invalidation is needed between keystrokes.
type paletteFieldScore struct {
	text  string
	score int
}

func (f *paletteFieldScore) weighted(text, term string, weight int) int {
	if text == "" {
		return math.MaxInt
	}
	if f.text != text {
		f.text, f.score = text, math.MaxInt
		if score, ok := fuzzySubsequenceScore(text, term); ok {
			f.score = weight + score
		}
	}
	return f.score
}

func (r *paletteRanking) searchItems(items []commandPaletteItem, terms []string) {
	previous := make([]struct {
		keywords, description, shortcut, kind paletteFieldScore
	}, len(terms))
itemsLoop:
	for index := range items {
		item := &items[index]
		total := 0
		for i, term := range terms {
			best := math.MaxInt
			if score, ok := fuzzySubsequenceScore(item.title, term); ok {
				best = score
			}
			if item.objectName != "" && item.objectName != item.title {
				if score, ok := fuzzySubsequenceScore(item.objectName, term); ok {
					best = min(best, score)
				}
			}
			fields := &previous[i]
			best = min(best, fields.keywords.weighted(item.keywords, term, 80))
			best = min(best, fields.description.weighted(item.description, term, 120))
			best = min(best, fields.shortcut.weighted(item.shortcut, term, 160))
			best = min(best, fields.kind.weighted(string(item.kind), term, 180))
			if best == math.MaxInt {
				continue itemsLoop
			}
			total += best
		}
		r.add(paletteHit{score: total, sortOrder: item.sortOrder, sourceIndex: index})
	}
}

func (a *App) commandPaletteStartMatches(items []commandPaletteItem, limit int) []commandPaletteMatch {
	var suggested []keymapAction
	switch {
	case a.db == nil || a.paletteReturnPage == "dashboard":
		suggested = []keymapAction{paletteActionConnectSQLite, paletteActionNewConnection, actionHelp}
	case a.paletteReturnFocus == a.results && a.hasResultDataRows():
		row, _ := a.results.GetSelection()
		hasSelectedRow := a.isSelectableResultRow(row)
		if hasSelectedRow {
			suggested = append(suggested, paletteActionOpenRowDetail)
		}
		suggested = append(suggested, paletteActionFindResultColumn, paletteActionFitResultColumns, paletteActionFindCell, paletteActionCompareRows)
		if a.isTableResultActive() {
			suggested = append(suggested, paletteActionFilterColumn)
			if hasSelectedRow {
				suggested = append(suggested, paletteActionExploreRelationships)
			}
		}
	case a.queryInput != nil && a.paletteReturnFocus == a.queryInput:
		suggested = []keymapAction{paletteActionSQLSuggestions, actionHistory, paletteActionNewTab}
		if strings.TrimSpace(a.queryInput.GetText()) != "" {
			suggested = append(suggested, paletteActionRunQuery)
		}
	default:
		if a.selectedTable != "" {
			suggested = append(suggested, actionInspectSchema)
		}
		suggested = append(suggested, actionFocusQuery, actionHelp)
	}
	ranking := paletteRanking{limit: limit}
	for index := range items {
		item := &items[index]
		if a.db == nil && commandPaletteActionNeedsConnection(item.action) {
			continue
		}
		hit := paletteHit{sortOrder: item.sortOrder, sourceIndex: index}
		if priority := slices.Index(suggested, item.action); priority >= 0 {
			hit.score = priority - len(suggested)
		}
		ranking.add(hit)
	}
	return ranking.matches(items, nil)
}

func searchSidebarColumnPalette(entries []sidebarSearchEntry, query string, limit int) []commandPaletteMatch {
	return searchSidebarColumnPaletteWithLookup(entries, sidebarSearchLookup{}, query, limit)
}

func searchSidebarColumnPaletteWithLookup(entries []sidebarSearchEntry, lookup sidebarSearchLookup, query string, limit int) []commandPaletteMatch {
	return searchPalette(nil, entries, lookup, query, limit)
}

func (r *paletteRanking) searchColumns(entries []sidebarSearchEntry, lookup sidebarSearchLookup, terms []string) {
	// Try literal then fuzzy matches on the narrowest exact anchor first.
	// Only search the whole catalog if neither pass found a column.
	candidates := exactSidebarSearchCandidates(lookup, terms)
	for {
		r.searchColumnCandidates(entries, candidates, terms, false)
		if len(r.hits) == 0 {
			r.searchColumnCandidates(entries, candidates, terms, true)
		}
		if len(r.hits) > 0 || len(candidates) == 0 {
			return
		}
		candidates = nil
	}
}

func (r *paletteRanking) searchColumnCandidates(entries []sidebarSearchEntry, candidates []int, terms []string, allowFuzzy bool) {
	visit := func(sourceIndex int) {
		entry := &entries[sourceIndex]
		if entry.column == "" {
			return
		}
		score := 0
		for _, term := range terms {
			termScore, ok := sidebarColumnPaletteTermScore(entry, term, allowFuzzy)
			if !ok {
				return
			}
			score += termScore
		}
		r.add(paletteHit{score: score, sortOrder: 150 + entry.order, sourceIndex: sourceIndex + 1_000_000, column: entry})
	}
	if len(candidates) > 0 {
		for _, sourceIndex := range candidates {
			if sourceIndex >= 0 && sourceIndex < len(entries) {
				visit(sourceIndex)
			}
		}
	} else {
		for sourceIndex := range entries {
			visit(sourceIndex)
		}
	}
}

func sidebarColumnPaletteTermScore(entry *sidebarSearchEntry, term string, allowFuzzy bool) (int, bool) {
	if strings.Contains(term, ".") {
		return sidebarSearchEntryScore(*entry, term, allowFuzzy)
	}
	best := math.MaxInt
	if strings.Contains(entry.columnFolded, term) {
		best = sidebarTextMatchScore(entry.columnFolded, term)
		if best <= 50 { // Even an exact table name has a 50-point penalty.
			return best, true
		}
	} else if allowFuzzy && len(term) < len(entry.columnFolded) {
		if score, ok := foldedSubsequenceScore(entry.columnFolded, term); ok {
			best = 80 + score
		}
	}
	if strings.Contains(entry.tableFolded, term) {
		best = min(best, 50+sidebarTextMatchScore(entry.tableFolded, term))
	} else if allowFuzzy && len(term) < len(entry.tableFolded) {
		if score, ok := foldedSubsequenceScore(entry.tableFolded, term); ok {
			best = min(best, 130+score)
		}
	}
	return best, best != math.MaxInt
}

func fuzzySubsequenceScore(candidate, query string) (int, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return 0, true
	}
	// Digits and punctuation must occur literally, even in a fuzzy match.
	if last := query[len(query)-1]; last < utf8.RuneSelf && !unicode.IsLetter(rune(last)) && strings.IndexByte(candidate, last) < 0 {
		return 0, false
	}
	if !isASCIIString(candidate) || !isASCIIString(query) {
		_, score, ok := fuzzySubsequenceMatch(candidate, query)
		return score, ok
	}
	if len(candidate) == 0 || len(query) > len(candidate) {
		return 0, false
	}

	queryIndex := 0
	start := -1
	previous := -2
	boundaryBonus := 0
	contiguousBonus := 0
	last := -1
	for candidateIndex := 0; candidateIndex < len(candidate) && queryIndex < len(query); candidateIndex++ {
		if asciiLower(candidate[candidateIndex]) != asciiLower(query[queryIndex]) {
			continue
		}
		if start < 0 {
			start = candidateIndex
		}
		if candidateIndex == previous+1 {
			contiguousBonus += 3
		}
		if candidateIndex == 0 || isCommandPaletteBoundary(rune(candidate[candidateIndex-1])) {
			boundaryBonus += 4
		}
		previous = candidateIndex
		last = candidateIndex
		queryIndex++
	}
	if queryIndex != len(query) {
		return 0, false
	}
	span := last - start + 1
	gaps := span - len(query)
	score := start*6 + gaps*5 + len(candidate) - len(query) - contiguousBonus - boundaryBonus
	if asciiEqualFold(candidate, query) {
		score -= 200
	} else if asciiHasPrefixFold(candidate, query) {
		score -= 100
	} else if asciiIndexFold(candidate, query) >= 0 {
		score -= 50
	}
	return score, true
}

func isASCIIString(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiLower(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}

func asciiEqualFold(left, right string) bool {
	return len(left) == len(right) && asciiHasPrefixFold(left, right)
}

func asciiHasPrefixFold(candidate, prefix string) bool {
	if len(prefix) > len(candidate) {
		return false
	}
	for index := range len(prefix) {
		if asciiLower(candidate[index]) != asciiLower(prefix[index]) {
			return false
		}
	}
	return true
}

func asciiIndexFold(candidate, query string) int {
	if query == "" {
		return 0
	}
	for start := 0; start+len(query) <= len(candidate); start++ {
		if asciiHasPrefixFold(candidate[start:], query) {
			return start
		}
	}
	return -1
}

// Highlight in rune coordinates, without rescoring the winning items. A term
// may have matched only the description, so discard partial title matches.
func appendPalettePositions(positions []int, title, term string) []int {
	start := len(positions)
	wanted, size := utf8.DecodeRuneInString(term)
	index := 0
	for _, r := range title {
		if unicode.ToLower(r) == wanted {
			positions = append(positions, index)
			term = term[size:]
			if term == "" {
				return positions
			}
			wanted, size = utf8.DecodeRuneInString(term)
		}
		index++
	}
	return positions[:start]
}

func fuzzySubsequenceMatch(candidate, query string) ([]int, int, bool) {
	lowerQuery := strings.ToLower(strings.TrimSpace(query))
	if lowerQuery == "" {
		return nil, 0, true
	}
	positions := appendPalettePositions(nil, candidate, lowerQuery)
	if len(positions) == 0 {
		return nil, 0, false
	}

	candidateRunes := []rune(candidate)
	start := positions[0]
	span := positions[len(positions)-1] - start + 1
	gaps := span - len(positions)
	score := start*6 + gaps*5 + len(candidateRunes) - len(positions)
	for index, position := range positions {
		if index > 0 && position == positions[index-1]+1 {
			score -= 3
		}
		if position == 0 || isCommandPaletteBoundary(candidateRunes[position-1]) {
			score -= 4
		}
	}
	lowerCandidate := strings.ToLower(candidate)
	if lowerCandidate == lowerQuery {
		score -= 200
	} else if strings.HasPrefix(lowerCandidate, lowerQuery) {
		score -= 100
	} else if strings.Contains(lowerCandidate, lowerQuery) {
		score -= 50
	}
	return positions, score, true
}

func isCommandPaletteBoundary(r rune) bool {
	return unicode.IsSpace(r) || r == '_' || r == '-' || r == '.' || r == '/' || r == ':'
}

func highlightCommandPaletteTitle(title string, positions []int) string {
	if len(positions) == 0 {
		return tview.Escape(title)
	}
	positionSet := make(map[int]struct{}, len(positions))
	for _, position := range positions {
		positionSet[position] = struct{}{}
	}

	var output, segment strings.Builder
	segmentHighlighted := false
	haveSegment := false
	flush := func() {
		if segment.Len() == 0 {
			return
		}
		if segmentHighlighted {
			output.WriteString("[black:#f9e2af:b]")
		}
		output.WriteString(tview.Escape(segment.String()))
		if segmentHighlighted {
			output.WriteString("[-:-:-]")
		}
		segment.Reset()
	}
	for index, r := range []rune(title) {
		_, shouldHighlight := positionSet[index]
		if haveSegment && shouldHighlight != segmentHighlighted {
			flush()
		}
		segmentHighlighted = shouldHighlight
		haveSegment = true
		segment.WriteRune(r)
	}
	flush()
	return output.String()
}

func truncateCommandPaletteTitle(title string, positions []int, maxRunes int) (string, []int) {
	runes := []rune(title)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return title, positions
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes]), commandPalettePositionsBefore(positions, maxRunes)
	}
	visible := maxRunes - 3
	return string(runes[:visible]) + "...", commandPalettePositionsBefore(positions, visible)
}

func commandPalettePositionsBefore(positions []int, limit int) []int {
	filtered := make([]int, 0, len(positions))
	for _, position := range positions {
		if position >= 0 && position < limit {
			filtered = append(filtered, position)
		}
	}
	return filtered
}

func commandPaletteCategoryTag(kind commandPaletteItemKind) string {
	switch kind {
	case commandPaletteAction:
		return "[#cba6f7]ACTION[-]"
	case commandPaletteTable:
		return "[#89b4fa]TABLE[-]"
	case commandPaletteColumn:
		return "[#74c7ec]COLUMN[-]"
	case commandPaletteView:
		return "[#94e2d5]VIEW[-]"
	case commandPaletteFunction:
		return "[#a6e3a1]FUNCTION[-]"
	case commandPaletteProcedure:
		return "[#f9e2af]PROCEDURE[-]"
	case commandPaletteTrigger:
		return "[#ffb496]TRIGGER[-]"
	case commandPaletteQuery:
		return "[#a6adc8]RECENT SQL[-]"
	case commandPaletteFavorite:
		return "[#f9e2af]FAVORITE[-]"
	case commandPaletteBackupJob:
		return "[#a6e3a1]BACKUP[-]"
	default:
		return "[#a6adc8]ITEM[-]"
	}
}

func (a *App) executeCommandPaletteItem(item commandPaletteItem) {
	switch item.kind {
	case commandPaletteAction:
		a.executeCommandPaletteAction(item.action, item.title)
	case commandPaletteTable:
		a.openCommandPaletteTable(item.objectName)
	case commandPaletteColumn:
		a.openCommandPaletteColumn(item.objectName, item.columnName)
	case commandPaletteView, commandPaletteFunction, commandPaletteProcedure, commandPaletteTrigger:
		a.openCommandPaletteDatabaseObject(item.objectType, item.objectName)
	case commandPaletteQuery, commandPaletteFavorite:
		a.loadCommandPaletteQuery(item.query)
	case commandPaletteBackupJob:
		a.showBackupCenter()
		if a.pages.HasPage(pageBackupCenter) {
			a.showBackupJobFormForConnection(nil, item.objectName)
		}
	}
}

func (a *App) executeCommandPaletteAction(action keymapAction, title string) {
	if commandPaletteActionNeedsConnection(action) && !a.commandPaletteRequireConnection(title) {
		return
	}

	switch action {
	case paletteActionConnectSQLite:
		a.showSQLiteConnectionForm()
	case paletteActionNewConnection:
		a.showConnectionForm(nil)
	case actionFocusTables:
		a.showCommandPaletteWorkspace(a.tables)
	case actionFocusQuery:
		a.showCommandPaletteWorkspace(a.queryInput)
	case actionFocusResults:
		a.showCommandPaletteWorkspace(a.results)
	case actionDashboard:
		a.pages.HidePage("main")
		a.guideResize = nil
		a.pages.RemovePage("help")
		a.showDashboard()
	case actionHelp:
		a.showHelp()
	case actionServices:
		a.showServiceDashboard()
	case actionBackupCenter:
		a.showBackupCenter()
	case actionChangeProfiler:
		a.showChangeProfiler()
	case actionFullscreen:
		a.pages.SwitchToPage("main")
		a.toggleExpandResults()
	case actionBackup:
		a.pages.SwitchToPage("main")
		a.showBackupModal()
	case actionExportCSV:
		a.pages.SwitchToPage("main")
		a.exportCurrentResultsToCSV()
	case actionHistory:
		a.pages.SwitchToPage("main")
		a.showHistoryModal()
	case actionSettings:
		a.showSettings()
	case paletteActionUpdates:
		a.showUpdates()
	case actionImportDump:
		a.pages.SwitchToPage("main")
		a.showImportModal()
	case actionInspectSchema:
		a.pages.SwitchToPage("main")
		a.showSelectedTableMetadata()
	case actionSelectAll:
		a.pages.SwitchToPage("main")
		a.selectAllResultRows()
		a.setFocusWithColor(a.results)
	case actionClearSelection:
		a.pages.SwitchToPage("main")
		a.clearResultRowSelection()
		a.setFocusWithColor(a.results)
	case paletteActionNewTab, paletteActionNextTab, paletteActionPreviousTab, paletteActionCloseTab:
		a.showCommandPaletteWorkspace(a.queryInput)
		a.runQueryTabAction(map[keymapAction]string{
			paletteActionNewTab: "new", paletteActionNextTab: "next",
			paletteActionPreviousTab: "previous", paletteActionCloseTab: "close",
		}[action])
	case paletteActionRunSelection, paletteActionPlan, paletteActionFavorite:
		a.showCommandPaletteWorkspace(a.queryInput)
		a.runQueryTabAction(map[keymapAction]string{
			paletteActionRunSelection: "selection", paletteActionPlan: "plan", paletteActionFavorite: "favorite",
		}[action])
	case paletteActionRunQuery:
		a.showCommandPaletteWorkspace(a.queryInput)
		query := strings.TrimSpace(a.queryInput.GetText())
		if query == "" {
			a.ShowAlert(fmt.Sprintf("%s No query to execute.\n\nType SQL in the Query panel first.", iconInfo), "main")
			return
		}
		a.ExecuteQuery(query)
	case paletteActionSQLSuggestions:
		a.showCommandPaletteWorkspace(a.queryInput)
		a.refreshSQLCompletions(true)
	case paletteActionRefreshTable:
		a.showCommandPaletteWorkspace(a.results)
		a.refreshCurrentTableAsync()
	case paletteActionRefreshDatabase:
		a.pages.SwitchToPage("main")
		a.refreshDataAsync()
	case paletteActionToggleTablePin:
		a.showCommandPaletteWorkspace(a.tables)
		a.toggleSelectedTablePin()
	case paletteActionCopyTableName:
		a.showCommandPaletteWorkspace(a.tables)
		a.copySelectedTableName()
	case paletteActionFindResultColumn:
		a.showCommandPaletteWorkspace(a.results)
		a.focusResultColumnHeader()
	case paletteActionFindCell:
		a.showCommandPaletteWorkspace(a.results)
		a.showResultFind()
	case paletteActionCompareRows:
		a.showCommandPaletteWorkspace(a.results)
		a.compareLoadedRows()
	case paletteActionCopyColumnName:
		a.showCommandPaletteWorkspace(a.results)
		a.copySelectedResultColumnName()
	case paletteActionFilterColumn:
		a.showCommandPaletteWorkspace(a.results)
		a.showResultFilterModal()
	case paletteActionFilterClipboard:
		a.showCommandPaletteWorkspace(a.results)
		a.filterSelectedResultColumnByClipboard()
	case paletteActionClearFilters:
		a.showCommandPaletteWorkspace(a.results)
		a.clearResultFilterAndReload()
	case paletteActionCopyRows:
		a.showCommandPaletteWorkspace(a.results)
		a.showRowCopy()
	case paletteActionCopyCell:
		a.showCommandPaletteWorkspace(a.results)
		a.copyCurrentResultCell()
	case paletteActionExploreRelationships:
		a.showCommandPaletteWorkspace(a.results)
		a.exploreSelectedRelationships()
	case paletteActionSortColumn:
		a.showCommandPaletteWorkspace(a.results)
		_, column := a.results.GetSelection()
		a.toggleSort(column)
	case paletteActionOpenRowDetail:
		a.showCommandPaletteWorkspace(a.results)
		row, _ := a.results.GetSelection()
		if !a.isSelectableResultRow(row) {
			a.flashStatus("[yellow]Select a data row to inspect[-]", a.currentResultRowCount(), 1600*time.Millisecond)
			return
		}
		a.showRowDetail(row)
	case paletteActionFitResultColumns:
		a.showCommandPaletteWorkspace(a.results)
		a.autoFitResultColumns()
	case paletteActionNextPage:
		a.showCommandPaletteWorkspace(a.results)
		a.nextPage()
	case paletteActionPreviousPage:
		a.showCommandPaletteWorkspace(a.results)
		a.prevPage()
	case paletteActionFirstPage:
		a.showCommandPaletteWorkspace(a.results)
		a.firstPage()
	case paletteActionLastPage:
		a.showCommandPaletteWorkspace(a.results)
		a.lastPage()
	}
}

func commandPaletteActionNeedsConnection(action keymapAction) bool {
	switch action {
	case actionFocusTables, actionFocusQuery, actionFocusResults, actionFullscreen,
		actionBackup, actionExportCSV, actionHistory, actionImportDump,
		actionInspectSchema, actionSelectAll, actionClearSelection,
		paletteActionNewTab, paletteActionNextTab, paletteActionPreviousTab, paletteActionCloseTab,
		paletteActionRunQuery, paletteActionRunSelection, paletteActionPlan, paletteActionFavorite,
		paletteActionSQLSuggestions, paletteActionRefreshTable, paletteActionRefreshDatabase,
		paletteActionToggleTablePin, paletteActionCopyTableName,
		paletteActionFindResultColumn, paletteActionCopyColumnName, paletteActionFindCell, paletteActionCompareRows,
		paletteActionFilterColumn, paletteActionFilterClipboard, paletteActionClearFilters,
		paletteActionCopyCell, paletteActionCopyRows, paletteActionExploreRelationships, paletteActionSortColumn,
		paletteActionOpenRowDetail, paletteActionFitResultColumns, paletteActionNextPage, paletteActionPreviousPage,
		paletteActionFirstPage, paletteActionLastPage:
		return true
	default:
		return false
	}
}

func (a *App) commandPaletteRequireConnection(actionTitle string) bool {
	if a != nil && a.db != nil {
		return true
	}
	returnPage, _ := a.pages.GetFrontPage()
	if returnPage == "" {
		a.showDashboard()
		returnPage = "dashboard"
	}
	a.ShowAlert(fmt.Sprintf("%s %s requires an active database connection.\n\nConnect from the Dashboard and try again.", iconInfo, actionTitle), returnPage)
	return false
}

func (a *App) showCommandPaletteWorkspace(target tview.Primitive) {
	if a == nil || target == nil {
		return
	}
	a.pages.SwitchToPage("main")
	a.setFocusWithColor(target)
}

func (a *App) openCommandPaletteTable(tableName string) {
	if strings.TrimSpace(tableName) == "" || !a.commandPaletteRequireConnection("Opening a table") {
		return
	}
	a.pages.SwitchToPage("main")
	a.selectTableListIdentifier(tableName)
	a.setFocusWithColor(a.tables)
	a.openSidebarTable(tableName, func() { a.setFocusWithColor(a.results) })
}

func (a *App) openCommandPaletteColumn(tableName, columnName string) {
	if strings.TrimSpace(tableName) == "" || strings.TrimSpace(columnName) == "" || !a.commandPaletteRequireConnection("Finding a column") {
		return
	}
	a.pages.SwitchToPage("main")
	a.revealSidebarColumn(tableName, columnName)
	a.flashStatus(fmt.Sprintf("[teal]Opening %s.%s…[-]", tview.Escape(tableName), tview.Escape(columnName)), a.currentResultRowCount(), 1800*time.Millisecond)
	a.openSidebarColumn(sidebarColumnRef{table: tableName, column: columnName})
}

func (a *App) openCommandPaletteDatabaseObject(objectType database.DBObjectType, objectName string) {
	if strings.TrimSpace(objectName) == "" || !a.commandPaletteRequireConnection("Opening a database object") {
		return
	}
	a.pages.SwitchToPage("main")
	for index, object := range a.databaseObjects {
		if object.objType == objectType && object.name == objectName {
			a.tables.SetCurrentItem(index)
			break
		}
	}
	a.setFocusWithColor(a.tables)
	a.onDatabaseObjectSelected(objectType, objectName, func() { a.setFocusWithColor(a.results) })
}

func (a *App) loadCommandPaletteQuery(query string) {
	if strings.TrimSpace(query) == "" || !a.commandPaletteRequireConnection("Loading a recent query") {
		return
	}
	a.openSavedSQL(query)
}
