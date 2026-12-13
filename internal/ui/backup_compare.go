package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/backup"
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
	form := tview.NewForm().SetFieldBackgroundColor(mantle).SetFieldTextColor(text).SetLabelColor(blue)
	form.SetBorder(true).SetBorderColor(surface1).SetTitleColor(mauve).SetTitle(" Compare " + comparableEngines() + " backups ")
	form.SetBackgroundColor(bg)
	form.AddInputField("Before", "", 0, nil, nil)
	form.AddInputField("After", "", 0, nil, nil)
	form.AddInputField("Age key file", "", 0, nil, nil)
	form.GetFormItem(2).(*tview.InputField).
		SetPlaceholder("Only for encrypted backups").SetPlaceholderTextColor(subtext0)
	addBackupFormSection(form, "Reads all tables. Saves changed values locally.", "Keyless rows compare by value. No restore.")
	styleBackupFormControls(form)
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
		store := a.profilerStore
		progress := a.profilerLoadingProgress(ctx, token, title, hint)
		go func() {
			defer cancel()
			report, err := backup.CompareImages(ctx, store, before, after, backup.InspectOptions{AgeIdentityPath: key}, progress)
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
	footer := tview.NewTextView().SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	container := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(form, 0, 1, true).AddItem(footer, 1, 0, false)
	modal := newBackupFormModal(container, 100, 16, footer, func(int) string {
		return "Tab Next · Shift+Tab Previous · Esc Cancel"
	})
	modal.heightHint = func() int {
		_, height := a.getScreenSize()
		padding := 1
		if height < backupFormContentHeight(form, 1)+2 {
			padding = 0
		}
		form.SetItemPadding(padding)
		return backupFormContentHeight(form, padding)
	}
	a.pages.AddPage(pageBackupComparison, modal, true, true)
	a.app.SetFocus(form)
}
