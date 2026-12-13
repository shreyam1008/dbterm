package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/appdirs"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/history"
)

const (
	pageQueryHistoryModal = "queryHistoryModal"
)

type queryLibraryItem struct {
	main      string
	secondary string
	sql       string
	open      func()
}

func (a *App) recordQueryHistory(query string) {
	connectionKey, ok := a.activeConnectionKey()
	if !ok {
		return
	}
	a.recordQueryHistoryForConnection(connectionKey, query)
}

func (a *App) recordQueryHistoryForConnection(connectionKey, query string) {
	if a == nil || a.historyMgr == nil || strings.TrimSpace(connectionKey) == "" {
		return
	}

	if err := a.historyMgr.Append(connectionKey, query); err != nil {
		fmt.Printf("⚠ Warning: failed to persist query history: %v\n", err)
	}
}

func (a *App) toggleFavoriteSQL() {
	key, ok := a.activeConnectionKey()
	if !ok || a.historyMgr == nil {
		a.ShowAlert("SQL favorites are unavailable. Check the connection and config directory.", "main")
		return
	}
	saved, err := a.historyMgr.ToggleFavorite(key, a.queryInput.GetText())
	if err != nil {
		a.ShowAlert("Could not update favorites:\n\n"+tview.Escape(err.Error()), "main")
		return
	}
	message := "Removed SQL favorite"
	if saved {
		message = "Saved draft locally · " + a.escapedActionShortcut(actionHistory) + " favorites"
	}
	a.flashStatus("[green]"+message+"[-]", a.currentResultRowCount(), 2*time.Second)
}

// A history or palette lookup must never replace another draft or run SQL.
func (a *App) openSavedSQL(query string) {
	a.showCommandPaletteWorkspace(a.queryInput)
	for i, tab := range a.notebook.tabs {
		if tab.editor.GetText() == query {
			a.notebook.current = i
			a.installQueryEditor(true)
			return
		}
	}
	if a.queryInput.GetTextLength() > 0 {
		a.runQueryTabAction("new")
		if a.queryInput.GetTextLength() > 0 {
			return
		}
	}
	a.hideSQLCompletions()
	a.queryInput.SetText(query, true)
	a.flashStatus("[green]Query loaded[-]", a.currentResultRowCount(), 1400*time.Millisecond)
}

func (a *App) showHistoryModal() {
	if a.historyMgr == nil {
		configLocation := "the OS-native dbterm config directory"
		if path, err := appdirs.ConfigDir(); err == nil {
			configLocation = path
		}
		a.ShowAlert(fmt.Sprintf("%s Query history is unavailable.\n\nCheck permissions for %s and restart dbterm.", iconWarn, configLocation), "main")
		return
	}

	connectionKey, ok := a.activeConnectionKey()
	if !ok {
		a.ShowAlert(fmt.Sprintf("%s No active connection.\n\nConnect to a database first, then press %s.", iconInfo, a.escapedActionShortcut(actionHistory)), "main")
		return
	}

	favorites, err := a.historyMgr.Favorites(connectionKey)
	items := historyItems(favorites)
	for i := range items {
		items[i].main = " ★" + items[i].main
		items[i].secondary = " Favorite · saved" + items[i].secondary
	}
	items = append(items, historyItems(a.historyMgr.Entries(connectionKey))...)
	title := fmt.Sprintf(" %s Query History (Newest First) ", iconQuery)
	if len(favorites) != 0 {
		title = " SQL Favorites & Query History "
	}
	if err != nil {
		title = " Query History · could not read favorites.json "
	}
	footer := " [yellow]Enter[-] Load query  │  [yellow]Esc[-] Close "
	// The old server keys lost database/user case and edge spaces. An old
	// bucket may contain SQL for multiple targets. Don't assign it to one of
	// them or let it appear in the palette as if its origin were known.
	if cfg := a.currentConnectionConfig(); cfg.Type == config.PostgreSQL || cfg.Type == config.MySQL {
		legacy := a.historyMgr.Entries(hashConnectionSignature(stableConnectionSignature(cfg)))
		if len(legacy) > 0 {
			items = append(items, queryLibraryItem{
				main:      " Browse earlier history",
				secondary: " Older versions grouped names ignoring case and outer spaces.",
				open: func() {
					a.showQueryLibraryListModal(pageQueryHistoryModal, " Earlier history · check database and user ", footer, historyItems(legacy))
				},
			})
			a.showQueryLibraryListModal(pageQueryHistoryModal, title,
				" [yellow]Enter[-] Open  │  [yellow]End[-] Earlier history  │  [yellow]Esc[-] Close ", items)
			return
		}
	}
	if len(items) == 0 {
		if err != nil {
			a.ShowAlert("Could not load favorites:\n\n"+tview.Escape(err.Error()), "main")
			return
		}
		a.ShowAlert(fmt.Sprintf("%s No query history yet for this connection.\n\nRun a query and press %s again.", iconInfo, a.escapedActionShortcut(actionHistory)), "main")
		return
	}
	a.showQueryLibraryListModal(pageQueryHistoryModal, title, footer, items)
}

