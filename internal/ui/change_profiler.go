package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	appformat "github.com/shreyam1008/dbterm/internal/format"
)

const (
	pageChangeProfiler      = "changeProfiler"
	pageProfilerName        = "changeProfilerName"
	pageProfilerTableReview = "changeProfilerTableReview"
	pageProfilerReport      = "changeProfilerReport"
	pageProfilerDiffDetail  = "changeProfilerDiffDetail"
	pageProfilerCellDetail  = "changeProfilerCellDetail"
	profilerReportPageSize  = 200
)

func (a *App) ensureProfilerStore() error {
	if a.profilerStore != nil {
		return nil
	}
	store, err := profiler.OpenDefaultStore()
	if err != nil {
		return err
	}
	a.profilerStore = store
	return nil
}

func (a *App) showChangeProfiler() {
	if err := a.ensureProfilerStore(); err != nil {
		returnPage, _ := a.pages.GetFrontPage()
		a.ShowAlert(fmt.Sprintf("%s Change Profiler is unavailable:\n\n%s", iconWarn, tview.Escape(err.Error())), returnPage)
		return
	}
	if !a.pages.HasPage(pageChangeProfiler) {
		a.profilerReturnPage, _ = a.pages.GetFrontPage()
		a.profilerReturnFocus = a.app.GetFocus()
		if a.profilerReturnPage == "" {
			a.profilerReturnPage = "dashboard"
		}
	}
	anchors, err := a.profilerStore.ListAnchors(context.Background())
	if err != nil {
		a.ShowAlert(fmt.Sprintf("%s Could not load anchors:\n\n%v", iconWarn, err), a.profilerReturnPage)
		return
	}

	header := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	header.SetBackgroundColor(bg)
	active := 0
	for _, anchor := range anchors {
		if anchor.Status == profiler.StatusActive {
			active++
		}
	}
	header.SetText(fmt.Sprintf("\n[::b][#cba6f7]Change Profiler · Checkpoints[-][-]\n[#a6adc8]%d saved  │  %d active  │  [yellow]B[-] Compare backups", len(anchors), active))

	list := tview.NewList().ShowSecondaryText(true).SetSelectedFocusOnly(true)
	list.SetBorder(true).SetTitle(fmt.Sprintf(" Anchors (%d) ", len(anchors))).SetTitleColor(mauve).SetBorderColor(surface1)
	list.SetBackgroundColor(bg)
	list.SetMainTextColor(text).SetSecondaryTextColor(subtext0)
	list.SetSelectedBackgroundColor(surface0).SetSelectedTextColor(green)
	if len(anchors) == 0 {
		list.AddItem("  [::b][#f9e2af]No anchors yet[-][-]", "  Connect to a database and press N to capture a starting point.", 0, nil)
	} else {
		for _, anchor := range anchors {
			state := profilerStatusLabel(anchor.Status)
			counts := fmt.Sprintf("%s · +%d  ~%d  -%d  Δ%d", anchor.CaptureMode, anchor.Inserted, anchor.Updated, anchor.Deleted, anchor.SchemaChanges)
			list.AddItem(fmt.Sprintf("  %s  [::b]%s[-]", state, tview.Escape(anchor.Name)),
				fmt.Sprintf("  %s  │  %s  │  %s", tview.Escape(anchor.TargetLabel), anchor.StartedAt.Local().Format("02 Jan 15:04"), counts), 0, nil)
		}
	}
	selectedIndex := 0
	for index, anchor := range anchors {
		if anchor.ID == a.profilerSelectedAnchor {
			selectedIndex = index
			break
		}
	}

	detail := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true).SetWordWrap(true)
	detail.SetBorder(true).SetTitle(" Selected Anchor ").SetTitleColor(mauve).SetBorderColor(surface1).SetBackgroundColor(mantle)
	list.SetFocusFunc(func() {
		list.SetBorderColor(blue)
		detail.SetBorderColor(surface1)
	})
	detail.SetFocusFunc(func() {
		list.SetBorderColor(surface1)
		detail.SetBorderColor(blue)
	})
	updateDetail := func(index int) {
		detail.ScrollToBeginning()
		if index < 0 || index >= len(anchors) {
			detail.SetText(" [#89b4fa]N[-] starts a named anchor on the current database.\n [#a6adc8]Risky or keyless tables require explicit selection before capture.[-]\n\n [#89b4fa]B[-] compares two " + comparableEngines() + " backups without connecting or restoring.")
			return
		}
		anchor := anchors[index]
		timeLabel := "BASELINE"
		if anchor.CaptureMode == profiler.CaptureJournal {
			timeLabel = "STARTED "
		}
		writer := "Unknown — no database audit trail"
		activity, _ := a.profilerStore.ListActivity(context.Background(), anchor.ID, 3)
		activityLabel := "none recorded"
		if len(activity) > 0 {
			latest := activity[0]
			activityLabel = fmt.Sprintf("latest of %d recorded: %s, %d rows — evidence only", len(activity), latest.OccurredAt.Local().Format("15:04:05"), latest.RowsAffected)
		}
		detail.SetText(fmt.Sprintf(" [#89b4fa]NAME[-]        %s\n [#89b4fa]TARGET[-]      %s\n [#89b4fa]OBSERVED VIA[-] %s\n [#89b4fa]%s[-]    %s\n [#89b4fa]CONSISTENCY[-] %s\n [#89b4fa]CHANGES[-]     [green]+%d[-]  [yellow]~%d[-]  [red]-%d[-]  [#cba6f7]Δ%d[-]\n [#89b4fa]DBTERM WRITES[-] %s\n [#89b4fa]WRITER[-]      %s",
			tview.Escape(anchor.Name), tview.Escape(anchor.TargetLabel), tview.Escape(anchor.ConnectionLabel),
			timeLabel, anchor.StartedAt.Local().Format("Mon 02 Jan 2006, 15:04:05 MST"), tview.Escape(string(anchor.Consistency)),
			anchor.Inserted, anchor.Updated, anchor.Deleted, anchor.SchemaChanges, tview.Escape(activityLabel), writer))
		if anchor.CaptureMode == profiler.CaptureJournal {
			state := "stopped · committed changes only"
			if anchor.CleanupPending {
				state = "source journal retained · F stops/retries; D removes"
				if anchor.Status == profiler.StatusActive && anchor.Error == "" {
					state = "recording committed writes · F stops and builds diff; D discards"
				}
			}
			fmt.Fprintf(detail, "\n [#89b4fa]MODE[-]        journal · no full-table baseline\n [#89b4fa]CAPTURE[-]     %s", state)
		}
		if anchor.Error != "" {
			fmt.Fprintf(detail, "\n [yellow]ACTION[-]      %s", tview.Escape(anchor.Error))
		}
	}
	list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if index >= 0 && index < len(anchors) {
			a.profilerSelectedAnchor = anchors[index].ID
		}
		updateDetail(index)
	})
	if len(anchors) > 0 {
		list.SetCurrentItem(selectedIndex)
		a.profilerSelectedAnchor = anchors[selectedIndex].ID
	}
	updateDetail(selectedIndex)

	footer := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	screenW, _ := a.getScreenSize()
	footer.SetText(changeProfilerFooterText(screenW))

	closeCenter := func() {
		a.pages.RemovePage(pageChangeProfiler)
		returnPage, returnFocus := a.profilerReturnPage, a.profilerReturnFocus
		a.profilerReturnPage, a.profilerReturnFocus = "", nil
		if returnPage != "" && a.pages.HasPage(returnPage) {
			a.pages.ShowPage(returnPage).SendToFront(returnPage)
			a.restorePageFocus(returnPage, returnFocus)
			return
		}
		a.showDashboard()
	}
	selectedAnchor := func() (profiler.Anchor, bool) {
		index := list.GetCurrentItem()
		if index < 0 || index >= len(anchors) {
			a.ShowAlert(fmt.Sprintf("%s Create an anchor first (N).", iconInfo), pageChangeProfiler)
			return profiler.Anchor{}, false
		}
		return anchors[index], true
	}
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if index >= 0 && index < len(anchors) {
			a.showProfilerReport(anchors[index])
		}
	})
	handleNavigation := func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			closeCenter()
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			if list.HasFocus() {
				a.app.SetFocus(detail)
			} else {
				a.app.SetFocus(list)
			}
			return nil
		}
		return event
	}
	detail.SetInputCapture(handleNavigation)
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if handleNavigation(event) == nil {
			return nil
		}
		shortcut, ok := plainShortcutRune(event)
		if !ok {
			return event
		}
		switch shortcut {
		case 'b':
			a.showBackupComparison()
			return nil
		case 'n':
			for _, anchor := range anchors {
				if anchor.Status == profiler.StatusActive && anchor.CaptureMode == profiler.CaptureSnapshot && a.legacySQLiteCheckpoint(anchor) {
					if path, err := filepath.Abs(anchor.TargetLabel); err == nil && path == a.activeConn.FilePath {
						a.ShowAlert("Finish or delete the earlier snapshot before starting another:\n"+tview.Escape(anchor.Name), pageChangeProfiler)
						return nil
					}
				}
			}
			a.showProfilerNameForm("")
			return nil
		case 's':
			if anchor, ok := selectedAnchor(); ok {
				a.runProfilerScan(anchor, false)
			}
			return nil
		case 'f':
			if anchor, ok := selectedAnchor(); ok {
				a.runProfilerScan(anchor, true)
			}
			return nil
		case 'e':
			if anchor, ok := selectedAnchor(); ok {
				a.showProfilerNameForm(anchor.ID)
			}
			return nil
		case 'd':
			if anchor, ok := selectedAnchor(); ok {
				a.confirmDeleteProfilerAnchor(anchor)
			}
			return nil
		}
		return event
	})

	body := tview.NewFlex().AddItem(list, 0, 2, true).AddItem(detail, 0, 3, false)
	body.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if width < 100 {
			body.SetDirection(tview.FlexRow).ResizeItem(list, clamp(height/3, 4, 8), 0).ResizeItem(detail, 0, 1)
		} else {
			body.SetDirection(tview.FlexColumn).ResizeItem(list, 0, 2).ResizeItem(detail, 0, 3)
		}
		footer.SetText(changeProfilerFooterText(width))
		return x, y, width, height
	})
	container := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 4, 0, false).
		AddItem(body, 0, 1, true).
		AddItem(footer, 1, 0, false)
	a.pages.RemovePage(pageChangeProfiler)
	a.pages.AddPage(pageChangeProfiler, container, true, true)
	a.app.SetFocus(list)
}

