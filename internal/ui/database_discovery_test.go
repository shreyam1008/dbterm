package ui

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

func newDatabaseDiscoveryTestForm(typeIndex int) *tview.Form {
	form := newConnectionTestForm(typeIndex)
	setFormInputValue(form, connFieldName, "")
	form.AddInputField(connLabelDSN, "", 72, nil, nil)
	form.AddInputField(connLabelHost, "localhost", 30, nil, nil)
	form.AddInputField(connLabelPort, "", 10, nil, nil)
	form.AddInputField(connLabelUser, "root", 30, nil, nil)
	form.AddPasswordField(connLabelPassword, "secret", 30, '*', nil)
	form.AddInputField(connLabelDatabase, "", 30, nil, nil)
	return form
}

func TestBuildDatabaseDiscoveryConfigMySQLAllowsBlankDatabase(t *testing.T) {
	form := newDatabaseDiscoveryTestForm(1)

	cfg, err := buildDatabaseDiscoveryConfig(form)
	if err != nil {
		t.Fatalf("buildDatabaseDiscoveryConfig returned error: %v", err)
	}
	if cfg.Type != config.MySQL || cfg.Port != "3306" || cfg.Database != "" {
		t.Fatalf("unexpected MySQL discovery config: %+v", cfg)
	}
}

func TestBuildDatabaseDiscoveryConfigPostgreSQLUsesMaintenanceDatabase(t *testing.T) {
	form := newDatabaseDiscoveryTestForm(0)

	cfg, err := buildDatabaseDiscoveryConfig(form)
	if err != nil {
		t.Fatalf("buildDatabaseDiscoveryConfig returned error: %v", err)
	}
	if cfg.Type != config.PostgreSQL || cfg.Port != "5432" || cfg.Database != "postgres" {
		t.Fatalf("unexpected PostgreSQL discovery config: %+v", cfg)
	}
}

func TestDiscoveredDatabaseKeepsSignificantSpacesAndLeadingSlash(t *testing.T) {
	names := []string{"orders", " orders ", "/orders"}
	if got := databasesWithCurrentFirst(names, " orders "); !slices.Equal(got, []string{" orders ", "orders", "/orders"}) {
		t.Fatalf("database picker combined distinct names: %q", got)
	}
	base := config.ConnectionConfig{Type: config.PostgreSQL, Name: "local"}
	for _, name := range names {
		form := newDatabaseDiscoveryTestForm(0)
		applyDiscoveredDatabase(form, &base, name)
		saved := (&App{}).buildConfigFromForm(form)
		if saved == nil || connectionForDatabase(base, name).Database != name || newConnectionForDatabase(base, name).Database != name {
			t.Fatalf("picker changed %q", name)
		}
		u, err := url.Parse(saved.BuildConnString())
		if err != nil || u.Path != "/"+name || restoreConfirmationValue(*saved) != name {
			t.Fatalf("wrong connection or restore target for %q", name)
		}
	}
}

func TestBuildDatabaseDiscoveryConfigUsesDSNCredentials(t *testing.T) {
	form := newDatabaseDiscoveryTestForm(1)
	setFormInputValue(form, connFieldDSN, "admin:dsn-secret@tcp(mysql.example.com:3307)/old_database")

	cfg, err := buildDatabaseDiscoveryConfig(form)
	if err != nil {
		t.Fatalf("buildDatabaseDiscoveryConfig returned error: %v", err)
	}
	if cfg.Host != "mysql.example.com" || cfg.Port != "3307" || cfg.User != "admin" || cfg.Password != "dsn-secret" {
		t.Fatalf("discovery did not use DSN credentials: %+v", cfg)
	}
	if cfg.Database != "" {
		t.Fatalf("MySQL discovery database = %q, want server-level connection", cfg.Database)
	}
}