func historyItems(entries []history.Entry) []queryLibraryItem {
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Timestamp.After(entries[j].Timestamp)
	})

	items := make([]queryLibraryItem, 0, len(entries))
	for _, entry := range entries {
		timestamp := "unknown time"
		if !entry.Timestamp.IsZero() {
			timestamp = entry.Timestamp.Local().Format("2006-01-02 15:04:05")
		}
		items = append(items, queryLibraryItem{
			main:      " " + truncateForDisplay(compactSQL(entry.SQL), 100),
			secondary: " " + timestamp,
			sql:       entry.SQL,
		})
	}

	return items
}

func (a *App) showQueryLibraryListModal(pageName, title, footerText string, items []queryLibraryItem) {
	list := tview.NewList().ShowSecondaryText(true)
	list.SetBorder(true).
		SetTitle(title).
		SetTitleColor(mauve).
		SetBorderColor(surface1)
	list.SetBackgroundColor(bg)
	list.SetMainTextColor(text)
	list.SetSecondaryTextColor(subtext0)
	list.SetSelectedBackgroundColor(surface0)
	list.SetSelectedTextColor(green)

	for _, item := range items {
		list.AddItem(tview.Escape(item.main), tview.Escape(item.secondary), 0, nil)
	}

	restoreFocus := func() {
		a.pages.RemovePage(pageName)
		a.restorePageFocus("main", nil)
	}

	list.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		if index < 0 || index >= len(items) {
			return
		}
		a.pages.RemovePage(pageName)
		if items[index].open != nil {
			items[index].open()
			return
		}
		a.openSavedSQL(items[index].sql)
	})

	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyBackspace || event.Key() == tcell.KeyBackspace2 {
			restoreFocus()
			return nil
		}
		return event
	})

	footer := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter).
		SetText(footerText)
	footer.SetBackgroundColor(crust)

	container := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(list, 0, 1, true).
		AddItem(footer, 1, 0, false)

	modalW, modalH := a.modalSize(68, 104, 12, 24)
	grid := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(container, 1, 1, 1, 1, 0, 0, true)

	a.pages.AddPage(pageName, grid, true, true)
	a.app.SetFocus(list)
}

// Drafts live only in this TUI session. Keep the exact database and user:
// PostgreSQL can distinguish names that differ only by case. A profile ID on
// its own is not sufficient when a server login can open multiple databases.
type queryDraftKey struct {
	engine                                                      config.DBType
	id, host, port, user, database, path, accountID, databaseID string
}

func draftKey(c *config.ConnectionConfig) queryDraftKey {
	return queryDraftKey{c.Type, c.ID, c.Host, c.Port, c.User, c.Database, c.FilePath, c.AccountID, c.DatabaseID}
}

func (a *App) saveQueryDraft() {
	if a.queryInput == nil {
		return
	}
	if a.activeConn != nil {
		key := draftKey(a.activeConn)
		if len(a.notebook.tabs) > 1 || a.queryInput.GetTextLength() > 0 {
			if a.queryDrafts == nil {
				a.queryDrafts = make(map[queryDraftKey]queryNotebook)
			}
			a.queryDrafts[key] = a.notebook
		} else {
			delete(a.queryDrafts, key)
		}
	}
	a.notebook = queryNotebook{}
	a.notebook.appendEditor(a.newQueryEditor())
	a.installQueryEditor(false)
}