func (a *App) showProfilerNameForm(anchorID string) {
	if anchorID == "" && a.db == nil {
		a.ShowAlert(fmt.Sprintf("%s Connect to a database before starting an anchor.", iconInfo), pageChangeProfiler)
		return
	}
	defaultName := "Anchor " + time.Now().Format("2006-01-02 15:04")
	if anchorID != "" {
		if anchor, err := a.profilerStore.GetAnchor(context.Background(), anchorID); err == nil {
			defaultName = anchor.Name
		}
	}
	form := tview.NewForm()
	form.SetBorder(true).SetTitle(" Name Anchor ").SetTitleColor(mauve).SetBorderColor(surface1)
	form.SetBackgroundColor(bg)
	form.SetFieldBackgroundColor(mantle).SetFieldTextColor(text).SetLabelColor(text)
	form.AddInputField("Name", defaultName, 48, nil, nil)
	cfg := a.currentConnectionConfig()
	canJournal := profiler.SupportsJournal(a.dbType) && (cfg == nil || !cfg.ReadOnly)
	if anchorID == "" {
		options := []string{"Snapshot comparison (full reads)"}
		if canJournal {
			options = []string{"Incremental journal (source objects)", "Snapshot comparison (full reads)"}
		}
		form.AddDropDown("Capture", options, 0, nil)
	}
	submitLabel := "Save"
	if anchorID == "" {
		submitLabel = "Next"
	}
	form.AddButton(submitLabel, func() {
		name := strings.TrimSpace(form.GetFormItemByLabel("Name").(*tview.InputField).GetText())
		if name == "" {
			a.ShowAlert(fmt.Sprintf("%s Anchor name is required.", iconWarn), pageProfilerName)
			return
		}
		if anchorID != "" {
			if err := a.profilerStore.RenameAnchor(context.Background(), anchorID, name); err != nil {
				a.ShowAlert(fmt.Sprintf("%s Could not rename anchor:\n\n%v", iconWarn, err), pageProfilerName)
				return
			}
			a.pages.RemovePage(pageProfilerName)
			a.showChangeProfiler()
			return
		}
		a.pages.RemovePage(pageProfilerName)
		mode := profiler.CaptureSnapshot
		if canJournal {
			index, _ := form.GetFormItemByLabel("Capture").(*tview.DropDown).GetCurrentOption()
			if index == 0 {
				mode = profiler.CaptureJournal
			}
		}
		a.runProfilerPreflight(name, mode)
	})
	form.AddButton("Cancel", func() { a.pages.RemovePage(pageProfilerName); a.showChangeProfiler() })
	form.SetCancelFunc(func() { a.pages.RemovePage(pageProfilerName); a.showChangeProfiler() })
	modalW, modalH := a.modalSize(62, 84, 12, 17)
	grid := tview.NewGrid().SetColumns(0, modalW, 0).SetRows(0, modalH, 0).AddItem(form, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage(pageProfilerName, grid, true, true)
	a.app.SetFocus(form)
}

func profilerJournalConsentText(engine config.DBType) string {
	message := "Start incremental checkpoint?\n\nCreates private tables/triggers to keep the first and latest row images per touched key. Start does not copy existing rows. F stops and saves the net diff; D discards the journal. Recording adds work to writes and uses database disk.\n\n"
	switch engine {
	case config.PostgreSQL:
		return message + "Keep this connection open. Schema locks block DDL, TRUNCATE and autovacuum/ANALYZE on tracked tables. Requires an immediately enforced unique identity. Repeatable-read/serializable writers may need retries at Start/Stop. Losing the connection guard prevents a complete report."
	case config.MySQL:
		return message + "Keep this connection open. Metadata locks block DDL/TRUNCATE. Requires InnoDB; cascading foreign-key writes are unsupported. Losing the connection guard prevents a complete report."
	default:
		return message + "Recording continues while dbterm is closed. Schema changes invalidate coverage. Requires supported stable keys and permission to install triggers."
	}
}

func (a *App) showProfilerJournalConsent(message string, start, cancel func()) {
	a.showBackupReview("profilerJournalConsent", "Start incremental checkpoint", tview.Escape(message), "Start journal", "Cancel", start, cancel)
}

func (a *App) runProfilerPreflight(name string, modes ...profiler.CaptureMode) {
	mode := profiler.CaptureSnapshot
	if len(modes) > 0 {
		mode = modes[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	const title = "Inspecting tables and stable row keys..."
	const cancelText = "Press Esc to cancel table inspection."
	token := a.showLoadingModal(title, withLoadingCancelOutcome(cancelText, cancel))
	db, engine := a.db, a.dbType
	localPath := ""
	if cfg := a.currentConnectionConfig(); cfg != nil && engine == "sqlite" {
		localPath = strings.TrimSpace(cfg.FilePath)
	}
	progress := a.profilerLoadingProgress(ctx, token, title, cancelText)
	go func() {
		defer cancel()
		plans, err := profiler.PreflightWithProgress(ctx, db, engine, progress)
		var sourceBytes int64
		if err == nil && localPath != "" {
			if info, statErr := os.Stat(localPath); statErr == nil {
				sourceBytes = info.Size()
				if sourceBytes >= 100<<20 && mode != profiler.CaptureJournal {
					for index := range plans {
						if plans[index].EstimatedBytes == 0 {
							plans[index].Risks = append(plans[index].Risks, profiler.RiskLargeDB)
							plans[index].Included = false
						}
					}
				}
			}
		}
		if err == nil && mode == profiler.CaptureJournal {
			for index := range plans {
				plans[index].Included = plans[index].KeyKind != profiler.KeyFullRow && len(plans[index].KeyColumns) > 0
			}
		}
		a.queueUpdateDraw(func() {
			if !a.finishLoadingModal(token) {
				return
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.showChangeProfiler()
					return
				}
				a.ShowAlert(fmt.Sprintf("%s Could not inspect tables:\n\n%v", iconWarn, err), pageChangeProfiler)
				return
			}
			a.showProfilerTableReview(name, plans, sourceBytes, mode)
		})
	}()
}

func (a *App) showProfilerTableReview(name string, plans []profiler.TablePlan, sourceBytes int64, modes ...profiler.CaptureMode) {
	mode := profiler.CaptureSnapshot
	if len(modes) > 0 {
		mode = modes[0]
	}
	summary := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	summary.SetBackgroundColor(mantle)
	list := tview.NewList().ShowSecondaryText(true)
	list.SetBorder(true).SetTitle(" Tables to Track ").SetTitleColor(mauve).SetBorderColor(surface1)
	list.SetBackgroundColor(bg)
	list.SetMainTextColor(text).SetSecondaryTextColor(subtext0)
	list.SetSelectedBackgroundColor(surface0).SetSelectedTextColor(green)
	refresh := func() {
		list.Clear()
		selected, risky, unknown := 0, 0, 0
		var estimatedRows, estimatedBytes int64
		for _, plan := range plans {
			mark := "[#6c7086]○[-]"
			if plan.Included {
				mark = "[green]●[-]"
				selected++
				estimatedRows += plan.EstimatedRows
				estimatedBytes += plan.EstimatedBytes
				if plan.EstimatedRows == 0 && plan.EstimatedBytes == 0 {
					unknown++
				}
			}
			key := string(plan.KeyKind)
			risk := "ready"
			if len(plan.Risks) > 0 {
				risky++
				parts := make([]string, len(plan.Risks))
				for index := range plan.Risks {
					parts[index] = string(plan.Risks[index])
				}
				risk = "review: " + strings.Join(parts, "; ")
			}
			list.AddItem(fmt.Sprintf("  %s  %s", mark, tview.Escape(plan.Name)), fmt.Sprintf("  key: %s  │  %s", key, risk), 0, nil)
		}
		estimate := "size estimate unavailable"
		if estimatedRows > 0 || estimatedBytes > 0 {
			parts := []string{}
			if estimatedRows > 0 {
				parts = append(parts, fmt.Sprintf("~%d rows", estimatedRows))
			}
			if estimatedBytes > 0 {
				parts = append(parts, "~"+appformat.FormatBytes(uint64(estimatedBytes))+" source data")
			}
			estimate = strings.Join(parts, " · ")
			if unknown > 0 {
				estimate += fmt.Sprintf(" · %d selected table(s) unknown", unknown)
			}
		}
		if sourceBytes > 0 && estimatedBytes == 0 {
			estimate = appformat.FormatBytes(uint64(sourceBytes)) + " database file · selected-table size unknown"
		}
		summary.SetText(fmt.Sprintf(" [::b]%d/%d tables selected[-] · %s · %d risky table(s)\n [#a6adc8]Exact before-values are stored locally with per-row adaptive compression.[-]", selected, len(plans), estimate, risky))
		if mode == profiler.CaptureJournal {
			summary.SetText(fmt.Sprintf(" [::b]%d/%d tables · INCREMENTAL JOURNAL[-]\n [#a6adc8]No row copy at Start. Captures committed writes in source objects; F stops and shows the net diff.[-]", selected, len(plans)))
		}
	}
	refresh()
	modalW, modalH := a.modalSize(76, 118, 16, 34)
	footer := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	footer.SetText(profilerTableReviewFooterText(modalW))
	start := func() {
		selected := 0
		for _, plan := range plans {
			if plan.Included {
				selected++
			}
		}
		if selected == 0 {
			a.ShowAlert(fmt.Sprintf("%s Select at least one table.", iconWarn), pageProfilerTableReview)
			return
		}
		a.pages.RemovePage(pageProfilerTableReview)
		if mode == profiler.CaptureJournal {
			if cfg := a.currentConnectionConfig(); cfg != nil && cfg.ReadOnly {
				a.ShowAlert("Incremental capture needs permission to create journal objects. Use snapshot comparison for a read-only connection.", pageChangeProfiler)
				return
			}
			message := profilerJournalConsentText(a.dbType)
			a.showProfilerJournalConsent(message,
				func() { a.runProfilerStart(name, plans, mode) },
				func() { a.showProfilerTableReview(name, plans, sourceBytes, mode) })
			return
		}
		a.runProfilerStart(name, plans, mode)
	}
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerTableReview)
			a.showChangeProfiler()
			return nil
		}
		if matchesPlainShortcut(event, ' ') {
			index := list.GetCurrentItem()
			if index >= 0 && index < len(plans) {
				plans[index].Included = !plans[index].Included
				refresh()
				list.SetCurrentItem(index)
			}
			return nil
		}
		if matchesPlainShortcut(event, 'a') {
			includeAll := false
			for _, plan := range plans {
				if !plan.Included {
					includeAll = true
					break
				}
			}
			for index := range plans {
				plans[index].Included = includeAll
			}
			refresh()
			return nil
		}
		if event.Key() == tcell.KeyEnter {
			start()
			return nil
		}
		return event
	})
	container := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(summary, 3, 0, false).AddItem(list, 0, 1, true).AddItem(footer, 1, 0, false)
	grid := tview.NewGrid().SetColumns(0, modalW, 0).SetRows(0, modalH, 0).AddItem(container, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage(pageProfilerTableReview, grid, true, true)
	a.app.SetFocus(list)
}

