package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func TestDashboardQuickStartOpensSQLiteForm(t *testing.T) {
	for _, useShortcut := range []bool{false, true} {
		application := tview.NewApplication()
		pages := tview.NewPages()
		application.SetRoot(pages, true)
		app := &App{app: application, pages: pages, store: &config.Store{}, lastScreenW: 80, lastScreenH: 24}
		screen := tcell.NewSimulationScreen("UTF-8")
		application.SetScreen(screen)
		screen.SetSize(80, 24)
		t.Cleanup(screen.Fini)
		app.showDashboard()
		list := application.GetFocus().(*tview.List)
		setFocus := func(p tview.Primitive) { application.SetFocus(p) }
		if useShortcut {
			list.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'o', tcell.ModNone), setFocus)
		} else {
			list.SetCurrentItem(1)
			list.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), setFocus)
		}
		application.ForceDraw()
		rendered := backupSimulationScreenText(screen)
		if !strings.Contains(rendered, "File Path (SQLite)") || !strings.Contains(rendered, "Save & Connect") {
			t.Fatalf("SQLite form did not open (used shortcut: %t):\n%s", useShortcut, rendered)
		}
	}
}

func TestDashboardFooterChoosesTextThatFits(t *testing.T) {
	for _, test := range []struct {
		name           string
		hasConnections bool
		hasWorkspace   bool
		width          int
		palette        string
	}{
		{name: "connected medium", hasConnections: true, hasWorkspace: true, width: 128, palette: "Ctrl+P"},
		{name: "connected long custom palette", hasConnections: true, width: 152, palette: "Ctrl+Shift+F12 / Alt+P"},
		{name: "empty dashboard", width: 104, palette: "Ctrl+P"},
	} {
		t.Run(test.name, func(t *testing.T) {
			footer := dashboardFooterText(test.hasConnections, test.hasWorkspace, test.width, test.palette)
			if visibleWidth := tview.TaggedStringWidth(footer); visibleWidth > test.width {
				t.Fatalf("footer width = %d, terminal width = %d\n%s", visibleWidth, test.width, footer)
			}
		})
	}
}

func TestDashboardConnectionDetailShowsDatabaseInsideScope(t *testing.T) {
	detail := dashboardConnectionDetail(config.ConnectionConfig{
		Type: config.PostgreSQL, Host: "pg.example.com", Port: "5432", User: "alice", Database: "orders",
	})
	for _, want := range []string{"PostgreSQL server", "pg.example.com:5432", "database orders", "default", "user alice"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("dashboard detail %q does not contain %q", detail, want)
		}
	}

	local := dashboardConnectionDetail(config.ConnectionConfig{Type: config.SQLite, FilePath: "/data/local.db"})
	if !strings.Contains(local, "Local file") || !strings.Contains(local, "/data/local.db") {
		t.Fatalf("SQLite detail does not show its local scope: %q", local)
	}

	server := dashboardConnectionDetail(config.ConnectionConfig{
		Type: config.MySQL, Host: "mysql.example.com", Port: "3306", User: "alice",
	})
	if !strings.Contains(server, "choose database on connect") || strings.Contains(server, "(default)") {
		t.Fatalf("server-only detail does not explain database choice: %q", server)
	}
}
