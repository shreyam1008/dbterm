package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/backup"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/database"
)

const pageBackupComparison = "backupComparison"

func comparableEngines() string {
	if database.DuckDBAvailable {
		return "SQLite or DuckDB"
	}
	return "SQLite"
}

func (a *App) showBackupComparison() {
	width, height := a.modalSize(60, 100, 17, 19)
	form := tview.NewForm().SetFieldBackgroundColor(mantle).SetFieldTextColor(text).SetLabelColor(blue)
	form.SetBorder(true).SetBorderColor(surface1).SetTitleColor(mauve).SetTitle(" Compare " + comparableEngines() + " backups ")
	form.SetBackgroundColor(bg)
	form.AddInputField("Before", "", 0, nil, nil)
	form.AddInputField("After", "", 0, nil, nil)
	form.AddInputField("Age key file", "", 0, nil, nil)
	form.AddTextView("", "Reads all tables and saves changed values locally. No restore. Keyless rows compare by value. Age key optional.", 0, 3, false, false)
	closeForm := func() {
		a.pages.RemovePage(pageBackupComparison)
		a.showChangeProfiler()
	}
	form.AddButton("Compare", func() {
		field := func(i int) string { return form.GetFormItem(i).(*tview.InputField).GetText() }
		before, after, key := field(0), field(1), field(2)
		if strings.TrimSpace(before) == "" || strings.TrimSpace(after) == "" {
			a.ShowAlert("Enter both backup paths.", pageBackupComparison)
			return
		}
		// Preserve literal filenames, including leading and trailing spaces.
		if strings.TrimSpace(key) == "" {
			key = ""
		}
		const title = "Comparing backups"
		const hint = "Esc cancels comparison. Both backups stay unchanged."
		ctx, cancel := context.WithCancel(context.Background())
		token := a.showLoadingModal(title, withLoadingCancelOutcome(hint, cancel))
		started, store := time.Now(), a.profilerStore
		go func() {
			defer cancel()
			report, err := backup.CompareImages(ctx, store, before, after, backup.InspectOptions{AgeIdentityPath: key}, func(progress profiler.Progress) {
				a.updateProfilerLoadingProgress(token, title, hint, progress, time.Since(started))
			})
			a.queueUpdateDraw(func() {
				if !a.finishLoadingModal(token) {
					return
				}
				if err != nil {
					if !errors.Is(err, context.Canceled) {
						a.ShowAlert("Could not compare backups:\n\n"+tview.Escape(err.Error()), pageBackupComparison)
					}
					return
				}
				a.profilerSelectedAnchor = report.ID
				closeForm()
				a.showProfilerReport(report)
			})
		}()
	})
	form.AddButton("Cancel", closeForm).SetCancelFunc(closeForm)
	modal := tview.NewGrid().SetColumns(0, width, 0).SetRows(0, height, 0).
		AddItem(form, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage(pageBackupComparison, modal, true, true)
	a.app.SetFocus(form)
}