func (a *App) checkpointTarget() profiler.Target {
	cfg := a.currentConnectionConfig()
	if cfg == nil {
		return profiler.Target{}
	}
	target := profiler.Target{ConnectionKey: hashConnectionSignature(stableConnectionSignature(cfg))}
	if cfg.Type == config.PostgreSQL || cfg.Type == config.MySQL {
		target.ExactKey = serverConnectionKey(cfg)
		target.Database = cfg.Database
	}
	return target
}

func (a *App) onCheckpointTarget(anchor profiler.Anchor) bool {
	return a.db != nil && a.checkpointTarget().Matches(anchor)
}

func (a *App) legacySQLiteCheckpoint(anchor profiler.Anchor) bool {
	if a.db == nil || a.activeConn == nil || a.activeConn.Type != config.SQLite || !filepath.IsAbs(a.activeConn.FilePath) ||
		anchor.Engine != config.SQLite || anchor.ExactKey != "" || anchor.TargetLabel == "" ||
		filepath.IsAbs(anchor.TargetLabel) || strings.HasPrefix(anchor.TargetLabel, "file:") {
		return false
	}
	legacy := config.ConnectionConfig{Type: config.SQLite, FilePath: anchor.TargetLabel}
	return anchor.ConnectionKey == hashConnectionSignature(stableConnectionSignature(&legacy))
}