func (a *App) restoreQueryDraft(cfg *config.ConnectionConfig) {
	key := draftKey(cfg)
	if saved, ok := a.queryDrafts[key]; ok {
		delete(a.queryDrafts, key)
		a.notebook = saved
		a.installQueryEditor(false)
	}
}

func (a *App) activeConnectionKey() (string, bool) {
	cfg := a.currentConnectionConfig()
	if cfg == nil {
		return "", false
	}
	if cfg.Type == config.PostgreSQL || cfg.Type == config.MySQL {
		return serverConnectionKey(cfg), true
	}
	return hashConnectionSignature(stableConnectionSignature(cfg)), true
}

// Quote the fields independently: a literal "|user=" in an identifier must
// not move the database/user boundary. Credentials and aliases can change.
func serverConnectionKey(cfg *config.ConnectionConfig) string {
	return hashConnectionSignature(fmt.Sprintf("v2|%s|%q|%q|%q|%q", cfg.Type,
		strings.ToLower(strings.TrimSpace(cfg.Host)), normalizedConnectionPort(cfg.Type, cfg.Port), cfg.Database, cfg.User))
}

// Keep established pins and widths for ordinary lower-case server logins.
// A spelling that v1 normalized or could not delimit gets its own preferences.
func (a *App) tablePreferenceKey() (string, bool) {
	cfg := a.currentConnectionConfig()
	if cfg == nil {
		return "", false
	}
	if (cfg.Type == config.PostgreSQL || cfg.Type == config.MySQL) &&
		(cfg.Database != strings.ToLower(strings.TrimSpace(cfg.Database)) ||
			cfg.User != strings.ToLower(strings.TrimSpace(cfg.User)) ||
			strings.Contains(cfg.Database+cfg.User+cfg.Host+cfg.Port, "|")) {
		return serverConnectionKey(cfg), true
	}
	return hashConnectionSignature(stableConnectionSignature(cfg)), true
}

func hashConnectionSignature(signature string) string {
	hash := sha256.Sum256([]byte(signature))
	return hex.EncodeToString(hash[:])
}

// This v1 format is also the persistent lock/ownership key for checkpoints.
// A change here can strand a live journal created by a previous release.
func stableConnectionSignature(cfg *config.ConnectionConfig) string {
	if cfg == nil {
		return ""
	}

	parts := []string{"v1", string(cfg.Type)}
	switch cfg.Type {
	case config.SQLite, config.DuckDB:
		path := strings.TrimSpace(cfg.FilePath)
		if path != "" {
			path = filepath.Clean(path)
		}
		parts = append(parts, "file="+path)
	case config.Turso:
		parts = append(parts,
			"host="+strings.ToLower(strings.TrimSpace(cfg.Host)),
			"database="+strings.ToLower(strings.TrimSpace(cfg.Database)),
			"user="+strings.ToLower(strings.TrimSpace(cfg.User)),
		)
	case config.CloudflareD1:
		parts = append(parts,
			"account_id="+strings.ToLower(strings.TrimSpace(cfg.AccountID)),
			"database_id="+strings.ToLower(strings.TrimSpace(cfg.DatabaseID)),
		)
	default:
		parts = append(parts,
			"host="+strings.ToLower(strings.TrimSpace(cfg.Host)),
			"port="+normalizedConnectionPort(cfg.Type, cfg.Port),
			"database="+strings.ToLower(strings.TrimSpace(cfg.Database)),
			"user="+strings.ToLower(strings.TrimSpace(cfg.User)),
		)
	}
	return strings.Join(parts, "|")
}

func normalizedConnectionPort(dbType config.DBType, port string) string {
	trimmedPort := strings.TrimSpace(port)
	if trimmedPort != "" {
		return trimmedPort
	}
	switch dbType {
	case config.MySQL:
		return "3306"
	case config.PostgreSQL:
		return "5432"
	default:
		return ""
	}
}

func compactSQL(query string) string {
	parts := strings.Fields(strings.TrimSpace(query))
	if len(parts) == 0 {
		return "(empty query)"
	}
	return strings.Join(parts, " ")
}
