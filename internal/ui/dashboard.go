package ui

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

// showDashboard displays the saved connections landing page
func (a *App) showDashboard() {
	a.showDashboardWithHealthChecks(false)
}

func (a *App) showDashboardWithHealthChecks(forceHealthChecks bool) {
	header := tview.NewTextView().
		SetDynamicColors(true).
		SetTextColor(text)
	header.SetBackgroundColor(mantle)
	header.SetBorderPadding(1, 0, 2, 2)

	connCount := len(a.store.Connections)
	connections := append([]config.ConnectionConfig(nil), a.store.Connections...)
	header.SetText(fmt.Sprintf("[#cba6f7::b]dbterm[-:-:-]  [#a6adc8]v%s[-]\n"+
		"Browse databases, run SQL, and inspect results.\n"+
		"[#a6adc8]PostgreSQL · MySQL/MariaDB · SQLite · Turso · Cloudflare D1[-]",
		tview.Escape(a.buildInfo.Version)))

	openNew := func() { a.showConnectionForm(nil) }

	// ── Connection List ──
	connList := tview.NewList().ShowSecondaryText(true)
	connList.SetBorder(true).
		SetBorderColor(surface1).
		SetTitleColor(mauve)
	connList.SetBackgroundColor(bg)
	connList.SetMainTextColor(text)
	connList.SetSecondaryTextColor(subtext0)
	connList.SetSelectedBackgroundColor(surface0)
	connList.SetSelectedTextColor(text)
	connList.SetHighlightFullLine(true)

	baseDetails := make([]string, connCount)
	if connCount > 0 {
		connList.SetTitle(fmt.Sprintf(" %s Saved Connections (%d) ", iconDashboard, connCount))

		healthStatusText := "[#6c7086]" + iconRefresh + " checking[-]"
		if !forceHealthChecks && a.settings != nil && a.settings.DashboardHealthChecks == "manual" {
			healthStatusText = "[#6c7086]press R to check[-]"
		}

		for i, conn := range connections {
			label := dashboardConnectionLabel(conn)
			detail := dashboardConnectionDetail(conn)
			baseDetails[i] = detail

			// Shortcut key: 1-9 for first 9, then 0 for 10th, then none
			var shortcut rune
			if i < 9 {
				shortcut = rune('1' + i)
			} else if i == 9 {
				shortcut = '0'
			}

			connList.AddItem(label, detail+"  │  "+healthStatusText, shortcut, nil)
		}
		a.runDashboardConnectionChecks(connList, connections, baseDetails, forceHealthChecks)
	} else {
		connList.SetTitle(" Quick Start · No saved connections ")
		connList.AddItem("New connection", "  Set up a server or cloud database", 'N', openNew)
		connList.AddItem("Connect a SQLite file", "  Open an existing database or create a local file", 'O', a.showSQLiteConnectionForm)
		connList.AddItem("Read the offline guide", "  Learn the keyboard shortcuts and try your first query", 'H', a.showHelp)
	}

	actions := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft).
		SetWrap(false)
	actions.SetBackgroundColor(crust)

	hasWorkspace := a.db != nil
	paletteShortcut := tview.Escape(a.commandPaletteShortcutHint())
	a.dashboardResize = func(width int) {
		actions.SetText(dashboardFooterText(connCount > 0, hasWorkspace, width, paletteShortcut))
	}
	screenW, _ := a.getScreenSize()
	a.dashboardResize(screenW)

	layout := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(header, 5, 0, false).
		AddItem(connList, 0, 1, true).
		AddItem(actions, 1, 0, false)

	backToWorkspace := func() bool {
		if a.db == nil {
			return false
		}
		a.pages.RemovePage("dashboard")
		a.pages.ShowPage("main")
		a.restorePageFocus("main", nil)
		return true
	}
	selectedProfile := func() (config.ConnectionConfig, bool) {
		row := connList.GetCurrentItem()
		if row < 0 || row >= len(connections) {
			return config.ConnectionConfig{}, false
		}
		index := a.store.ConnectionIndex(connections[row].ID)
		if index < 0 {
			a.showDashboard()
			a.ShowAlert("This saved connection was removed. The Dashboard has been refreshed.", "dashboard")
			return config.ConnectionConfig{}, false
		}
		return a.store.Connections[index], true
	}

	// ── Key Handling ──
	connList.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		scheduleSelectedConnection := func() {
			if connCount == 0 {
				a.ShowAlert(fmt.Sprintf("%s Save a connection first, then press Ctrl+B to schedule it.", iconInfo), "dashboard")
				return
			}
			connection, ok := selectedProfile()
			if !ok {
				return
			}
			a.showBackupCenter()
			if a.pages.HasPage(pageBackupCenter) {
				a.showBackupJobFormForConnection(nil, connection.ID)
			}
		}

		importSelectedConnection := func() {
			if connCount == 0 {
				a.ShowAlert(fmt.Sprintf("%s No saved connections to import into.\n\nPress N to create one.", iconInfo), "dashboard")
				return
			}

			cfg, ok := selectedProfile()
			if !ok {
				return
			}
			a.showImportModalForConnection(&cfg, "dashboard")
		}

		action, hasAction := a.resolveAction(event)
		if hasAction {
			switch action {
			case actionImportDump:
				importSelectedConnection()
				return nil
			case actionSettings:
				a.showSettings()
				return nil
			}
		}
		if binding, ok := normalizeEvent(event); ok && binding == "ctrl+b" {
			if _, remapped := a.resolveAction(event); remapped {
				return event
			}
			scheduleSelectedConnection()
			return nil
		}

		if event.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) == 0 {
			switch event.Rune() {
			case 'n', 'N':
				openNew()
				return nil
			case 'o', 'O':
				a.showSQLiteConnectionForm()
				return nil
			case 'a', 'A':
				if connCount == 0 {
					a.ShowAlert(fmt.Sprintf("%s Save a connection first, then press A to add another database from its server.", iconInfo), "dashboard")
					return nil
				}
				if conn, ok := selectedProfile(); ok {
					a.browseDatabasesForSavedConnection(conn)
				}
				return nil
			case 'e', 'E':
				if connCount > 0 {
					if conn, ok := selectedProfile(); ok {
						a.showConnectionForm(&conn)
					}
				} else {
					a.ShowAlert(fmt.Sprintf("%s No connections to edit.\n\nPress N to create one.", iconInfo), "dashboard")
				}
				return nil
			case 'd', 'D':
				if conn, ok := selectedProfile(); ok {
					a.confirmDelete(conn)
				}
				return nil
			case 'q', 'Q':
				a.cleanup()
				a.app.Stop()
				return nil
			case 'h', 'H':
				a.showHelp()
				return nil
			case 's', 'S':
				a.showServiceDashboard()
				return nil
			case 'w', 'W':
				if !backToWorkspace() {
					a.ShowAlert(fmt.Sprintf("%s No workspace open yet.\n\nConnect to a database first.", iconInfo), "dashboard")
				}
				return nil
			case 'b', 'B':
				a.showBackupCenter()
				return nil
			case 'r', 'R':
				store, err := config.LoadStore()
				if err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not reload saved connections:\n\n%s", iconWarn, tview.Escape(err.Error())), "dashboard")
					return nil
				}
				a.store = store
				a.pages.RemovePage("dashboard")
				a.showDashboardWithHealthChecks(true)
				return nil
			case 'g', 'G':
				a.showSettings()
				return nil
			case 'u', 'U':
				a.showUpdates()
				return nil
			case 'i', 'I':
				importSelectedConnection()
				return nil
			}
		}

		if event.Key() == tcell.KeyEnter && connCount > 0 {
			if conn, ok := selectedProfile(); ok {
				a.connectWithConfig(&conn)
			}
			return nil
		}

		if event.Key() == tcell.KeyEscape {
			backToWorkspace()
			return nil
		}

		return event
	})

	a.pages.AddAndSwitchToPage("dashboard", layout, true)
	a.app.SetFocus(connList)
}