func (a *App) confirmCheckpointPath(anchor profiler.Anchor, resume func(profiler.Anchor)) {
	db, path, key := a.db, a.activeConn.FilePath, a.checkpointTarget().ConnectionKey
	message := fmt.Sprintf("Link the old checkpoint to this file?\n\nSaved: %s\nOpen: %s\n\nChoose only the original database, not a copy.",
		tview.Escape(anchor.TargetLabel), tview.Escape(path))
	modal := tview.NewModal().SetText(message).AddButtons([]string{"Cancel", "Link file"})
	modal.SetBackgroundColor(bg).SetTextColor(text).SetButtonBackgroundColor(surface1).SetButtonTextColor(green)
	modal.SetDoneFunc(func(index int, _ string) {
		a.pages.RemovePage("profilerPath")
		if index != 1 || a.db != db {
			a.showChangeProfiler()
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		token := a.showLoadingModal("Checking checkpoint ownership...", withLoadingCancelOutcome("Esc to cancel", cancel))
		go func() {
			defer cancel()
			bound, err := a.profilerStore.BindSQLitePath(ctx, db, anchor, path, key)
			a.queueUpdateDraw(func() {
				if !a.finishLoadingModal(token) {
					return
				}
				// The list's callbacks captured the pre-link identity. Replace
				// them even if the next operation fails or the user cancels it.
				a.showChangeProfiler()
				if err != nil {
					a.ShowAlert("Could not link this checkpoint:\n\n"+tview.Escape(err.Error()), pageChangeProfiler)
					return
				}
				resume(bound)
			})
		}()
	})
	a.pages.AddPage("profilerPath", modal, true, true)
	a.app.SetFocus(modal)
}

func (a *App) runProfilerStart(name string, plans []profiler.TablePlan, modes ...profiler.CaptureMode) {
	mode := profiler.CaptureSnapshot
	if len(modes) > 0 {
		mode = modes[0]
	}
	if cfg := a.currentConnectionConfig(); mode == profiler.CaptureJournal && cfg != nil && cfg.ReadOnly {
		a.ShowAlert("Read-only connections support snapshot comparison only.", pageChangeProfiler)
		return
	}
	target := a.checkpointTarget()
	if target.ConnectionKey == "" || a.db == nil {
		a.ShowAlert(fmt.Sprintf("%s The active database connection is unavailable.", iconWarn), pageChangeProfiler)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	title := "Capturing compact anchor baseline..."
	cancelText := "Press Esc to cancel; partial baseline data will be removed."
	if mode == profiler.CaptureJournal {
		title = "Arming incremental checkpoint..."
		cancelText = "Press Esc to cancel; source journal cleanup will be attempted."
	}
	token := a.showLoadingModal(title, withLoadingCancelOutcome(cancelText, cancel))
	db, engine := a.db, a.dbType
	request := profiler.StartRequest{Name: name, ConnectionKey: target.ConnectionKey, ExactKey: target.ExactKey, ConnectionLabel: a.profilerConnectionLabel(),
		TargetLabel: a.profilerTargetLabel(), Engine: engine, Tables: plans, Mode: mode, AllowSourceObjects: mode == profiler.CaptureJournal}
	progress := a.profilerLoadingProgress(ctx, token, title, cancelText)
	go func() {
		defer cancel()
		anchor, err := a.profilerStore.Start(ctx, db, request, progress)
		a.queueUpdateDraw(func() {
			if !a.finishLoadingModal(token) {
				return
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.showChangeProfiler()
					return
				}
				a.ShowAlert(fmt.Sprintf("%s Could not start anchor:\n\n%v", iconWarn, err), pageChangeProfiler)
				return
			}
			a.profilerSelectedAnchor = anchor.ID
			a.showChangeProfiler()
		})
	}()
}

func (a *App) runProfilerScan(anchor profiler.Anchor, finish bool) {
	if anchor.CaptureMode == profiler.CaptureJournal && !finish {
		a.ShowAlert("This checkpoint records changes continuously. Press F to stop capture and build the final diff from its journal.", pageChangeProfiler)
		return
	}
	if anchor.Status != profiler.StatusActive && !(anchor.CaptureMode == profiler.CaptureJournal && anchor.CleanupPending) {
		a.ShowAlert(fmt.Sprintf("%s Only an active anchor can be scanned or finished.", iconInfo), pageChangeProfiler)
		return
	}
	if !a.onCheckpointTarget(anchor) {
		if a.legacySQLiteCheckpoint(anchor) {
			a.confirmCheckpointPath(anchor, func(bound profiler.Anchor) { a.runProfilerScan(bound, finish) })
			return
		}
		a.ShowAlert(fmt.Sprintf("%s Connect to the anchor's original database before scanning it.\n\nExpected: %s", iconWarn, tview.Escape(anchor.TargetLabel)), pageChangeProfiler)
		return
	}
	verb := "Scanning changes"
	if finish {
		verb = "Finishing anchor"
		if anchor.CaptureMode == profiler.CaptureJournal {
			verb = "Stopping checkpoint"
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	title := verb + "..."
	const cancelText = "Press Esc to cancel; the last successful report will remain intact."
	token := a.showLoadingModal(title, withLoadingCancelOutcome(cancelText, cancel))
	db := a.db
	progress := a.profilerLoadingProgress(ctx, token, title, cancelText)
	go func() {
		defer cancel()
		updated, err := a.profilerStore.Scan(ctx, db, anchor.ID, finish, progress)
		a.queueUpdateDraw(func() {
			if !a.finishLoadingModal(token) {
				return
			}
			if err != nil {
				a.showChangeProfiler()
				if !errors.Is(err, context.Canceled) {
					a.ShowAlert(fmt.Sprintf("%s Checkpoint operation needs attention:\n\n%s", iconWarn, tview.Escape(err.Error())), pageChangeProfiler)
				}
				return
			}
			a.profilerSelectedAnchor = updated.ID
			a.showProfilerReport(updated)
		})
	}()
}

func (a *App) activateProfilerReport(anchor profiler.Anchor, summaries []profiler.TableSummary) {
	if !a.onCheckpointTarget(anchor) {
		return
	}
	a.profilerAnchorID = anchor.ID
	a.profilerTableChanges = make(map[string]profiler.TableSummary, len(summaries))
	for _, summary := range summaries {
		a.profilerTableChanges[summary.Name] = summary
	}
	a.refreshTableSidebarState()
	if a.tableResultsActive && a.activeTable != "" {
		a.applyProfilerHighlightsToResults(a.activeTable)
	}
}

func (a *App) confirmDeleteProfilerAnchor(anchor profiler.Anchor) {
	if anchor.CleanupPending && a.legacySQLiteCheckpoint(anchor) {
		a.confirmCheckpointPath(anchor, a.confirmDeleteProfilerAnchor)
		return
	}
	message := fmt.Sprintf("Delete local anchor %q?\n\nIts baseline and saved diff report will be permanently removed. The tracked database is not changed.", tview.Escape(anchor.Name))
	if anchor.CleanupPending {
		message = fmt.Sprintf("Remove checkpoint %q?\n\nStops and discards its source journal tables/triggers, then deletes the local report. Application tables and their data are preserved. Connect to the original database first.", tview.Escape(anchor.Name))
	}
	modal := tview.NewModal().SetText(message).
		AddButtons([]string{"Delete", "Cancel"})
	modal.SetBackgroundColor(bg).SetTextColor(text).SetButtonBackgroundColor(surface1).SetButtonTextColor(green)
	modal.SetDoneFunc(func(index int, _ string) {
		a.pages.RemovePage("profilerDelete")
		if index != 0 {
			a.showChangeProfiler()
			return
		}
		if anchor.CleanupPending {
			if !a.onCheckpointTarget(anchor) {
				a.ShowAlert("Connect to this checkpoint's original database to remove its source journal. Its local recovery metadata has been preserved.", pageChangeProfiler)
				return
			}
			ctx, cancel := context.WithCancel(context.Background())
			token := a.showLoadingModal("Removing checkpoint journal...", withLoadingCancelOutcome("Press Esc to cancel; recovery metadata is retained until cleanup succeeds.", cancel))
			db := a.db
			go func() {
				defer cancel()
				err := a.profilerStore.RemoveJournal(ctx, db, anchor.ID)
				if err == nil {
					err = a.profilerStore.DeleteAnchor(ctx, anchor.ID)
				}
				a.queueUpdateDraw(func() {
					if !a.finishLoadingModal(token) {
						return
					}
					if err != nil {
						a.showChangeProfiler()
						a.ShowAlert("Checkpoint cleanup needs attention:\n\n"+tview.Escape(err.Error()), pageChangeProfiler)
						return
					}
					a.profilerSelectedAnchor = ""
					if a.profilerAnchorID == anchor.ID {
						a.profilerAnchorID = ""
						a.profilerTableChanges = nil
						a.refreshTableSidebarState()
					}
					a.showChangeProfiler()
				})
			}()
			return
		}
		if err := a.profilerStore.DeleteAnchor(context.Background(), anchor.ID); err != nil {
			a.ShowAlert(fmt.Sprintf("%s Could not delete anchor:\n\n%v", iconWarn, err), pageChangeProfiler)
			return
		}
		if a.profilerAnchorID == anchor.ID {
			a.profilerAnchorID = ""
			a.profilerTableChanges = nil
			a.refreshTableSidebarState()
		}
		a.profilerSelectedAnchor = ""
		a.showChangeProfiler()
	})
	a.pages.AddPage("profilerDelete", modal, true, true)
	a.app.SetFocus(modal)
}

func (a *App) showProfilerReport(anchor profiler.Anchor) {
	anchor, summaries, err := a.profilerStore.ReportOverview(context.Background(), anchor.ID)
	if err != nil {
		a.ShowAlert(fmt.Sprintf("%s Could not load report:\n\n%v", iconWarn, err), pageChangeProfiler)
		return
	}
	a.activateProfilerReport(anchor, summaries)
	list := tview.NewList().ShowSecondaryText(true)
	list.SetBorder(true).SetTitle(" Changed Tables ").SetTitleColor(mauve).SetBorderColor(surface1)
	list.SetBackgroundColor(bg)
	list.SetMainTextColor(text).SetSecondaryTextColor(subtext0)
	list.SetSelectedBackgroundColor(surface0).SetSelectedTextColor(green)
	grid := tview.NewTable().SetBorders(false).SetSelectable(true, false).SetFixed(1, 0).SetSeparator(tview.Borders.Vertical)
	grid.SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(crust))
	grid.SetBorder(true).SetTitle(" Row and Cell Changes ").SetTitleColor(mauve).SetBorderColor(surface1)
	footer := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	filter := tview.NewInputField().SetLabel(" Find table: ").SetFieldWidth(0)
	filter.SetLabelColor(blue).SetFieldBackgroundColor(surface0).SetFieldTextColor(text)
	hints := tview.NewPages().AddPage("keys", footer, true, true).AddPage("filter", filter, true, false)
	schema := tview.NewTextView().SetWrap(false).SetTextColor(mauve)
	schema.SetBackgroundColor(mantle)
	screenW, _ := a.getScreenSize()
	heading := tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetTextAlign(tview.AlignCenter)
	totals := fmt.Sprintf("[green]+%d[-]  [yellow]~%d[-]  [red]-%d[-]  [#cba6f7]Δ%d[-]",
		anchor.Inserted, anchor.Updated, anchor.Deleted, anchor.SchemaChanges)
	setLabels := func(width int) {
		name := profilerReportName(anchor.Name, width-tview.TaggedStringWidth(totals)-3)
		if name != "" {
			name = "   " + tview.Escape(name)
		}
		heading.SetText(footerTextThatFits(width, totals+name, totals))
		footer.SetText(profilerReportFooterText(width))
	}
	setLabels(screenW)
	body := tview.NewFlex().AddItem(list, 0, 2, true).AddItem(grid, 0, 5, false)
	container := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(heading, 1, 0, false).
		AddItem(body, 0, 1, true).
		AddItem(schema, 0, 0, false).
		AddItem(hints, 1, 0, false)
	list.SetFocusFunc(func() { list.SetBorderColor(blue); grid.SetBorderColor(surface1) })
	grid.SetFocusFunc(func() { grid.SetBorderColor(blue); list.SetBorderColor(surface1) })
	var visible []profiler.TableSummary
	var diffRows []profiler.ReportRow
	var kind profiler.DiffKind
	type position struct{ offset, row, scroll int }
	positions := map[string]position{}
	selectedTable, offset, hasMore := 0, 0, false
	var explanation string
	render := func() {
		grid.Clear()
		change, keyWidth := "CHANGE", 26
		if screenW < 62 {
			change, keyWidth = "±", max(6, screenW/4)
		}
		for col, title := range []string{change, "KEY", "BEFORE → AFTER"} {
			grid.SetCell(0, col, tview.NewTableCell(title).SetTextColor(peach).SetSelectable(false).SetBackgroundColor(mantle))
		}
		for rowIndex, row := range diffRows {
			color, background, label := profilerDiffStyle(row.Kind)
			if screenW < 62 {
				label = label[:1]
			}
			keys := row.DisplayKeys(visible[selectedTable])
			key := row.Fingerprint()
			if row.Key != "" && len(keys) > 0 {
				key = profilerReportKey(row.DiffRow, keys)
			}
			var preview string
			if row.Deferred {
				preview = "Enter for full row"
				if len(row.ChangedColumns) > 0 {
					preview = resultValuePreview(strings.Join(row.ChangedColumns, ", "), 36) + " · " + preview
				}
			} else {
				preview = profilerDiffPreview(row.DiffRow, keys)
			}
			for col, value := range []string{label, key, preview} {
				cell := tview.NewTableCell(tview.Escape(value)).SetTextColor(color).SetBackgroundColor(background)
				cell.SetMaxWidth([]int{10, keyWidth, 120}[col])
				if col == 2 {
					cell.SetExpansion(1)
				}
				grid.SetCell(rowIndex+1, col, cell)
			}
		}
	}
	loadPage := func(target int, edge *profiler.ReportRow, back bool) bool {
		var rows []profiler.ReportRow
		var total int64
		var pageErr error
		if len(visible) > 0 {
			summary := visible[selectedTable]
			total = profilerKindCount(summary, kind)
			if total > 0 {
				rows, pageErr = a.profilerStore.ReportPage(context.Background(), anchor, summary.Name, kind, target, profilerReportPageSize, edge, back)
				want := total - int64(target)
				if want > profilerReportPageSize {
					want = profilerReportPageSize
				}
				if pageErr == nil && int64(len(rows)) != want {
					pageErr = fmt.Errorf("report changed; reopen it from Change Profiler")
				}
			}
		}
		// A failed page turn must leave the selection, scroll and both
		// cursor boundaries intact. A table switch must clear the old data.
		if pageErr != nil && edge != nil {
			a.ShowAlert(tview.Escape("Could not load changes: "+pageErr.Error()), pageProfilerReport)
			return false
		}
		offset = target
		diffRows, hasMore, explanation = nil, false, ""
		grid.Clear().SetOffset(0, 0)
		grid.Select(1, 0)
		grid.SetTitle(" Row Changes ")
		container.ResizeItem(schema, 0, 0)
		if len(visible) == 0 {
			grid.SetCell(0, 0, tview.NewTableCell("No matching changes").SetTextColor(subtext0).SetSelectable(false))
			return false
		}
		summary := visible[selectedTable]
		if summary.SchemaChanged {
			explanation = nonEmptyOr(summary.SchemaDetails, "Table structure changed")
			schema.SetText(" Δ  S schema · " + visibleResultText(explanation, false)).ScrollToBeginning()
			container.ResizeItem(schema, 1, 0)
		}
		if total == 0 {
			grid.SetCell(0, 0, tview.NewTableCell("Schema only · S details").SetTextColor(mauve).SetSelectable(false))
			return false
		}
		if pageErr != nil {
			grid.SetCell(0, 0, tview.NewTableCell(tview.Escape("Could not load changes: "+pageErr.Error())).SetTextColor(red).SetSelectable(false))
			return false
		}
		diffRows, hasMore = rows, int64(offset+len(rows)) < total && len(rows) == profilerReportPageSize
		title := "Row Changes"
		if kind != "" {
			title = string(kind)
		}
		grid.SetTitle(fmt.Sprintf(" %s · %d–%d of %d ", title, offset+1, offset+len(rows), total))
		render()
		return true
	}
	var rebuilding bool
	remember := func() {
		if len(visible) == 0 || len(diffRows) == 0 {
			return
		}
		row, _ := grid.GetSelection()
		scroll, _ := grid.GetOffset()
		positions[visible[selectedTable].Name] = position{offset, row, scroll}
	}
	restore := func() {
		var pos position
		if len(visible) > 0 {
			pos = positions[visible[selectedTable].Name]
		}
		loadPage(pos.offset, nil, false)
		if pos.row > 0 && pos.row <= len(diffRows) {
			grid.Select(pos.row, 0).SetOffset(pos.scroll, 0)
		}
	}
	refresh := func(filterOnly bool) {
		rebuilding = true
		prev := ""
		if len(visible) > 0 {
			prev = visible[selectedTable].Name
		}
		list.Clear()
		visible = visible[:0]
		selectedTable = 0
		search := strings.ToLower(filter.GetText())
		for _, summary := range summaries {
			if !strings.Contains(strings.ToLower(summary.Name), search) || (kind != "" && profilerKindCount(summary, kind) == 0) {
				continue
			}
			if summary.Name == prev {
				selectedTable = len(visible)
			}
			visible = append(visible, summary)
			list.AddItem(fmt.Sprintf("  %s  %s", profilerTableMarker(summary), tview.Escape(visibleResultText(summary.Name, false))),
				fmt.Sprintf("  [green]+%d[-]  [yellow]~%d[-]  [red]-%d[-]", summary.Inserted, summary.Updated, summary.Deleted), 0, nil)
		}
		title := fmt.Sprintf(" Changed Tables · %d ", len(visible))
		if search != "" || kind != "" {
			title = fmt.Sprintf(" %d/%d · %s ", len(visible), len(summaries), nonEmptyOr(string(kind), "all"))
			if search != "" {
				title += " /" + tview.Escape(visibleResultText(filter.GetText(), false)) + " "
			}
		}
		list.SetTitle(title)
		if len(visible) == 0 {
			if len(summaries) == 0 {
				list.AddItem("  [green]No changes[-]", "  No recorded differences.", 0, nil)
			} else {
				list.AddItem("  No matching tables", "  A clears filters", 0, nil)
			}
		}
		list.SetCurrentItem(selectedTable)
		rebuilding = false
		if filterOnly && len(diffRows) > 0 && len(visible) > 0 && visible[selectedTable].Name == prev {
			return
		}
		restore()
	}
	filter.SetChangedFunc(func(string) {
		if !rebuilding {
			remember()
			refresh(true)
		}
	})
	filter.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			filter.SetText("")
		}
		hints.SwitchToPage("keys")
		a.app.SetFocus(list)
	})
	list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if rebuilding || index < 0 || index >= len(visible) || selectedTable == index {
			return
		}
		remember()
		selectedTable = index
		restore()
	})
	grid.SetSelectedFunc(func(row, _ int) {
		if row > 0 && row-1 < len(diffRows) {
			detail, err := a.profilerStore.ReportDetail(context.Background(), anchor, diffRows[row-1], kind, offset+row-1)
			if err != nil {
				a.ShowAlert(tview.Escape(err.Error()), pageProfilerReport)
				return
			}
			a.showProfilerDiffDetail(detail)
		}
	})
	handleReportKey := func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerReport)
			a.showChangeProfiler()
			return nil
		}
		if matchesPlainShortcut(event, '/') {
			hints.SwitchToPage("filter")
			a.app.SetFocus(filter)
			return nil
		}
		if matchesPlainShortcut(event, 'a') {
			kind = ""
			clear(positions)
			rebuilding = true
			filter.SetText("")
			refresh(false)
			return nil
		}
		if matchesPlainShortcut(event, 'f') {
			clear(positions)
			for {
				switch kind {
				case "":
					kind = profiler.DiffUpdated
				case profiler.DiffUpdated:
					kind = profiler.DiffInserted
				case profiler.DiffInserted:
					kind = profiler.DiffDeleted
				default:
					kind = ""
				}
				if kind == "" || slices.ContainsFunc(summaries, func(s profiler.TableSummary) bool {
					return profilerKindCount(s, kind) > 0 && strings.Contains(strings.ToLower(s.Name), strings.ToLower(filter.GetText()))
				}) {
					break
				}
			}
			refresh(false)
			return nil
		}
		if explanation != "" && (matchesPlainShortcut(event, 's') || event.Key() == tcell.KeyEnter && len(diffRows) == 0) {
			a.showProfilerCellDetail(explanation, false, a.app.GetFocus())
			return nil
		}
		if event.Key() == tcell.KeyTab || event.Key() == tcell.KeyBacktab {
			if a.app.GetFocus() == grid {
				a.app.SetFocus(list)
			} else {
				a.app.SetFocus(grid)
			}
			return nil
		}
		at, _ := grid.GetSelection()
		inRows := a.app.GetFocus() == grid && len(diffRows) > 0
		if matchesPlainShortcut(event, ']') || inRows && event.Key() == tcell.KeyDown && at == len(diffRows) && hasMore {
			if hasMore {
				loadPage(offset+profilerReportPageSize, &diffRows[len(diffRows)-1], false)
			}
			return nil
		}
		if matchesPlainShortcut(event, '[') || inRows && event.Key() == tcell.KeyUp && at == 1 && offset > 0 {
			if offset > 0 && len(diffRows) > 0 {
				loaded := loadPage(max(0, offset-profilerReportPageSize), &diffRows[0], true)
				if loaded && event.Key() == tcell.KeyUp {
					grid.Select(len(diffRows), 0)
				}
			}
			return nil
		}
		if event.Key() == tcell.KeyEnter && a.app.GetFocus() == list {
			a.app.SetFocus(grid)
			return nil
		}
		return event
	}
	grid.SetInputCapture(handleReportKey)
	list.SetInputCapture(handleReportKey)
	refresh(false)
	container.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		if width < 100 {
			// Each table needs two lines. Keep names and counts together,
			// returning spare space to the grid when the list is filtered.
			items := min(max(1, len(visible)), clamp(height/12, 1, 3))
			body.SetDirection(tview.FlexRow).ResizeItem(list, 2+2*items, 0).ResizeItem(grid, 0, 1)
		} else {
			body.SetDirection(tview.FlexColumn).ResizeItem(list, 0, 2).ResizeItem(grid, 0, 5)
		}
		if screenW != width {
			refit := (screenW < 62) != (width < 62) || width < 62
			screenW = width
			setLabels(width)
			if refit && len(diffRows) > 0 {
				render()
			}
		}
		return x, y, width, height
	})
	a.pages.AddPage(pageProfilerReport, container, true, true)
	a.app.SetFocus(list)
}

