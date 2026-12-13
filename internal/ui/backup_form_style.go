package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func styleBackupFormControls(form *tview.Form) {
	form.SetButtonActivatedStyle(tcell.StyleDefault.Foreground(crust).Background(green))
	for index := 0; index < form.GetFormItemCount(); index++ {
		switch field := form.GetFormItem(index).(type) {
		case *tview.InputField:
			// InputField's outer Box is independent of its inner text area.
			field.SetBackgroundColor(bg)
			// tview's fixed-width input can paint beyond its assigned rectangle.
			// Let long text fields use the space available after the form label.
			if field.GetFieldWidth() > 24 {
				field.SetFieldWidth(0)
			}
		case *tview.DropDown:
			field.SetUseStyleTags(false)
			field.SetFocusedStyle(tcell.StyleDefault.Foreground(blue).Background(surface0))
			field.SetListStyles(tcell.StyleDefault.Foreground(text).Background(mantle), tcell.StyleDefault.Foreground(green).Background(surface1))
		case *tview.Checkbox:
			field.SetUncheckedString("□").SetCheckedString("✓")
			field.SetActivatedStyle(tcell.StyleDefault.Foreground(green).Background(surface1))
		}
	}
}

// Section captions span the form instead of inheriting its aligned label
// column. Otherwise a one-line caption wraps and tview discards its beginning.
type backupFormSection struct{ *tview.TextView }

func (section *backupFormSection) SetFormAttributes(_ int, labelColor, bgColor, fieldTextColor, fieldBgColor tcell.Color) tview.FormItem {
	section.TextView.SetFormAttributes(0, labelColor, bgColor, fieldTextColor, fieldBgColor)
	return section
}

// Keep the form centered and its footer reachable after a terminal resize.
type backupFormModal struct {
	*tview.Grid
	preferredWidth, preferredHeight int
	footer                          *tview.TextView
	footerText                      func(int) string
	heightHint                      func() int
}

func newBackupFormModal(content tview.Primitive, width, height int, footer *tview.TextView, footerText func(int) string) *backupFormModal {
	return &backupFormModal{Grid: backupModalGrid(content, width, height), preferredWidth: width, preferredHeight: height, footer: footer, footerText: footerText}
}

func (modal *backupFormModal) Draw(screen tcell.Screen) {
	width, height := screen.Size()
	width = max(1, min(modal.preferredWidth, width-4))
	preferredHeight := modal.preferredHeight
	if modal.heightHint != nil {
		preferredHeight = modal.heightHint()
	}
	height = max(1, min(preferredHeight, height-2))
	modal.SetColumns(0, width, 0).SetRows(0, height, 0)
	modal.footer.SetText(modal.footerText(width))
	modal.Grid.Draw(screen)
}

func backupFormContentHeight(form *tview.Form, padding int) int {
	height := 7 // Border, inner padding, button row, and footer.
	for index := 0; index < form.GetFormItemCount(); index++ {
		height += form.GetFormItem(index).GetFieldHeight() + padding
	}
	return height
}

func fitBackupFormHeight(form *tview.Form, screenHeight int) int {
	padding := 1
	if screenHeight < backupFormContentHeight(form, 1)+2 {
		padding = 0
	}
	form.SetItemPadding(padding)
	preferred := backupFormContentHeight(form, padding)
	if screenHeight < preferred+2 {
		form.SetBorderPadding(0, 0, 1, 1)
	} else {
		form.SetBorderPadding(1, 1, 1, 1)
	}
	return preferred
}

// Use the same scrolling surface for the outcome as for the review, since
// either can include absolute paths and multi-line client diagnostics.
func (a *App) showBackupNotice(title, message, returnPage string) {
	focus := a.app.GetFocus()
	origin, _ := a.pages.GetFrontPage()
	a.showBackupReview("backupNotice", title, message, "", "Close", nil, func() {
		a.pages.ShowPage(returnPage)
		if returnPage == origin {
			a.restorePageFocus(returnPage, focus)
		}
	})
}

// A tview.Modal wraps long paths and warnings at a third of the screen
// width, pushing its buttons off-screen. Keep actions outside the scrolling
// text and focus the review first: Enter on the text never grants consent.
func (a *App) showBackupReview(page, title, message, actionLabel, closeLabel string, action, closeReview func()) {
	body := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetWordWrap(true).SetScrollable(true).SetText(message)
	body.SetBackgroundColor(bg)
	body.SetTextColor(text)
	buttons := tview.NewForm().SetButtonsAlign(tview.AlignCenter)
	buttons.SetBackgroundColor(bg)
	buttons.SetButtonBackgroundColor(surface1).SetButtonTextColor(green)
	styleBackupFormControls(buttons)
	closeWith := func(next func()) func() {
		return func() {
			a.pages.RemovePage(page)
			next()
		}
	}
	if action != nil {
		buttons.AddButton(actionLabel, closeWith(action))
	}
	cancel := closeWith(closeReview)
	buttons.AddButton(closeLabel, cancel).SetCancelFunc(cancel)
	footer := tview.NewTextView().SetTextAlign(tview.AlignCenter).SetTextColor(subtext0)
	footer.SetBackgroundColor(bg)
	panel := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(body, 0, 1, true).AddItem(buttons, 3, 0, false).AddItem(footer, 1, 0, false)
	panel.SetBorder(true).SetTitle(" " + title + " ").SetTitleColor(mauve).SetBorderColor(surface1)
	panel.SetBorderPadding(0, 0, 1, 1).SetBackgroundColor(bg)
	panel.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEnter:
			if action == nil && body.HasFocus() {
				cancel()
				return nil
			}
		case tcell.KeyEscape:
			cancel()
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			if body.HasFocus() {
				// Form remembers its last button, including across a trip back
				// through the review text. Enter at the edge in travel order.
				index := 0
				if event.Key() == tcell.KeyBacktab {
					index = buttons.GetButtonCount() - 1
				}
				a.app.SetFocus(buttons.SetFocus(index))
				return nil
			}
			_, index := buttons.GetFocusedItemIndex()
			if event.Key() == tcell.KeyBacktab && index == 0 || event.Key() == tcell.KeyTab && index == buttons.GetButtonCount()-1 {
				a.app.SetFocus(body)
				return nil
			}
		}
		return event
	})
	grid := newBackupFormModal(panel, 100, 26, footer, func(width int) string {
		return footerTextThatFits(width-4, "↑/↓ or PgUp/PgDn scroll · Tab actions · Esc back", "↑↓ scroll · Tab actions · Esc")
	})
	a.pages.AddPage(page, grid, true, true)
	a.app.SetFocus(body)
}