// confirmDelete shows a confirmation modal before deleting
func (a *App) confirmDelete(conn config.ConnectionConfig) {
	backupWarning := ""
	if conn.ID != "" {
		if backupStore, err := a.ensureBackupStore(); err != nil {
			backupWarning = fmt.Sprintf("\n\n[yellow]Backup references could not be checked:[-] %s", tview.Escape(err.Error()))
		} else if jobs, err := backupStore.ListJobs(context.Background()); err != nil {
			backupWarning = fmt.Sprintf("\n\n[yellow]Backup references could not be checked:[-] %s", tview.Escape(err.Error()))
		} else {
			count := 0
			for _, job := range jobs {
				if job.ConnectionID == conn.ID {
					count++
				}
			}
			if count > 0 {
				backupWarning = fmt.Sprintf("\n\n[yellow]%d backup job(s) reference this connection.[-] They will remain in Backup Center but cannot run until edited or deleted.", count)
			}
		}
	}
	modal := tview.NewModal().
		SetText(fmt.Sprintf("%s Delete [yellow]\"%s\"[-] (%s)?%s\n\nThis cannot be undone.", iconWarn, tview.Escape(conn.Name), conn.TypeLabel(), backupWarning)).
		AddButtons([]string{"  Delete  ", "  Cancel  "}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			if buttonIndex == 0 {
				if err := a.store.Delete(conn.ID); err != nil {
					a.pages.RemovePage("confirmDelete")
					a.ShowAlert(fmt.Sprintf("Could not delete connection:\n\n%v", err), "dashboard")
					return
				}
			}
			a.pages.RemovePage("confirmDelete")
			a.pages.RemovePage("dashboard")
			a.showDashboard()
		})
	modal.SetBackgroundColor(bg).
		SetButtonBackgroundColor(surface1).
		SetButtonTextColor(green).
		SetTextColor(text)

	a.pages.AddPage("confirmDelete", modal, true, true)
}

