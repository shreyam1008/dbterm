package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func newServiceConnectionTestForm(serviceIndex int, database, password string) *tview.Form {
	form := tview.NewForm()
	form.AddDropDown(serviceLabelType, []string{"MySQL", "PostgreSQL"}, serviceIndex, nil)
	form.AddInputField(connLabelHost, "localhost", 30, nil, nil)
	form.AddInputField(connLabelPort, "", 10, nil, nil)
	form.AddInputField(connLabelDatabase, database, 30, nil, nil)
	form.AddInputField(connLabelUser, "dbuser", 30, nil, nil)
	form.AddPasswordField(connLabelPassword, password, 30, '*', nil)
	return form
}

func TestBuildServiceConnectionConfigUsesVisibleCredentials(t *testing.T) {
	form := newServiceConnectionTestForm(0, "shop", "  exact password  ")

	cfg, err := buildServiceConnectionConfig(form)
	if err != nil {
		t.Fatalf("buildServiceConnectionConfig() error = %v", err)
	}
	if cfg.Type != config.MySQL || cfg.Host != "localhost" || cfg.Port != "3306" {
		t.Fatalf("config endpoint = %#v, want local MySQL on 3306", cfg)
	}
	if cfg.User != "dbuser" || cfg.Password != "  exact password  " || cfg.Database != "shop" {
		t.Fatalf("config credentials/database = %#v, want exact visible form values", cfg)
	}
}

func TestBuildServiceDiscoveryConfigUsesPostgresMaintenanceDatabase(t *testing.T) {
	form := newServiceConnectionTestForm(1, "", "secret")

	cfg, err := buildServiceConnectionConfig(form)
	if err != nil {
		t.Fatalf("buildServiceConnectionConfig() error = %v", err)
	}
	if cfg.Type != config.PostgreSQL || cfg.Port != "5432" || cfg.Database != "" || cfg.SSLMode != "disable" {
		t.Fatalf("server config = %#v, want blank optional database", cfg)
	}
}

func TestBuildServiceConnectionConfigAllowsDatabaseChoiceAfterLogin(t *testing.T) {
	form := newServiceConnectionTestForm(0, "", "secret")

	cfg, err := buildServiceConnectionConfig(form)
	if err != nil {
		t.Fatalf("server login was rejected without a database: %v", err)
	}
	if cfg.Database != "" || cfg.Name != "MySQL server" {
		t.Fatalf("server login = %+v", cfg)
	}
}

func TestServiceLoginRetainsGuardAndTLSWhenBrowsing(t *testing.T) {
	pg := config.ConnectionConfig{
		ID: "pg", Type: config.PostgreSQL, Host: "127.0.0.1", Port: "5544", User: "reporter", Password: "  private  ",
		Database: "orders", ReadOnly: true, SSLMode: "verify-full",
	}
	my := config.ConnectionConfig{ID: "my", Type: config.MySQL, Host: "localhost", User: "reader", Password: "other", ReadOnly: true, Active: true}
	a := &App{
		app: tview.NewApplication(), pages: tview.NewPages(), store: &config.Store{Connections: []config.ConnectionConfig{pg, my}},
		activeConn: &pg, lastScreenW: 80, lastScreenH: 24,
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetRoot(a.pages, true).SetScreen(screen)
	t.Cleanup(screen.Fini)
	form := a.showConnectServiceModal()
	a.app.ForceDraw()
	rendered := backupSimulationScreenText(screen)
	if strings.Contains(rendered, "private") || !strings.Contains(rendered, "verify-full") || !strings.Contains(rendered, "Connect / Browse") {
		t.Fatal("service login should mask the password and show SSL mode and Connect at 80x24")
	}

	// Re-selecting the current engine must not switch to a manual login.
	service := form.GetFormItemByLabel(serviceLabelType).(*tview.DropDown)
	service.SetCurrentOption(1)
	cfg, err := buildServiceConnectionConfig(form)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Type != pg.Type || cfg.User != pg.User || cfg.Password != pg.Password || cfg.Port != pg.Port ||
		cfg.Database != pg.Database || !cfg.ReadOnly || cfg.SSLMode != pg.SSLMode {
		t.Fatal("saved PostgreSQL login lost its credentials, guard or SSL mode")
	}
	setFormInputValue(form, connFieldDatabase, "")
	cfg, err = buildServiceConnectionConfig(form)
	if err != nil {
		t.Fatal(err)
	}
	selected := connectionForDatabase(*cfg, "analytics")
	if !selected.ReadOnly || selected.SSLMode != pg.SSLMode || selected.Database != "analytics" ||
		serviceLoginID(pg, selected) != pg.ID || a.store.Connections[0] != pg {
		t.Fatal("browsing another database changed the saved profile or dropped its settings")
	}
	selected.ReadOnly = false
	if serviceLoginID(pg, selected) != "" {
		t.Fatal("a session with a different read-only policy still claimed the saved profile")
	}

	saved := form.GetFormItemByLabel(serviceLabelSavedLogin).(*tview.DropDown)
	saved.SetCurrentOption(2)
	cfg, err = buildServiceConnectionConfig(form)
	if err != nil || cfg.Type != my.Type || cfg.User != my.User || !cfg.ReadOnly || cfg.SSLMode != "" || form.GetFormItemIndex(connLabelSSLMode) >= 0 {
		t.Fatal("switching logins lost the MySQL guard or carried over PostgreSQL settings")
	}
	service.SetCurrentOption(1)
	cfg, err = buildServiceConnectionConfig(form)
	if err != nil || cfg.Password != "" || cfg.User != "postgres" || cfg.Port != "5432" || cfg.SSLMode != "disable" {
		t.Fatal("switching to manual PostgreSQL carried over the saved credentials")
	}
}

func TestServiceConnectBringsWorkspaceInFrontOfDashboard(t *testing.T) {
	a := &App{app: tview.NewApplication(), store: &config.Store{}}
	a.setupUI()
	a.showDashboard()
	a.pages.AddAndSwitchToPage("services", tview.NewTextView(), true)
	a.showConnectServiceModal()
	// Drive the shared asynchronous success path without needing a server.
	path := filepath.Join(t.TempDir(), "temporary.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	runServerFormAction(t, a, func() {
		a.openWorkspace(&config.ConnectionConfig{Type: config.SQLite, FilePath: path, Name: "temporary"}, serviceConnectionPage)
	})
	t.Cleanup(a.cleanup)
	if page, _ := a.pages.GetFrontPage(); page != "main" || a.app.GetFocus() != a.tables || a.db == nil {
		t.Fatalf("connected service opened %q with focus %T instead of the table sidebar", page, a.app.GetFocus())
	}
	for _, page := range []string{"dashboard", "services", serviceConnectionPage} {
		if a.pages.HasPage(page) {
			t.Errorf("stale %s page survived a successful connection", page)
		}
	}
}