func (a *App) showProfilerDiffDetail(row profiler.DiffRow) {
	a.showDiffDetail(row, "BEFORE", "AFTER", string(row.Kind)+" row")
}

func (a *App) showDiffDetail(row profiler.DiffRow, left, right, title string) {
	columns := map[string]bool{}
	for name := range row.Before {
		columns[name] = true
	}
	for name := range row.After {
		columns[name] = true
	}
	names := make([]string, 0, len(columns))
	for name := range columns {
		if name != "__dbterm_rowid" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	changed := make(map[string]bool, len(row.ChangedColumns))
	for _, name := range row.ChangedColumns {
		changed[name] = true
	}
	table := tview.NewTable().SetBorders(true).SetSelectable(true, true).SetFixed(1, 0)
	table.SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(crust))
	table.SetBackgroundColor(mantle)
	var differences []int
	for col, title := range []string{"COLUMN", left, right} {
		table.SetCell(0, col, tview.NewTableCell(title).SetTextColor(peach).SetSelectable(false).SetBackgroundColor(mantle))
	}
	for index, name := range names {
		before, after := row.Before[name], row.After[name]
		background := tcell.ColorDefault
		if changed[name] || row.Kind != profiler.DiffUpdated {
			_, background, _ = profilerDiffStyle(row.Kind)
			if changed[name] && row.Kind == profiler.DiffUpdated {
				differences = append(differences, index+1)
			}
		}
		values := []string{name, profilerDetailValue(before, row.Before, name), profilerDetailValue(after, row.After, name)}
		if values[1] == values[2] && before.Kind != "" && after.Kind != "" {
			if before.Kind != after.Kind {
				values[1] += " (" + before.Kind + ")"
				values[2] += " (" + after.Kind + ")"
			} else if before.Type != after.Type {
				values[1] += " (" + before.Type + ")"
				values[2] += " (" + after.Type + ")"
			}
		}
		for column, value := range values {
			color := text
			var reference any = value
			if column == 0 {
				color = blue
			} else {
				original, exists := row.Before[name]
				if column == 2 {
					original, exists = row.After[name]
				}
				reference = nil
				if exists && !original.Null {
					reference = original.Text
					if original.Kind == loadedBlobKind {
						reference = loadedBlob(original.Text)
					}
				}
			}
			cell := tview.NewTableCell(tview.Escape(resultValuePreview(value, maxCellPreviewRunes))).
				SetReference(reference).SetTextColor(color).SetBackgroundColor(background)
			if column > 0 {
				cell.SetExpansion(1)
			}
			table.SetCell(index+1, column, cell)
		}
	}
	table.SetBorder(true).SetTitleColor(mauve).SetBorderColor(surface1)
	start, side := 1, 1
	if len(differences) > 0 {
		start = differences[0]
	}
	if row.Kind == profiler.DiffInserted || start <= len(names) && table.GetCell(start, 1).GetReference() == nil && table.GetCell(start, 2).GetReference() != nil {
		side = 2
	}
	table.Select(start, side)
	jump := ""
	if len(differences) > 1 {
		jump = " · N/P change"
	}
	grid := tview.NewGrid().AddItem(table, 1, 1, 1, 1, 0, 0, true)
	var lastWidth int
	grid.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		modalW := clamp(width-4, 1, 130)
		grid.SetColumns(0, modalW, 0).SetRows(0, clamp(height-2, 1, 38), 0)
		if modalW != lastWidth {
			lastWidth = modalW
			table.SetTitle(footerTextThatFits(modalW-2, " "+title+jump+" · Enter full cell · Esc back ",
				" "+title+jump+" · Enter cell · Esc ", " Enter cell"+jump+" · Esc ",
				" "+title+" · Enter cell · Esc ", " Enter full cell · Esc back "))
			labelWidth := clamp(modalW/4, 10, 20)
			valueWidth := max(6, (modalW-labelWidth-6)/2)
			for row := 0; row < table.GetRowCount(); row++ {
				table.GetCell(row, 0).SetMaxWidth(labelWidth)
				table.GetCell(row, 1).SetMaxWidth(valueWidth)
				table.GetCell(row, 2).SetMaxWidth(valueWidth)
			}
		}
		return x, y, width, height
	})
	returnFocus := a.app.GetFocus()
	a.pages.AddPage(pageProfilerDiffDetail, grid, true, true)
	table.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if len(differences) > 0 && (matchesPlainShortcut(event, 'n') || matchesPlainShortcut(event, 'p')) {
			selected, col := table.GetSelection()
			if matchesPlainShortcut(event, 'n') {
				i := sort.SearchInts(differences, selected+1)
				table.Select(differences[i%len(differences)], col)
			} else {
				i := sort.SearchInts(differences, selected)
				table.Select(differences[(i+len(differences)-1)%len(differences)], col)
			}
			return nil
		}
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerDiffDetail)
			if returnFocus != nil {
				a.app.SetFocus(returnFocus)
			}
			return nil
		}
		if event.Key() == tcell.KeyEnter {
			selectedRow, selectedColumn := table.GetSelection()
			if cell := table.GetCell(selectedRow, selectedColumn); selectedRow > 0 && cell != nil {
				switch value := cell.GetReference().(type) {
				case string:
					a.showProfilerCellDetail(value, false, table)
				case loadedBlob:
					a.showProfilerCellDetail(string(value), true, table)
				}
			}
			return nil
		}
		return event
	})
	a.app.SetFocus(table)
}