// formatTimeAgo returns a human-readable relative time string
func formatTimeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		m := int(d.Minutes())
		if m == 1 {
			return "1 min ago"
		}
		return fmt.Sprintf("%d mins ago", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	case d < 7*24*time.Hour:
		days := int(d.Hours() / 24)
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%d days ago", days)
	default:
		return t.Format("Jan 02, 2006")
	}
}

func dashboardConnectionLabel(conn config.ConnectionConfig) string {
	statusIcon := "[#45475a]○[-]"
	activity := "[#6c7086]idle[-]"
	if conn.Active {
		statusIcon = "[green]●[-]"
		activity = "[green]ACTIVE[-]"
	}

	_, typeTag := connectionEngineLabels(conn.Type)
	return fmt.Sprintf(" %s  %s  %s %s  %s", statusIcon, typeTag, iconConnect, tview.Escape(conn.Name), activity)
}

func connectionEngineLabels(engine config.DBType) (label, tag string) {
	switch engine {
	case config.PostgreSQL:
		return "[#89b4fa]⬢ PostgreSQL[-]", "[#89b4fa]PG[-]"
	case config.MySQL:
		return "[#f9e2af]⬡ MySQL[-]", "[#f9e2af]MY[-]"
	case config.SQLite:
		return "[#a6e3a1]◆ SQLite[-]", "[#a6e3a1]SL[-]"
	case config.Turso:
		return "[#94e2d5]Turso[-]", "[#94e2d5]TU[-]"
	case config.CloudflareD1:
		return "[#fab387]Cloudflare D1[-]", "[#fab387]D1[-]"
	default:
		return "[#a6adc8]Database[-]", "[#a6adc8]DB[-]"
	}
}

func dashboardConnectionDetail(conn config.ConnectionConfig) string {
	var detail string
	switch conn.Type {
	case config.SQLite:
		detail = fmt.Sprintf("       Local file  ›  %s", tview.Escape(conn.FilePath))
	case config.Turso:
		detail = fmt.Sprintf("       Turso cloud  ›  %s", tview.Escape(conn.Host))
	case config.CloudflareD1:
		detail = fmt.Sprintf("       Cloudflare account %s  ›  database %s", tview.Escape(conn.AccountID), tview.Escape(conn.DatabaseID))
	default:
		if strings.TrimSpace(conn.Database) == "" {
			detail = fmt.Sprintf("       %s server  %s:%s  ›  [#89b4fa]choose database on connect[-]  │  user %s",
				conn.TypeLabel(), tview.Escape(conn.Host), tview.Escape(conn.Port), tview.Escape(conn.User))
		} else {
			detail = fmt.Sprintf("       %s server  %s:%s  ›  database %s [#89b4fa](default)[-]  │  user %s",
				conn.TypeLabel(), tview.Escape(conn.Host), tview.Escape(conn.Port), tview.Escape(conn.Database), tview.Escape(conn.User))
		}
	}

	if conn.LastUsed != "" {
		t, err := time.Parse(time.RFC3339, conn.LastUsed)
		if err == nil {
			detail += fmt.Sprintf("  │  %s", formatTimeAgo(t))
		}
	}
	return detail
}

type dashboardHealthCacheEntry struct {
	reachable bool
	checkedAt time.Time
}

var dashboardHealthCache = struct {
	sync.Mutex
	items map[[sha256.Size]byte]dashboardHealthCacheEntry
}{items: map[[sha256.Size]byte]dashboardHealthCacheEntry{}}

const dashboardHealthCacheTTL = 45 * time.Second

func dashboardHealthCacheKey(conn config.ConnectionConfig) [sha256.Size]byte {
	return sha256.Sum256([]byte(string(conn.Type) + "\x00" + conn.BuildConnString()))
}

func dashboardConnectionReachableCached(conn config.ConnectionConfig, timeout time.Duration, force bool) bool {
	key := dashboardHealthCacheKey(conn)
	now := time.Now()

	if !force {
		dashboardHealthCache.Lock()
		entry, ok := dashboardHealthCache.items[key]
		dashboardHealthCache.Unlock()
		if ok && now.Sub(entry.checkedAt) < dashboardHealthCacheTTL {
			return entry.reachable
		}
	}

	reachable := dashboardConnectionReachable(conn, timeout)
	dashboardHealthCache.Lock()
	dashboardHealthCache.items[key] = dashboardHealthCacheEntry{reachable: reachable, checkedAt: now}
	dashboardHealthCache.Unlock()
	return reachable
}

