package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/gdamore/tcell/v2"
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
		SetPlaceholder("For encrypted files").
		SetPlaceholderStyle(tcell.StyleDefault.Background(mantle).Foreground(subtext0))
	notice := tview.NewTextView().SetDynamicColors(true).SetScrollable(false).SetSize(2, 0)
	form.AddFormItem(&backupFormSection{notice})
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
		hint := "Esc cancels comparison. Both backups stay unchanged."
		if w, h := a.getScreenSize(); w < 60 || h < 16 {
			hint = "Esc cancels"
		}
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
	modal := newBackupFormModal(container, 100, 16, footer, func(width int) string {
		return footerTextThatFits(width, "Tab Next · Shift+Tab Previous · Esc Cancel", "Tab Next · Esc Cancel", "Esc Cancel")
	})
	modal.heightHint = func() int {
		width, height := a.getScreenSize()
		// Two lines must fit inside the modal margin, border and form padding.
		scope := footerTextThatFits(width-8, "Reads all tables. Saves changed values locally.", "All tables. Diffs saved locally.")
		method := footerTextThatFits(width-8, "Keyless rows compare by value. No restore.", "Keyless by value. No restore.")
		notice.SetText("[::b][#89b4fa]" + scope + "[-][-]\n[#a6adc8]" + method + "[-]")
		padding := 1
		if height < backupFormContentHeight(form, 1)+2 {
			padding = 0
		}
		form.SetItemPadding(padding)
		preferred := backupFormContentHeight(form, padding)
		if height < preferred+2 {
			form.SetBorderPadding(0, 0, 1, 1)
		} else {
			form.SetBorderPadding(1, 1, 1, 1)
		}
		return preferred
	}
	a.pages.AddPage(pageBackupComparison, modal, true, true)
	a.app.SetFocus(form)
}