// A live comparison borrows the grid's immutable bytes. Format only the
// visible window instead of expanding both entire BLOBs into hex strings.
type loadedBlob string

func (a *App) showProfilerCellDetail(value string, binary bool, returnFocus tview.Primitive) {
	view := tview.NewTextView().SetDynamicColors(false).SetWrap(true).SetWordWrap(false)
	view.SetBorder(true).
		SetTitleColor(mauve).SetBorderColor(surface1).SetBackgroundColor(mantle)
	starts, page, end := []int{0}, 0, 0
	var caption, shortCaption string
	loadPage := func() {
		start := starts[page]
		var content string
		if binary {
			end = min(start+128, len(value))
			content = "0x" + hex.EncodeToString([]byte(value[start:end]))
		} else {
			content, end = valueTextPage(value, start)
			content = visibleResultText(content, true)
		}
		first := start + 1
		if len(value) == 0 {
			first = 0
		}
		view.SetText(content).ScrollToBeginning()
		caption = fmt.Sprintf(" Value %d–%d/%d B · [/] page · C copy all · Esc back ", first, end, len(value))
		shortCaption = " [/] page · C copy all · Esc back "
	}
	loadPage()
	view.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageProfilerCellDetail)
			a.app.SetFocus(returnFocus)
			return nil
		}
		if matchesPlainShortcut(event, ']') {
			if end < len(value) {
				if page+1 == len(starts) {
					starts = append(starts, end)
				}
				page++
				loadPage()
			}
			return nil
		}
		if matchesPlainShortcut(event, '[') {
			if page > 0 {
				page--
				loadPage()
			}
			return nil
		}
		if matchesPlainShortcut(event, 'c') {
			a.copyValueAsync(value, nil)
			caption, shortCaption = " Full value copied in dbterm · [/] page · Esc back ", " Copied · [/] page · Esc back "
			return nil
		}
		return event
	})
	panel := tview.NewFlex().AddItem(view, 0, 1, true)
	panel.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		view.SetTitle(footerTextThatFits(width-2, caption, shortCaption))
		return x, y, width, height
	})
	a.pages.AddPage(pageProfilerCellDetail, panel, true, true)
	a.app.SetFocus(view)
}