func (a *App) runDashboardConnectionChecks(connList *tview.List, conns []config.ConnectionConfig, baseDetails []string, force bool) {
	if len(conns) == 0 {
		return
	}

	if !force && a.settings != nil && a.settings.DashboardHealthChecks == "manual" {
		return
	}

	checkLimit := len(conns)
	if !force && len(conns) > 50 {
		_, screenH := a.getScreenSize()
		visibleRows := screenH - 10
		if visibleRows < 1 {
			visibleRows = 1
		}
		if visibleRows < checkLimit {
			checkLimit = visibleRows
		}
	}

	type checkResult struct {
		index     int
		reachable bool
	}

	go func() {
		const maxConcurrentChecks = 4
		workers := maxConcurrentChecks
		if checkLimit < workers {
			workers = checkLimit
		}

		jobs := make(chan int)
		results := make(chan checkResult, checkLimit)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					reachable := dashboardConnectionReachableCached(conns[idx], 3*time.Second, force)
					results <- checkResult{index: idx, reachable: reachable}
				}
			}()
		}

		go func() {
			for i := 0; i < checkLimit; i++ {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
			close(results)
		}()

		for res := range results {
			a.app.QueueUpdateDraw(func() {
				if res.index < 0 || res.index >= connList.GetItemCount() || res.index >= len(baseDetails) {
					return
				}

				status := "[red]○ offline[-]"
				if res.reachable {
					status = "[green]● online[-]"
				}

				main, _ := connList.GetItemText(res.index)
				connList.SetItemText(res.index, main, baseDetails[res.index]+"  │  "+status)
			})
		}
	}()
}

func dashboardConnectionReachable(conn config.ConnectionConfig, timeout time.Duration) bool {
	switch conn.Type {
	case config.SQLite:
		if conn.FilePath == "" {
			return false
		}
		if _, err := os.Stat(conn.FilePath); err != nil {
			return false
		}
		return true
	default:
		driver := conn.DriverName()
		dsn := conn.BuildConnString()
		if driver == "" || dsn == "" {
			return false
		}

		db, err := sql.Open(driver, dsn)
		if err != nil {
			return false
		}
		defer db.Close()

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return db.PingContext(ctx) == nil
	}
}

func dashboardFooterText(hasConnections, hasWorkspace bool, width int, paletteShortcut string) string {
	if paletteShortcut == "" {
		paletteShortcut = "Ctrl+P"
	}
	minimal := "  [yellow]N[-] New  │  [yellow]O[-] SQLite  │  [yellow]Q[-] Quit"
	if hasConnections {
		const more = "  │  [yellow]D[-] Delete  │  [yellow]I[-] Import  │  [yellow]Ctrl+B[-] Schedule  │  [yellow]S[-] Services  │  [yellow]U[-] Update"
		short := "  [yellow]Enter[-] Connect  │  [yellow]N[-] New  │  [yellow]O[-] SQLite  │  [green]B[-] Backups  │  [yellow]Q[-] Quit"
		if hasWorkspace {
			short = "  [yellow]Enter[-] Connect  │  [yellow]N[-] New  │  [yellow]O[-] SQLite  │  [yellow]W/Esc[-] Workspace"
			medium := fmt.Sprintf("%s  │  [blue]A[-] All DBs  │  [green]B[-] Backups  │  [yellow]%s[-] Palette", short, paletteShortcut)
			full := medium + "  │  [yellow]G[-] Settings  │  [yellow]Q[-] Quit"
			return footerTextThatFits(width, full+more, full, medium, short, minimal)
		}
		medium := short + "  │  [blue]A[-] All DBs  │  [teal]H[-] Guide"
		full := fmt.Sprintf("%s  │  [yellow]%s[-] Palette  │  [yellow]E[-] Edit  │  [yellow]R[-] Recheck", medium, paletteShortcut)
		return footerTextThatFits(width, full+more, full, medium, short, minimal)
	}

	if hasWorkspace {
		short := minimal + "  │  [yellow]W/Esc[-] Workspace"
		full := fmt.Sprintf("%s  │  [green]B[-] Backups  │  [yellow]%s[-] Palette", short, paletteShortcut)
		return footerTextThatFits(width, full, short, minimal)
	}
	short := "  [yellow]↑/↓[-] Choose  │  [yellow]Enter[-] Open  │  [green]B[-] Backups  │  [yellow]Q[-] Quit"
	full := fmt.Sprintf("%s  │  [yellow]%s[-] Palette  │  [yellow]S[-] Services  │  [yellow]G[-] Settings", short, paletteShortcut)
	return footerTextThatFits(width, full, short, minimal)
}