func TestServiceInstallPackageUsesPlatformPackageNames(t *testing.T) {
	if got := serviceInstallPackage("PostgreSQL"); got != "postgresql" {
		t.Fatalf("PostgreSQL package = %q", got)
	}
	if got := serviceInstallPackage("MySQL"); got != "mysql-server" {
		t.Fatalf("MySQL package = %q", got)
	}
}

func TestServiceInstallHintAndUnavailableStatus(t *testing.T) {
	hint := serviceInstallHint("PostgreSQL")
	if !strings.Contains(hint, "Docker") || !strings.Contains(hint, "connect with C") {
		t.Fatalf("missing service hint hides external connection path: %q", hint)
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(hint, "Windows") || strings.Contains(hint, "sudo") || strings.Contains(hint, "apt") {
			t.Fatalf("Windows install hint = %q", hint)
		}
	} else if !strings.Contains(hint, "sudo apt install postgresql") {
		t.Fatalf("existing installation hint changed: %q", hint)
	}
	var rendered strings.Builder
	writeServiceSection(&rendered, &serviceInfo{name: "MySQL", probeError: "Access denied"})
	if !strings.Contains(rendered.String(), "Status unavailable") || !strings.Contains(rendered.String(), "Access denied") || strings.Contains(rendered.String(), "Not Installed") {
		t.Fatalf("failed probe mislabeled as missing server: %s", rendered.String())
	}
}

func TestUndetectedLocalServiceDoesNotClaimServerIsMissing(t *testing.T) {
	var rendered strings.Builder
	writeServiceSection(&rendered, &serviceInfo{name: "MySQL"})
	content := rendered.String()
	if strings.Contains(content, "Not Installed") {
		t.Fatalf("local detection claimed no database was installed: %s", content)
	}
	wantStatus := "Not detected locally"
	if runtime.GOOS == "windows" {
		wantStatus = "Not registered"
	}
	for _, want := range []string{wantStatus, "Docker", "connect with C"} {
		if !strings.Contains(content, want) {
			t.Fatalf("undetected service = %q, want %q", content, want)
		}
	}
}

func TestCompactServiceVersionKeepsDashboardOnOneLine(t *testing.T) {
	tests := []struct {
		service string
		raw     string
		want    string
	}{
		{"MySQL", "mysql  Ver 8.0.46-0ubuntu0.24.04.3 for Linux on x86_64 ((Ubuntu))", "MySQL 8.0.46-0ubuntu0.24.04.3"},
		{"MySQL", "mariadb  Ver 15.1 Distrib 10.11.14-MariaDB, for debian-linux-gnu", "MariaDB 10.11.14-MariaDB"},
		{"PostgreSQL", "psql (PostgreSQL) 18.4 (Ubuntu 18.4-1.pgdg24.04+1)", "PostgreSQL 18.4"},
	}
	for _, test := range tests {
		if got := compactServiceVersion(test.service, test.raw); got != test.want {
			t.Errorf("compactServiceVersion(%q, %q) = %q, want %q", test.service, test.raw, got, test.want)
		}
	}
}

func TestLocalServiceLoginsIncludesOnlyLocalServerConnections(t *testing.T) {
	store := &config.Store{Connections: []config.ConnectionConfig{
		{Name: "local mysql", Type: config.MySQL, Host: "localhost", User: "root", Password: "secret", Database: "shop"},
		{Name: "local postgres", Type: config.PostgreSQL, Host: "127.0.0.1", User: "app", Database: "appdb"},
		{Name: "remote", Type: config.MySQL, Host: "db.example.com", User: "app", Database: "prod"},
		{Name: "file", Type: config.SQLite, FilePath: "/tmp/app.db"},
	}}

	logins := localServiceLogins(store)
	if len(logins) != 2 || logins[0].Name != "local mysql" || logins[1].Name != "local postgres" {
		t.Fatalf("localServiceLogins() = %#v", logins)
	}
	if label := serviceLoginLabel(logins[0]); strings.Contains(label, "secret") {
		t.Fatalf("serviceLoginLabel() exposed password: %q", label)
	}
}

func TestLocalAuthenticationHintExplainsSudoBoundary(t *testing.T) {
	cfg := &config.ConnectionConfig{Type: config.MySQL, Host: "localhost"}
	hint := connectionHint(errors.New("access denied"), cfg)
	if !strings.Contains(hint, "database name is optional") || !strings.Contains(hint, "socket-only") || !strings.Contains(hint, "Do not use sudo") {
		t.Fatalf("connectionHint() = %q", hint)
	}
}