func profilerDetailValue(value profiler.Value, values map[string]profiler.Value, name string) string {
	if _, exists := values[name]; !exists {
		return "— (absent)"
	}
	if value.Null {
		return "NULL (SQL)"
	}
	if value.Kind == loadedBlobKind {
		return fmt.Sprintf("0x%s · %d B", hex.EncodeToString([]byte(value.Text[:min(len(value.Text), maxBinaryPreviewLen)])), len(value.Text))
	}
	if value.Text == "" {
		return "\"\" (empty)"
	}
	return value.Text
}

func profilerReportKey(row profiler.DiffRow, keyColumns []string) string {
	values := row.After
	if row.Kind == profiler.DiffDeleted {
		values = row.Before
	}
	parts := make([]string, 0, len(keyColumns))
	for _, name := range keyColumns {
		value, exists := values[name]
		if !exists {
			continue
		}
		label := value.Text
		if value.Null {
			label = "NULL"
		} else if value.Kind == "text" {
			label = fmt.Sprintf("%q", truncateForDisplay(label, 24))
		} else {
			label = truncateForDisplay(label, 24)
		}
		if name == "__dbterm_rowid" {
			name = "rowid"
		}
		parts = append(parts, name+"="+label)
	}
	if len(parts) == 0 {
		// A keyless row has no human-readable stable key. Keep its fingerprint
		// short; the full values remain available in row details.
		hash := sha256.Sum256([]byte(row.Key))
		return fmt.Sprintf("row %x", hash[:6])
	}
	return truncateForDisplay(strings.Join(parts, " · "), 80)
}

func (a *App) profilerConnectionLabel() string {
	cfg := a.currentConnectionConfig()
	if cfg == nil {
		return "unknown connection"
	}
	parts := []string{cfg.Name, string(cfg.Type)}
	if strings.TrimSpace(cfg.User) != "" {
		parts = append(parts, "user "+cfg.User)
	}
	if strings.TrimSpace(cfg.Host) != "" {
		parts = append(parts, cfg.Host)
	}
	return strings.Join(parts, " · ")
}

func (a *App) profilerTargetLabel() string {
	if cfg := a.currentConnectionConfig(); cfg != nil {
		if (cfg.Type == config.SQLite || cfg.Type == config.DuckDB) && strings.TrimSpace(cfg.FilePath) != "" {
			return cfg.FilePath
		}
		if cfg.Database != "" {
			return cfg.Database
		}
	}
	if strings.TrimSpace(a.dbName) != "" {
		return a.dbName
	}
	return "current database"
}

func changeProfilerFooterText(width int) string {
	full := " [yellow]N[-] New  │  [yellow]S[-] Scan  │  [yellow]F[-] Stop / finish  │  [yellow]Enter[-] Report  │  [yellow]Tab[-] Details  │  [yellow]E[-] Rename  │  [yellow]D[-] Delete  │  [yellow]Esc[-] Back "
	medium := " [yellow]N[-] New  │  [yellow]F[-] Stop / finish  │  [yellow]Enter[-] Report  │  [yellow]Tab[-] Details  │  [yellow]Esc[-] Back "
	short := " [yellow]N[-] New  │  [yellow]F[-] Stop  │  [yellow]Tab[-] Details  │  [yellow]Esc[-] Back "
	return footerTextThatFits(width, full, medium, short, "[yellow]N[-] New  [yellow]F[-] Stop  [yellow]Enter[-] Report  [yellow]Esc[-] Back")
}

func profilerTableReviewFooterText(width int) string {
	full := " [yellow]Space[-] Toggle table  │  [yellow]A[-] Include/exclude all  │  risky tables start excluded  │  [yellow]Enter[-] Start  │  [yellow]Esc[-] Cancel "
	medium := " [yellow]Space[-] Toggle  │  [yellow]A[-] All  │  [yellow]Enter[-] Start  │  [yellow]Esc[-] Cancel "
	short := " [yellow]Space[-] Toggle  │  [yellow]Enter[-] Start  │  [yellow]Esc[-] Cancel "
	return footerTextThatFits(width, full, medium, short)
}

func profilerReportName(name string, width int) string {
	if width < 5 {
		return ""
	}
	name = visibleResultText(name, false)
	fit := func(value string, cells int) string {
		if uniseg.StringWidth(value) <= cells {
			return value
		}
		g := uniseg.NewGraphemes(value)
		for g.Next() {
			cells -= g.Width()
			if cells < 1 {
				start, _ := g.Positions()
				return value[:start] + "…"
			}
		}
		return value
	}
	// Backup captions use quoted basenames. Keep both sides identifiable
	// rather than spending the entire width on the first timestamped file.
	if width >= 13 && strings.HasPrefix(name, `"`) && uniseg.StringWidth(name) > width {
		// New reports append a short ID after the final quote.
		if left, right, ok := strings.Cut(name[1:], `" → "`); ok && strings.Contains(right, `"`) {
			right = right[:strings.LastIndexByte(right, '"')]
			n := (width - 3) / 2
			return fit(left, n) + " → " + fit(right, width-3-n)
		}
	}
	return fit(name, width)
}

func profilerReportFooterText(width int) string {
	full := " [yellow]/[-] Find table  │  [yellow]F[-] Change kind  │  [yellow]A[-] All  │  [yellow]Tab[-] Panel  │  [yellow][ / ][-] Page  │  [yellow]Enter[-] Row detail  │  [yellow]Esc[-] Anchors "
	short := " [yellow]/[-] Table  [yellow]F[-] Kind  [yellow]A[-] All  [yellow]Tab[-] Panel  [yellow][ / ][-] Page  [yellow]Enter[-] Detail  [yellow]Esc[-] Back "
	minimal := "[yellow]/[-] Find [yellow]F[-] Kind [yellow]A[-] All [yellow]Tab[-] Panel [yellow][ / ][-] Page [yellow]Enter[-] Row [yellow]Esc[-] Back"
	return footerTextThatFits(width, full, short, minimal, "[yellow]/[-] Find [yellow]F[-] Kind [yellow]Tab[-] [yellow][ / ][-] [yellow]Enter[-] [yellow]Esc[-]")
}

func profilerStatusLabel(status profiler.Status) string {
	switch status {
	case profiler.StatusActive:
		return "[green]● active[-]"
	case profiler.StatusComplete:
		return "[#89b4fa]◆ complete[-]"
	case profiler.StatusFailed:
		return "[red]× failed[-]"
	default:
		return "[yellow]◐ " + tview.Escape(string(status)) + "[-]"
	}
}

func profilerTableMarker(summary profiler.TableSummary) string {
	if summary.SchemaChanged {
		return "[#cba6f7]Δ[-]"
	}
	if summary.Updated > 0 || (summary.Inserted > 0 && summary.Deleted > 0) {
		return "[yellow]~[-]"
	}
	if summary.Inserted > 0 {
		return "[green]+[-]"
	}
	return "[red]-[-]"
}

func profilerDiffStyle(kind profiler.DiffKind) (tcell.Color, tcell.Color, string) {
	switch kind {
	case profiler.DiffInserted:
		return green, insertRowBG, "+ inserted"
	case profiler.DiffDeleted:
		return red, deleteRowBG, "- deleted"
	default:
		return yellow, updateRowBG, "~ updated"
	}
}