func TestDiscoveredDatabaseFillsNameWithoutRebuildingDSN(t *testing.T) {
	form := newDatabaseDiscoveryTestForm(1)
	setFormInputValue(form, connFieldDSN, "reader@tcp(localhost:3307)/old_database?tls=false")
	discoveryCfg, err := buildDatabaseDiscoveryConfig(form)
	if err != nil {
		t.Fatal(err)
	}
	if formInputValue(form, connFieldDSN) != "" || formInputValue(form, connFieldDatabase) != "old_database" {
		t.Fatal("Find DBs should consume the DSN without putting its server-level database into the form")
	}

	setFormInputValue(form, connFieldPassword, "  edited secret  ")
	applyDiscoveredDatabase(form, discoveryCfg, "orders")

	if got := formInputValue(form, connFieldDatabase); got != "orders" {
		t.Fatalf("database field = %q, want orders", got)
	}
	if got := formInputValue(form, connFieldName); got != "orders" {
		t.Fatalf("blank connection name was not filled from selected database: %q", got)
	}
	if formInputValue(form, connFieldDSN) != "" {
		t.Fatal("selection recreated the connection string")
	}
	saved := (&App{}).buildConfigFromForm(form)
	if saved == nil || saved.User != "reader" || saved.Port != "3307" || saved.Database != "orders" || saved.Password != "  edited secret  " {
		t.Fatal("saving after discovery lost the selected database or edited credentials")
	}
}

func TestParseDSNImportsOnceAndKeepsPasswordMasked(t *testing.T) {
	a := &App{app: tview.NewApplication(), pages: tview.NewPages()}
	screen := tcell.NewSimulationScreen("UTF-8")
	a.app.SetRoot(a.pages, true).SetScreen(screen)
	t.Cleanup(screen.Fini)
	screen.SetSize(120, 40)
	form := a.showPrefilledConnectionForm(&config.ConnectionConfig{
		Type: config.PostgreSQL, Name: "Reports", ReadOnly: true,
	}, "")
	setFocus := func(p tview.Primitive) { a.app.SetFocus(p) }
	dsn := form.GetFormItemByLabel(connLabelDSN).(*tview.InputField)
	a.app.SetFocus(dsn)
	a.app.ForceDraw()
	a.pages.PasteHandler()("postgres://alice:private%20value@[::1]/old?sslmode=require", setFocus)
	if dsn.GetText() == "" {
		t.Fatal("paste did not reach the connection string field")
	}
	assertMasked := func() {
		t.Helper()
		a.app.ForceDraw()
		rendered := backupSimulationScreenText(screen)
		if !strings.Contains(rendered, connLabelDSN) || strings.Contains(rendered, "private") {
			t.Fatal("the connection form was missing or showed a secret in clear text")
		}
	}
	assertMasked()
	form.GetButton(form.GetButtonIndex("Parse DSN")).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), setFocus)
	if a.app.GetFocus() != form.GetFormItemByLabel(connLabelHost) || dsn.GetText() != "" || formInputValue(form, connFieldPassword) != "private value" ||
		formInputValue(form, connFieldHost) != "::1" || formInputValue(form, connFieldSSLMode) != "require" {
		t.Fatal("Parse DSN did not transfer the URL into the editable fields")
	}
	assertMasked()

	setFormInputValue(form, connFieldHost, "db.example.com")
	setFormInputValue(form, connFieldPort, "5544")
	setFormInputValue(form, connFieldUser, "bob")
	setFormInputValue(form, connFieldPassword, "  private edit  ")
	setFormInputValue(form, connFieldSSLMode, "verify-full")
	setFormInputValue(form, connFieldDatabase, "")
	discovery, err := buildDatabaseDiscoveryConfig(form)
	if err != nil {
		t.Fatal(err)
	}
	if discovery.User != "bob" || discovery.Password != "  private edit  " || discovery.Database != "postgres" ||
		discovery.Host != "db.example.com" || discovery.Port != "5544" || discovery.SSLMode != "verify-full" || !discovery.ReadOnly {
		t.Fatal("Find DBs replayed the imported URL over the edits")
	}
	a.showConnectionDatabasePicker(form, discovery, []string{"orders"})
	a.app.ForceDraw()
	a.pages.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), setFocus)
	assertMasked()
	cfg := a.buildConfigFromForm(form)
	if cfg == nil || dsn.GetText() != "" || cfg.Database != "orders" || cfg.Name != "Reports" ||
		cfg.User != discovery.User || cfg.Password != discovery.Password || cfg.SSLMode != discovery.SSLMode || !cfg.ReadOnly {
		t.Fatal("selecting and saving a database replaced the edited fields")
	}
}

