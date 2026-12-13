package ui

import "github.com/rivo/tview"

// ShowAlert displays a modal alert and returns to returnPage when dismissed
func (a *App) ShowAlert(message string, returnPage string) {
	originPage, _ := a.pages.GetFrontPage()
	originFocus := a.app.GetFocus()
	modal := tview.NewModal().
		SetText(message).
		AddButtons([]string{"  OK  "}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			a.pages.RemovePage("alert")
			if returnPage != "" {
				a.pages.ShowPage(returnPage)
			}
			if front, _ := a.pages.GetFrontPage(); front == originPage {
				a.restorePageFocus(front, originFocus)
			} else if front == returnPage {
				a.restorePageFocus(front, nil)
			}
		})

	modal.SetBackgroundColor(bg).
		SetButtonBackgroundColor(surface1).
		SetButtonTextColor(green).
		SetTextColor(text)

	a.pages.AddPage("alert", modal, true, true)
	a.app.SetFocus(modal)
}