func profilerKindCount(s profiler.TableSummary, kind profiler.DiffKind) int64 {
	switch kind {
	case profiler.DiffUpdated:
		return s.Updated
	case profiler.DiffInserted:
		return s.Inserted
	case profiler.DiffDeleted:
		return s.Deleted
	}
	return s.Inserted + s.Updated + s.Deleted
}

func profilerDiffPreview(row profiler.DiffRow, keys []string) string {
	names := row.ChangedColumns
	if row.Kind != profiler.DiffUpdated {
		values := row.After
		if row.Kind == profiler.DiffDeleted {
			values = row.Before
		}
		names = make([]string, 0, len(values))
		for name := range values {
			if !slices.Contains(keys, name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return "Key only"
		}
	}
	parts := make([]string, 0, 2)
	for _, name := range names {
		before := profilerDetailValue(row.Before[name], row.Before, name)
		after := profilerDetailValue(row.After[name], row.After, name)
		label := resultValuePreview(name, 24) + ": "
		switch row.Kind {
		case profiler.DiffInserted:
			parts = append(parts, label+resultValuePreview(after, 24))
		case profiler.DiffDeleted:
			parts = append(parts, label+resultValuePreview(before, 24))
		default:
			l, r := row.Before[name], row.After[name]
			if before == after && l.Kind != r.Kind {
				before, after = l.Kind+" "+before, r.Kind+" "+after
			} else if before == after && l.Type != r.Type {
				before, after = l.Type+" "+before, r.Type+" "+after
			}
			parts = append(parts, label+resultValuePreview(before, 18)+" → "+resultValuePreview(after, 18))
		}
		if len(parts) == 2 {
			break
		}
	}
	if len(names) > 2 {
		parts = append(parts, fmt.Sprintf("+%d more", len(names)-2))
	}
	return strings.Join(parts, "  │  ")
}

func (a *App) recordProfilerActivity(target profiler.Target, connectionLabel, sqlText string, rowsAffected int64) {
	if target.ConnectionKey == "" {
		return
	}
	if a.profilerStore == nil {
		path, err := profiler.DefaultPath()
		if err != nil {
			return
		}
		// Persisted checkpoints can be recording before their UI is opened.
		// Avoid creating a catalog for users who have never used the profiler.
		if _, err := os.Stat(path); err != nil {
			return
		}
		if err := a.ensureProfilerStore(); err != nil {
			return
		}
	}
	_ = a.profilerStore.RecordActivity(context.Background(), target, connectionLabel, sqlText, rowsAffected, time.Now())
}

// A scan can report several events per table while holding a catalog transaction.
// Keep just the latest sample and at most one pending paint. QueueUpdateDraw
// waits for the terminal, so it must never run on the database worker.
func (a *App) profilerLoadingProgress(ctx context.Context, token uint64, title, cancelText string) profiler.ProgressFunc {
	started := time.Now()
	rowStart := started
	var mu sync.Mutex
	latest := profiler.Progress{Phase: "preparing"}
	var rowElapsed time.Duration
	var dirty bool
	paint := func() {
		if ctx.Err() != nil || a.loadingGeneration.Load() != token {
			return
		}
		mu.Lock()
		progress, rowTime := latest, rowElapsed
		dirty = false
		mu.Unlock()
		if modal, ok := a.pages.GetPage("loading").(*tview.Modal); ok {
			width, height := a.getScreenSize()
			modal.SetText(profilerLoadingText(title, cancelText, progress, time.Since(started), rowTime, width, height))
		}
	}
	go func() {
		const interval = 100 * time.Millisecond
		timer := time.NewTimer(interval)
		defer timer.Stop()
		lastPaint := started
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if ctx.Err() != nil || a.loadingGeneration.Load() != token {
				return
			}
			// Staging and decryption may take seconds between progress events.
			// Keep the elapsed clock live without redrawing static text at 10 Hz.
			mu.Lock()
			changed := dirty
			mu.Unlock()
			if changed || time.Since(lastPaint) >= time.Second {
				a.app.QueueUpdateDraw(paint)
				lastPaint = time.Now()
			}
			timer.Reset(interval)
		}
	}()
	return func(progress profiler.Progress) {
		mu.Lock()
		defer mu.Unlock()
		// Snapshot row counts reset at each table. Journal events count across
		// all tables (index zero). Exclude previous phases and time in the UI queue.
		now := time.Now()
		if progress.Phase != latest.Phase || progress.TableIndex != latest.TableIndex {
			rowStart = now
		}
		rowElapsed = now.Sub(rowStart)
		latest = progress
		dirty = true
	}
}

func profilerLoadingText(title, cancelText string, progress profiler.Progress, elapsed, rowElapsed time.Duration, width, height int) string {
	// A buttonless tview.Modal wraps at one third of the screen and adds six
	// rows of framing. Reserve space for the bar delimiters and "  ~100%".
	columns := max(1, width/3)
	progress.Table = resultValuePreview(progress.Table, columns)
	parts := profilerProgressLines(progress, elapsed, rowElapsed, min(34, columns-9))
	body := strings.Join(parts, "\n")
	full := fmt.Sprintf("\n%s\n\n%s\n\n%s", tview.Escape(title), body, tview.Escape(cancelText))
	if len(tview.WordWrap(full, columns)) <= height-6 {
		return full
	}
	lines := tview.WordWrap(tview.Escape(title)+"\n"+body, columns)
	available := max(1, height-7)
	if len(lines) > available {
		lines = tview.WordWrap(body, columns)
	}
	if len(lines) > available {
		// Replace the final statistics line with a complete elapsed time rather
		// than cutting a label off from its value on short terminals.
		lines = tview.WordWrap(strings.Join(parts[:len(parts)-1], "\n"), columns)
		clock := formatBackupProgressDuration(elapsed)
		lines = append(lines[:min(len(lines), available-1)], footerTextThatFits(columns, "elapsed "+clock, clock))
	}
	return strings.Join(lines, "\n") + "\nEsc cancels"
}

func profilerProgressLines(progress profiler.Progress, elapsed, rowElapsed time.Duration, width int) []string {
	width = max(width, 4)
	percent := max(0, min(progress.Percent, 100))
	filled := int(math.Round(float64(percent) / 100 * float64(width)))
	bar := make([]byte, width)
	for index := range bar {
		bar[index] = '-'
	}
	for index := 0; index < filled; index++ {
		bar[index] = '#'
	}
	if filled < width {
		bar[filled] = '>'
	}
	percentLabel := fmt.Sprintf("%d%%", percent)
	if progress.Approximate {
		percentLabel = "~" + percentLabel
	}
	phase := strings.ToUpper(strings.TrimSpace(progress.Phase))
	if phase == "" {
		phase = "WORKING"
	} else if width < 11 && phase == "RECORDING COMMITTED CHANGES" {
		phase = "RECORDING CHANGES"
	}
	table := strings.TrimSpace(progress.Table)
	if table == "" {
		table = "database"
	}
	if progress.TableIndex > 0 && progress.TableCount > 0 {
		position := fmt.Sprintf("%d/%d", progress.TableIndex, progress.TableCount)
		if width < 11 {
			table = position
		} else {
			table = "table " + position + " · " + table
		}
	} else if progress.TableCount > 0 {
		table = fmt.Sprintf("%d tables", progress.TableCount)
	}
	statistics := []string{}
	if progress.Rows > 0 || progress.EstimatedRows > 0 {
		rowProgress := fmt.Sprintf("%d rows", progress.Rows)
		if progress.EstimatedRows > 0 {
			rowProgress = fmt.Sprintf("%d / ~%d rows", progress.Rows, progress.EstimatedRows)
		}
		statistics = append(statistics, rowProgress)
	}
	if progress.Bytes > 0 {
		statistics = append(statistics, appformat.FormatBytes(uint64(progress.Bytes)))
	}
	if elapsed >= 0 {
		statistics = append(statistics, "elapsed "+formatBackupProgressDuration(elapsed))
	}
	if rowElapsed >= time.Second && progress.Rows > 0 {
		rate := float64(progress.Rows) / rowElapsed.Seconds()
		statistics = append(statistics, fmt.Sprintf("%.0f rows/s", rate))
		if !progress.Complete && progress.EstimatedRows > progress.Rows {
			eta := time.Duration(float64(progress.EstimatedRows-progress.Rows)/rate) * time.Second
			statistics = append(statistics, "table ETA "+formatBackupProgressDuration(eta))
		}
	}
	// Checking an image or reducing a journal has no known denominator.
	lines := []string{tview.Escape(phase), tview.Escape(table)}
	if progress.TableIndex > 0 || progress.Percent > 0 {
		lines = append(lines, fmt.Sprintf("|%s|  %s", bar, percentLabel))
	}
	return append(lines, strings.Join(statistics, "  •  "))
}