func TestReopeningSavedLoginPreservesNonstandardPort(t *testing.T) {
	for engine, port := range map[config.DBType]string{config.PostgreSQL: "3306", config.MySQL: "5432"} {
		a := &App{app: tview.NewApplication(), pages: tview.NewPages()}
		login := config.ConnectionConfig{Type: engine, Port: port, Name: "forwarded", Host: "localhost", User: "reader"}
		form := a.showConnectionFormWithInitial(&login, nil, nil, "")
		if got := a.buildConfigFromForm(form); got == nil || got.Port != port {
			t.Fatalf("%s: editing a forwarded login changed its port", engine)
		}
	}
}

func TestBuildConfigImportsPostgresDSNOnce(t *testing.T) {
	a := &App{app: tview.NewApplication(), pages: tview.NewPages()}
	form := a.showConnectionFormWithInitial(nil, nil, nil, "")
	setFormInputValue(form, connFieldName, "reports")
	setFormInputValue(form, connFieldDSN, `host=pg user=reader password='  a\'b  ' dbname=one sslmode=verify-ca`)
	first := a.buildConfigFromForm(form)
	if first == nil || first.Password != "  a'b  " || first.SSLMode != "verify-ca" || formInputValue(form, connFieldDSN) != "" {
		t.Fatal("implicit import lost credential whitespace or SSL settings")
	}
	setFormInputValue(form, connFieldPassword, "")
	setFormInputValue(form, connFieldDatabase, "two")
	next := a.buildConfigFromForm(form)
	if next == nil || next.Password != "" || next.Database != "two" || next.SSLMode != "verify-ca" {
		t.Fatal("a second form submission restored the old DSN values")
	}
}

func TestMySQLImportKeepsQueryCharactersInPassword(t *testing.T) {
	original := config.ConnectionConfig{
		Type: config.MySQL, User: "reader", Password: "  x/y?tls=true&strict=true@  ",
		Host: "::1", Port: "3310", Database: "orders",
	}
	parsed, err := parseConnectionString(original.Type, original.BuildConnString())
	if err != nil || *parsed != original {
		t.Fatal("MySQL import mistook part of the password for a transport option")
	}
}

func TestDSNRejectsLossyTransportsWithoutEchoingCredentials(t *testing.T) {
	for _, tt := range []struct {
		name   string
		engine int
		dsn    string
	}{
		{"MySQL socket", 1, "reader:private@unix(/tmp/mysql.sock)/db"},
		{"MySQL IPv4 only", 1, "reader:private@tcp4(localhost:3306)/db"},
		{"MySQL TLS", 1, "reader:private@tcp(localhost:3306)/db?tls=true"},
		{"MySQL preferred TLS", 1, "reader:private@tcp(localhost:3306)/db?tls=preferred"},
		{"MySQL unverified TLS", 1, "reader:private@tcp(localhost:3306)/db?tls=skip-verify"},
		{"MySQL unknown TLS", 1, "reader@tcp(localhost:3306)/db?tls=private"},
		{"MySQL conflicting TLS options", 1, "reader:private@tcp(localhost:3306)/db?tls=true&tls=false"},
		{"MySQL removed option", 1, "reader:private@tcp(localhost:3306)/db?strict=true"},
		{"PostgreSQL key", 0, "host=db user=reader password=private sslmode=require sslkey=/key"},
		{"PostgreSQL root CA", 0, "postgres://reader:private@db/app?sslrootcert=system"},
		{"PostgreSQL socket", 0, "postgres:///app?user=reader&password=private&host=%2Ftmp"},
		{"PostgreSQL multiple hosts", 0, "host=db,other user=reader password=private"},
		{"PostgreSQL invalid URL", 0, "postgres://reader:private@db:bad-port/app"},
		{"PostgreSQL invalid SSL encoding", 0, "postgres://reader:private@db/app?sslmode=%invalid"},
		{"PostgreSQL invalid SSL mode", 0, "postgres://reader:private@db/app?sslmode=required"},
		{"PostgreSQL conflicting SSL modes", 0, "host=db user=reader password=private sslmode=require sslmode=disable"},
		{"PostgreSQL conflicting targets", 0, "host=db user=reader password=private dbname=one database=two"},
		{"PostgreSQL incomplete quoting", 0, "host=db user=reader password='private sslmode=require"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form := newDatabaseDiscoveryTestForm(tt.engine)
			setFormInputValue(form, connFieldDSN, tt.dsn)
			if cfg, err := buildDatabaseDiscoveryConfig(form); err == nil || cfg != nil || strings.Contains(err.Error(), "private") {
				t.Fatal("unsafe import succeeded or revealed a credential")
			}
			if formInputValue(form, connFieldDSN) != tt.dsn || formInputValue(form, connFieldUser) != "root" ||
				formInputValue(form, connFieldPassword) != "secret" {
				t.Fatal("a failed import changed the form")
			}
		})
	}
}

// Run the action in a single UI turn, then drain the worker's QueueUpdateDraw
// before inspecting the final page. No terminal input or real screen is needed.
func runServerFormAction(t *testing.T, a *App, action func()) {
	t.Helper()
	a.app.SetRoot(a.pages, true).SetScreen(tcell.NewSimulationScreen("UTF-8"))
	done := make(chan error, 1)
	go func() { done <- a.app.Run() }()
	defer func() {
		a.app.Stop()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}()
	drawn := make(chan struct{}, 1)
	a.app.QueueUpdate(func() {
		action()
		a.app.SetAfterDrawFunc(func(tcell.Screen) {
			select {
			case drawn <- struct{}{}:
			default:
			}
		})
	})
	select {
	case <-drawn:
	case <-time.After(5 * time.Second):
		t.Fatal("server worker did not return to the UI")
	}
}

func TestServerSaveAndConnectCancelReturnsToFreshDashboard(t *testing.T) {
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	t.Setenv("DBTERM_STATE_DIR", t.TempDir())
	a := &App{app: tview.NewApplication(), pages: tview.NewPages(), store: &config.Store{}, settings: config.DefaultSettings()}
	a.settings.DashboardHealthChecks = "manual"
	a.showDashboard()
	// An out-of-range port cannot connect to any service, even if the worker
	// reaches the driver before the Escape event cancels discovery.
	form := a.showPrefilledConnectionForm(&config.ConnectionConfig{
		Name: "Analytics", Type: config.MySQL, Host: "127.0.0.1", Port: "65536", User: "reader", ReadOnly: true,
	}, "")
	runServerFormAction(t, a, func() {
		setFocus := func(p tview.Primitive) { a.app.SetFocus(p) }
		form.GetButton(0).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), setFocus)
		if page, _ := a.pages.GetFrontPage(); page != "loading" {
			t.Errorf("Save & Connect opened %q instead of discovery", page)
			return
		}
		a.pages.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, 0), setFocus)
	})
	list, ok := a.app.GetFocus().(*tview.List)
	if page, _ := a.pages.GetFrontPage(); page != "dashboard" || !ok || list.GetItemCount() != 1 {
		t.Fatalf("cancel returned to %q with focus %T instead of the saved connections", page, a.app.GetFocus())
	}
	if label, _ := list.GetItemText(0); !strings.Contains(label, "Analytics") || a.pages.HasPage("connectModal") {
		t.Fatal("cancel returned to the stale Quick Start dashboard")
	}
}

func TestBuildDatabaseDiscoveryConfigRejectsUnsupportedType(t *testing.T) {
	form := newDatabaseDiscoveryTestForm(2)
	_, err := buildDatabaseDiscoveryConfig(form)
	if err == nil || !strings.Contains(err.Error(), "MySQL and PostgreSQL") {
		t.Fatalf("unsupported discovery error = %v", err)
	}
}

func TestDatabasesWithCurrentFirst(t *testing.T) {
	got := databasesWithCurrentFirst([]string{"analytics", "orders", "analytics", ""}, "orders")
	want := []string{"orders", "analytics"}
	if len(got) != len(want) {
		t.Fatalf("databasesWithCurrentFirst() = %q, want %q", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("databasesWithCurrentFirst() = %q, want %q", got, want)
		}
	}
}

func TestNewConnectionForDatabasePreservesServerSettings(t *testing.T) {
	base := config.ConnectionConfig{
		ID: "saved-id", Name: "Production", Type: config.PostgreSQL,
		Host: "pg.example.com", Port: "5432", User: "alice", Password: "secret",
		Database: "orders", SSLMode: "require", ReadOnly: true, LastUsed: "yesterday", Active: true,
	}
	got := newConnectionForDatabase(base, "analytics")
	if got.ID != "" || got.LastUsed != "" || got.Active {
		t.Fatalf("new connection retained saved identity/state: %+v", got)
	}
	if got.Name != "Production / analytics" || got.Database != "analytics" {
		t.Fatalf("new connection identity = %q / %q", got.Name, got.Database)
	}
	if got.Host != base.Host || got.Port != base.Port || got.User != base.User || got.Password != base.Password || got.SSLMode != base.SSLMode || !got.ReadOnly {
		t.Fatalf("new connection did not preserve server settings: %+v", got)
	}
}

func TestConnectionForDatabaseReusesOneServerProfile(t *testing.T) {
	base := config.ConnectionConfig{
		ID: "server-id", Name: "Production server", Type: config.PostgreSQL,
		Host: "pg.example.com", Port: "5432", User: "alice", Password: "secret",
		SSLMode: "require", ReadOnly: true,
	}
	selected := connectionForDatabase(base, "analytics")
	if selected.ID != base.ID || selected.Database != "analytics" || selected.Name != "analytics" {
		t.Fatalf("selected database identity = %+v", selected)
	}
	if selected.Host != base.Host || selected.User != base.User || selected.Password != base.Password || selected.SSLMode != base.SSLMode || !selected.ReadOnly {
		t.Fatalf("selected database did not reuse the server login: %+v", selected)
	}
	if base.Database != "" {
		t.Fatalf("selecting a database mutated the saved server profile: %+v", base)
	}
}

func TestSavedDatabaseIndexUsesSameServerLogin(t *testing.T) {
	base := config.ConnectionConfig{Type: config.MySQL, Host: "db.example.com", Port: "3306", User: "alice", Database: "orders"}
	connections := []config.ConnectionConfig{
		{Type: config.MySQL, Host: "db.example.com", Port: "3306", User: "bob", Database: "analytics"},
		{Type: config.MySQL, Host: "DB.EXAMPLE.COM", Port: "3306", User: "alice", Database: "analytics"},
	}
	if got := savedDatabaseIndex(connections, base, "analytics"); got != 1 {
		t.Fatalf("savedDatabaseIndex() = %d, want 1", got)
	}
}

func TestNewConnectionInSameScopeClearsOnlyDatabaseIdentity(t *testing.T) {
	d1 := newConnectionInSameScope(config.ConnectionConfig{
		ID: "one", Name: "D1 Orders", Type: config.CloudflareD1,
		AccountID: "account", DatabaseID: "orders-id", AuthToken: "token", ReadOnly: true,
	})
	if d1.ID != "" || d1.Name != "" || d1.DatabaseID != "" || d1.AccountID != "account" || d1.AuthToken != "token" || !d1.ReadOnly {
		t.Fatalf("D1 scope prefill = %+v", d1)
	}
}
