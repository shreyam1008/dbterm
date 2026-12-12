package ui

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	mysql "github.com/go-sql-driver/mysql"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
)

func (a *App) activateConnection(db *sql.DB, cfg *config.ConnectionConfig) {
	a.cleanup()
	a.db = db
	a.dbType = cfg.Type
	a.dbName = cfg.Name
	a.activeConn = cloneConnectionConfig(cfg)
	if cfg.Type == config.DuckDB {
		a.activeConn.ReadOnly = true
	}
	if a.store != nil {
		if index := a.store.ConnectionIndex(cfg.ID); index >= 0 {
			a.activeProfile = cloneConnectionConfig(&a.store.Connections[index])
		}
	}
	a.restoreQueryDraft(cfg)
}

// Every store mutation reloads the whole file. Compare with the login captured
// at activation, not the potentially newer snapshot already in the store.
// The session itself may be browsing a different database on that server.
func (a *App) reconcileSavedConnection() {
	if a.activeProfile == nil || a.activeConn == nil {
		return
	}
	index := a.store.ConnectionIndex(a.activeProfile.ID)
	if index < 0 {
		a.cleanup()
		return
	}
	previous, saved := *a.activeProfile, a.store.Connections[index]
	previous.Name, previous.Active, previous.LastUsed, previous.ReadOnly = saved.Name, saved.Active, saved.LastUsed, saved.ReadOnly
	if saved.Type == config.PostgreSQL || saved.Type == config.MySQL {
		// The default is for the next connection. Changing it must neither
		// retarget nor discard the database already open on this login.
		previous.Database = saved.Database
	}
	if previous != saved || (saved.Type == config.SQLite && saved.ReadOnly && !a.activeConn.ReadOnly) {
		a.cleanup()
		return
	}
	if *a.activeProfile == saved {
		return
	}
	if saved.ReadOnly {
		a.activeConn.ReadOnly = true
	}
	if a.activeConn.Name == a.activeProfile.Name {
		a.activeConn.Name, a.dbName = saved.Name, saved.Name
	}
	*a.activeProfile = saved
	a.updateStatusBar("", a.currentResultRowCount())
}

func cloneConnectionConfig(cfg *config.ConnectionConfig) *config.ConnectionConfig {
	if cfg == nil {
		return nil
	}
	copyCfg := *cfg
	return &copyCfg
}

const (
	connLabelName        = "Name (*)"
	connLabelType        = "Type (*) " + iconDropdown
	connLabelReadOnly    = "Read-Only Guard (not DB-enforced)"
	connLabelSQLiteGuard = "Open file read-only"
	connLabelDSN         = "Connection String (import once)"
	connLabelHost        = "Host"
	connLabelPort        = "Port"
	connLabelUser        = "User"
	connLabelPassword    = "Password"
	connLabelDatabase    = "Default Database (optional)"
	connLabelSSLMode     = "SSL Mode (PostgreSQL)"
	connLabelFilePath    = "File Path (SQLite)"
	connLabelDuckPath    = "File Path (DuckDB)"
	connLabelAuthToken   = "Auth Token"
	connLabelAccountID   = "Account ID"
	connLabelDatabaseID  = "Database ID (UUID)"
)

type connectFieldKey string

const (
	connFieldName       connectFieldKey = "name"
	connFieldType       connectFieldKey = "type"
	connFieldReadOnly   connectFieldKey = "read_only"
	connFieldDSN        connectFieldKey = "dsn"
	connFieldHost       connectFieldKey = "host"
	connFieldPort       connectFieldKey = "port"
	connFieldUser       connectFieldKey = "user"
	connFieldPassword   connectFieldKey = "password"
	connFieldDatabase   connectFieldKey = "database"
	connFieldSSLMode    connectFieldKey = "ssl_mode"
	connFieldFilePath   connectFieldKey = "file_path"
	connFieldAuthToken  connectFieldKey = "auth_token"
	connFieldAccountID  connectFieldKey = "account_id"
	connFieldDatabaseID connectFieldKey = "database_id"
)

var connectFieldLabels = map[connectFieldKey]string{
	connFieldName:       connLabelName,
	connFieldType:       connLabelType,
	connFieldReadOnly:   connLabelReadOnly,
	connFieldDSN:        connLabelDSN,
	connFieldHost:       connLabelHost,
	connFieldPort:       connLabelPort,
	connFieldUser:       connLabelUser,
	connFieldPassword:   connLabelPassword,
	connFieldDatabase:   connLabelDatabase,
	connFieldSSLMode:    connLabelSSLMode,
	connFieldFilePath:   connLabelFilePath,
	connFieldAuthToken:  connLabelAuthToken,
	connFieldAccountID:  connLabelAccountID,
	connFieldDatabaseID: connLabelDatabaseID,
}

var dynamicConnectFields = []connectFieldKey{
	connFieldDSN,
	connFieldHost,
	connFieldPort,
	connFieldUser,
	connFieldPassword,
	connFieldDatabase,
	connFieldSSLMode,
	connFieldFilePath,
	connFieldAuthToken,
	connFieldAccountID,
	connFieldDatabaseID,
}

func connectFieldLabel(key connectFieldKey) string {
	return connectFieldLabels[key]
}

type connectionSaveContinuation struct {
	title                   string
	buttonLabel             string
	requireSpecificDatabase bool
	onSaved                 func(config.ConnectionConfig)
	returnFocus             tview.Primitive
}

// showConnectionForm displays the standard form for creating or editing a
// connection from Dashboard.
func (a *App) showConnectionForm(editConn *config.ConnectionConfig) {
	a.showConnectionFormWithInitial(editConn, nil, nil, "")
}

// showNewConnectionForBackup keeps the user's backup intent while they add a
// connection. Scheduled jobs must reference a saved connection so the
// background agent can resolve it after the interactive TUI exits.
func (a *App) showNewConnectionForBackup(onSaved func(config.ConnectionConfig)) *tview.Form {
	return a.showConnectionFormWithInitial(nil, &connectionSaveContinuation{
		title:                   fmt.Sprintf(" %s Add Database for Backup ", iconConnect),
		buttonLabel:             "Save & Continue",
		requireSpecificDatabase: true,
		onSaved:                 onSaved,
		returnFocus:             a.app.GetFocus(),
	}, nil, "")
}

// showPrefilledConnectionForm creates a distinct saved connection while
// retaining the selected server's credentials and transport settings.
func (a *App) showPrefilledConnectionForm(prefill *config.ConnectionConfig, title string) *tview.Form {
	return a.showConnectionFormWithInitial(nil, nil, prefill, title)
}

func (a *App) showSQLiteConnectionForm() {
	a.showPrefilledConnectionForm(&config.ConnectionConfig{Type: config.SQLite, ReadOnly: true}, " Connect a SQLite file ")
}

func (a *App) showConnectionFormWithInitial(editConn *config.ConnectionConfig, continuation *connectionSaveContinuation, prefill *config.ConnectionConfig, titleOverride string) *tview.Form {
	initialConn := editConn
	if initialConn == nil {
		initialConn = prefill
	}

	form := tview.NewForm()

	dbTypes := []string{"PostgreSQL", "MySQL", "SQLite", "Turso", "Cloudflare D1"}
	if database.DuckDBAvailable || (initialConn != nil && initialConn.Type == config.DuckDB) {
		dbTypes = append(dbTypes, "DuckDB")
	}
	initialType := 0
	nameDefault := ""
	hostDefault, portDefault, userDefault, passDefault, dbDefault, fileDefault := "localhost", "5432", "", "", "", ""
	sslModeDefault := ""
	readOnlyDefault := false
	authTokenDefault, accountIDDefault, dbIDDefault := "", "", ""
	if initialConn != nil {
		nameDefault = initialConn.Name
		switch initialConn.Type {
		case config.MySQL:
			initialType = 1
		case config.SQLite:
			initialType = 2
		case config.Turso:
			initialType = 3
		case config.CloudflareD1:
			initialType = 4
		case config.DuckDB:
			initialType = 5
		}
		hostDefault = initialConn.Host
		portDefault = initialConn.Port
		userDefault = initialConn.User
		passDefault = initialConn.Password
		dbDefault = initialConn.Database
		sslModeDefault = initialConn.SSLMode
		fileDefault = initialConn.FilePath
		readOnlyDefault = initialConn.ReadOnly
		authTokenDefault = initialConn.AuthToken
		accountIDDefault = initialConn.AccountID
		dbIDDefault = initialConn.DatabaseID
	}

	form.AddInputField(connLabelName, nameDefault, 30, nil, nil)
	form.AddDropDown(connLabelType, dbTypes, initialType, nil)
	form.AddCheckbox(connLabelReadOnly, readOnlyDefault, nil)
	guard := form.GetFormItemByLabel(connLabelReadOnly).(*tview.Checkbox)

	fieldValues := map[connectFieldKey]string{
		connFieldHost:       hostDefault,
		connFieldPort:       portDefault,
		connFieldUser:       userDefault,
		connFieldPassword:   passDefault,
		connFieldDatabase:   dbDefault,
		connFieldSSLMode:    sslModeDefault,
		connFieldFilePath:   fileDefault,
		connFieldAuthToken:  authTokenDefault,
		connFieldAccountID:  accountIDDefault,
		connFieldDatabaseID: dbIDDefault,
	}

	removeDynamicFields := func() {
		if idx := form.GetFormItemIndex(connLabelDuckPath); idx >= 0 {
			fieldValues[connFieldFilePath] = formInputValueByLabel(form, connLabelDuckPath)
			form.RemoveFormItem(idx)
		}
		// Preserve latest typed values before rebuilding type-specific fields.
		for _, key := range dynamicConnectFields {
			if form.GetFormItemIndex(connectFieldLabel(key)) >= 0 {
				fieldValues[key] = formInputValue(form, key)
			}
		}
		for _, key := range dynamicConnectFields {
			idx := form.GetFormItemIndex(connectFieldLabel(key))
			if idx >= 0 {
				form.RemoveFormItem(idx)
			}
		}
	}

	addNetworkFields := func(typeName string) {
		form.AddPasswordField(connLabelDSN, fieldValues[connFieldDSN], 0, '*', nil)
		form.AddInputField(connLabelHost, fieldValues[connFieldHost], 30, nil, nil)
		form.AddInputField(connLabelPort, fieldValues[connFieldPort], 10, nil, nil)
		form.AddInputField(connLabelUser, fieldValues[connFieldUser], 30, nil, nil)
		form.AddPasswordField(connLabelPassword, fieldValues[connFieldPassword], 30, '*', nil)
		form.AddInputField(connLabelDatabase, fieldValues[connFieldDatabase], 30, nil, nil)
		if typeName == "PostgreSQL" {
			form.AddInputField(connLabelSSLMode, fieldValues[connFieldSSLMode], 18, nil, nil)
		}
	}

	addSQLiteFields := func() {
		form.AddInputField(connLabelFilePath, fieldValues[connFieldFilePath], 0, nil, nil)
	}

	addTursoFields := func() {
		// Re-use 'Host' for the Database URL
		form.AddInputField(connLabelHost, fieldValues[connFieldHost], 0, nil, nil)
		form.AddPasswordField(connLabelAuthToken, fieldValues[connFieldAuthToken], 0, '*', nil)
	}

	addD1Fields := func() {
		form.AddInputField(connLabelAccountID, fieldValues[connFieldAccountID], 40, nil, nil)
		form.AddInputField(connLabelDatabaseID, fieldValues[connFieldDatabaseID], 40, nil, nil)
		form.AddPasswordField(connLabelAuthToken, fieldValues[connFieldAuthToken], 0, '*', nil)
	}

	_, initialTypeName := form.GetFormItemByLabel(connLabelType).(*tview.DropDown).GetCurrentOption()
	currentTypeName := initialTypeName
	sqliteGuard, otherGuard := true, readOnlyDefault
	if initialTypeName == "SQLite" {
		sqliteGuard = readOnlyDefault
	}

	var footer *tview.TextView
	updateFooter := func() {
		if footer == nil {
			return
		}
		modalW, _ := a.modalSize(56, 88, 18, 28)
		footer.SetText(connectFooterText(modalW, dbTypeFromName(currentTypeName)))
	}

	applyFieldsForType := func(typeName string) {
		removeDynamicFields()
		previousType := currentTypeName
		if previousType == "SQLite" {
			sqliteGuard = guard.IsChecked()
		} else if previousType != "DuckDB" {
			otherGuard = guard.IsChecked()
		}
		currentTypeName = typeName
		guard.SetLabel(connLabelReadOnly).SetChecked(otherGuard)
		guard.SetDisabled(typeName == "DuckDB")
		switch typeName {
		case "DuckDB":
			guard.SetLabel(connLabelSQLiteGuard).SetChecked(true)
			form.AddInputField(connLabelDuckPath, fieldValues[connFieldFilePath], 0, nil, nil)
		case "SQLite":
			guard.SetLabel(connLabelSQLiteGuard).SetChecked(sqliteGuard)
			addSQLiteFields()
		case "Turso":
			addTursoFields()
		case "Cloudflare D1":
			addD1Fields()
		default:
			// Only translate a default when switching engines. A saved or
			// imported endpoint may intentionally use the other default port.
			switch typeName {
			case "PostgreSQL":
				if fieldValues[connFieldPort] == "" || (previousType == "MySQL" && fieldValues[connFieldPort] == "3306") {
					fieldValues[connFieldPort] = "5432"
				}
			case "MySQL":
				if fieldValues[connFieldPort] == "" || (previousType == "PostgreSQL" && fieldValues[connFieldPort] == "5432") {
					fieldValues[connFieldPort] = "3306"
				}
			}
			addNetworkFields(typeName)
		}
		updateFooter()
	}

	applyFieldsForType(initialTypeName)

	// ── Buttons ──
	const updateAndConnect = "Update & Connect"
	editTitle := fmt.Sprintf(" ✎ Edit %s ", iconConnect)
	title := fmt.Sprintf(" %s New Connection ", iconConnect)
	btnLabel := "Save & Connect"
	if strings.TrimSpace(titleOverride) != "" {
		title = titleOverride
	}
	if editConn != nil {
		title = editTitle
		btnLabel = updateAndConnect
	}

	profileSaved := false
	if continuation != nil {
		if strings.TrimSpace(continuation.title) != "" {
			title = continuation.title
		}
		if strings.TrimSpace(continuation.buttonLabel) != "" {
			btnLabel = continuation.buttonLabel
		}
		form.AddButton(btnLabel, func() {
			cfg := a.buildConfigFromForm(form)
			if cfg == nil {
				return
			}
			if continuation.requireSpecificDatabase && connectionNeedsDatabaseChoice(*cfg) {
				a.ShowAlert(fmt.Sprintf("%s Backups need one specific database.\n\nUse Find DBs and choose the database to back up.", iconInfo), "connectModal")
				return
			}
			if err := a.store.Add(*cfg); err != nil {
				a.ShowAlert(fmt.Sprintf("%s Could not save connection:\n\n%v", iconWarn, err), "connectModal")
				return
			}
			a.reconcileSavedConnection()
			saved := a.store.Connections[len(a.store.Connections)-1]
			a.pages.RemovePage("connectModal")
			if continuation.onSaved != nil {
				continuation.onSaved(saved)
			}
		})
	} else {
		saveProfile := func() *config.ConnectionConfig {
			cfg := a.buildConfigFromForm(form)
			if cfg == nil {
				return nil
			}

			var index int
			if editConn != nil {
				savedIndex, err := a.store.Update(*editConn, *cfg)
				if err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not update connection:\n\n%s", iconWarn, tview.Escape(err.Error())), "connectModal")
					return nil
				}
				index = savedIndex
			} else {
				if err := a.store.Add(*cfg); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not save connection:\n\n%s", iconWarn, tview.Escape(err.Error())), "connectModal")
					return nil
				}
				index = len(a.store.Connections) - 1
				form.SetTitle(editTitle)
				form.GetButton(0).SetLabel(updateAndConnect)
			}
			saved := a.store.Connections[index]
			a.dashboardSelection = saved.ID
			a.reconcileSavedConnection()
			// Retain the persisted profile as the base of every subsequent
			// edit, including when the first connection attempt fails.
			editConn = &saved
			profileSaved = true
			return editConn
		}
		form.AddButton(btnLabel, func() {
			if saved := saveProfile(); saved != nil {
				a.connectWithConfig(saved)
			}
		})
		form.AddButton("Save Only", func() {
			if saveProfile() == nil {
				return
			}
			a.pages.RemovePage("connectModal")
			a.pages.RemovePage("dashboard")
			a.showDashboard()
		})
	}

	test := func() {
		cfg := a.buildConfigFromForm(form)
		if cfg == nil {
			return
		}
		a.testConnection(cfg)
	}

	parseDSN := func() {
		if _, err := a.applyConnectionStringToForm(form); err != nil {
			a.ShowAlert(fmt.Sprintf("%s Could not parse connection string:\n\n%v", iconWarn, err), "connectModal")
			return
		}
		form.SetFocus(form.GetFormItemIndex(connLabelHost))
		a.app.SetFocus(form)
	}

	closeForm := func() {
		a.pages.RemovePage("connectModal")
		if continuation != nil && continuation.returnFocus != nil {
			a.app.SetFocus(continuation.returnFocus)
			return
		}
		front, _ := a.pages.GetFrontPage()
		if front == "" || (front == "dashboard" && profileSaved) {
			a.showDashboard()
		}
	}
	modalW, modalH := a.modalSize(56, 88, 18, 28)
	saveButtons := form.GetButtonCount()
	setActions := func(engine string) {
		for form.GetButtonCount() > saveButtons {
			form.RemoveButton(saveButtons)
		}
		network := engine == "PostgreSQL" || engine == "MySQL"
		if network {
			form.AddButton("Find DBs", func() { a.discoverConnectionDatabases(form) })
		}
		form.AddButton("Test", test)
		if network {
			form.AddButton("Parse DSN", parseDSN)
		}
		// Form clips the last button instead of wrapping it. Esc is always
		// available and shown in the footer, even on the narrow layout.
		if !network || modalW >= 86 {
			form.AddButton("Cancel", closeForm)
		}
	}
	typeDropDown := form.GetFormItemByLabel(connLabelType).(*tview.DropDown)
	typeDropDown.SetSelectedFunc(func(option string, _ int) {
		applyFieldsForType(option)
		setActions(option)
	})
	setActions(initialTypeName)

	form.SetBorder(true).SetTitle(title).SetTitleColor(mauve).SetBorderColor(surface1)
	form.SetFieldBackgroundColor(mantle).
		SetButtonBackgroundColor(surface1).
		SetButtonTextColor(green).
		SetLabelColor(text)

	// ── Footer ──
	footer = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	updateFooter()

	formWithFooter := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(form, 0, 1, true).
		AddItem(footer, 1, 0, false)

	// Esc to cancel
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			closeForm()
			return nil
		}
		return event
	})

	connectModal := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(formWithFooter, 1, 1, 1, 1, 0, 0, true)

	a.pages.AddPage("connectModal", connectModal, true, true)
	a.app.SetFocus(form)
	return form
}

func connectionNeedsDatabaseChoice(connection config.ConnectionConfig) bool {
	return (connection.Type == config.PostgreSQL || connection.Type == config.MySQL) && connection.Database == ""
}

// testConnection tries to connect and shows a result toast
func (a *App) testConnection(cfg *config.ConnectionConfig) {
	if cfg.Type == config.SQLite {
		cfg = cloneConnectionConfig(cfg)
		cfg.ReadOnly = true
	}
	loadingToken := a.showLoadingModal(fmt.Sprintf("Testing %s connection...", cfg.TypeLabel()))

	go func() {
		db, err := database.Connect(cfg)
		if db != nil {
			db.Close()
		}

		a.app.QueueUpdateDraw(func() {
			if !a.finishLoadingModal(loadingToken) {
				return
			}
			if err != nil {
				a.ShowAlert(fmt.Sprintf("%s Connection failed\n\n%s\n\n%s", iconFail,
					tview.Escape(err.Error()), tview.Escape(connectionHint(err, cfg))), "connectModal")
				return
			}
			a.ShowAlert(fmt.Sprintf("%s Connection successful\n\n%s -> %s", iconSuccess,
				cfg.TypeLabel(), tview.Escape(cfg.Name)), "connectModal")
		})
	}()
}

// buildConfigFromForm builds and validates a ConnectionConfig from form fields
func (a *App) buildConfigFromForm(form *tview.Form) *config.ConnectionConfig {
	getText := func(key connectFieldKey) string { return formInputValue(form, key) }

	_, typeName := form.GetFormItemByLabel(connLabelType).(*tview.DropDown).GetCurrentOption()
	dbType := dbTypeFromName(typeName)
	if dbType == config.PostgreSQL || dbType == config.MySQL {
		if _, err := importConnectionString(form, dbType); err != nil {
			a.ShowAlert(fmt.Sprintf("%s Could not parse connection string:\n\n%v", iconWarn, err), "connectModal")
			return nil
		}
	}

	name := getText(connFieldName)
	if name == "" {
		a.ShowAlert(fmt.Sprintf("%s Connection name is required.\n\nGive it a short, descriptive name like \"local-dev\" or \"prod-db\".", iconInfo), "connectModal")
		return nil
	}

	cfg := &config.ConnectionConfig{
		Name:       name,
		Type:       dbType,
		Host:       getText(connFieldHost),
		Port:       getText(connFieldPort),
		User:       getText(connFieldUser),
		Password:   getText(connFieldPassword),
		Database:   getText(connFieldDatabase),
		SSLMode:    getText(connFieldSSLMode),
		ReadOnly:   formCheckboxChecked(form, connFieldReadOnly),
		FilePath:   getText(connFieldFilePath),
		AuthToken:  getText(connFieldAuthToken),
		AccountID:  getText(connFieldAccountID),
		DatabaseID: getText(connFieldDatabaseID),
	}

	// ── Validation ──
	switch dbType {
	case config.DuckDB:
		path := formInputValueByLabel(form, connLabelDuckPath)
		absolute, err := filepath.Abs(path)
		if err != nil || path == "" || path == ":memory:" || strings.ContainsAny(path, "?#%") {
			a.ShowAlert("Choose an existing local DuckDB file without ?, # or % in its path.", "connectModal")
			return nil
		}
		cfg.FilePath, cfg.ReadOnly = absolute, true
		setFormInputValueByLabel(form, connLabelDuckPath, absolute)
	case config.SQLite:
		if cfg.FilePath == "" {
			a.ShowAlert(fmt.Sprintf("%s Enter the path of a SQLite file.\n\nExample: /home/user/data.db", iconInfo), "connectModal")
			return nil
		}
		if cfg.FilePath == ":memory:" || strings.HasPrefix(cfg.FilePath, "file:") {
			a.ShowAlert("Use a local filesystem path, not a SQLite connection string.", "connectModal")
			return nil
		}
		path, err := filepath.Abs(cfg.FilePath)
		if err != nil {
			a.ShowAlert("Could not resolve the SQLite file path:\n"+tview.Escape(err.Error()), "connectModal")
			return nil
		}
		cfg.FilePath = path
		setFormInputValue(form, connFieldFilePath, path)
	case config.Turso:
		if cfg.Host == "" {
			a.ShowAlert(fmt.Sprintf("%s Database URL is required for Turso.\n\nExample: libsql://mydb-user.turso.io", iconInfo), "connectModal")
			return nil
		}
		// Auth token is usually required for remote, but maybe not for local dev?
		// We'll leave it optional in validation but robust in practice.
	case config.CloudflareD1:
		if cfg.AccountID == "" || cfg.DatabaseID == "" || cfg.AuthToken == "" {
			a.ShowAlert(fmt.Sprintf("%s Account ID, Database ID, and API Token are required for D1.", iconInfo), "connectModal")
			return nil
		}
	default:
		missing := []string{}
		if cfg.Host == "" {
			missing = append(missing, "Host")
		}
		if cfg.User == "" {
			missing = append(missing, "User")
		}
		if len(missing) > 0 {
			a.ShowAlert(fmt.Sprintf("%s Required fields missing:\n\n• %s\n\nFill these to connect to %s.", iconInfo, strings.Join(missing, "\n• "), typeName), "connectModal")
			return nil
		}
		// Default port
		if cfg.Port == "" {
			switch dbType {
			case config.PostgreSQL:
				cfg.Port = "5432"
			case config.MySQL:
				cfg.Port = "3306"
			}
		}
	}

	return cfg
}

func dbTypeFromName(typeName string) config.DBType {
	switch typeName {
	case "PostgreSQL":
		return config.PostgreSQL
	case "MySQL":
		return config.MySQL
	case "SQLite":
		return config.SQLite
	case "DuckDB":
		return config.DuckDB
	case "Turso":
		return config.Turso
	case "Cloudflare D1":
		return config.CloudflareD1
	default:
		return config.PostgreSQL
	}
}

func connectFooterText(width int, dbType config.DBType) string {
	switch dbType {
	case config.DuckDB:
		return footerTextThatFits(width, " [yellow]Esc[-] Back · DuckDB · Close writers first · External access disabled", " [yellow]Esc[-] Back · Read-only · Close writers first")
	case config.SQLite:
		return footerTextThatFits(width, "[yellow]Tab[-] Next  │  [yellow]Esc[-] Back  │  Test never creates a file",
			"[yellow]Esc[-] Back  ·  Test never creates a file", "[yellow]Esc[-] Back")
	case config.Turso:
		return fmt.Sprintf(" [yellow]Tab[-] Navigate  │  [yellow]Esc[-] Back %s  │  [gray]Turso: URL + Auth Token[-]", iconBack)
	case config.CloudflareD1:
		return fmt.Sprintf(" [yellow]Tab[-] Navigate  │  [yellow]Esc[-] Back %s  │  [gray]D1: Account ID + DB ID + Token[-]", iconBack)
	default:
		switch {
		case width < 78:
			return fmt.Sprintf(" [yellow]Tab[-] Next  │  [yellow]Esc[-] Back %s  │  [yellow]Database optional[-]", iconBack)
		default:
			return fmt.Sprintf(" [yellow]Tab[-] Navigate  │  [yellow]Esc[-] Back %s  │  [yellow]Database optional[-] — Save & Connect opens the server's database list", iconBack)
		}
	}
}

func formInputValue(form *tview.Form, key connectFieldKey) string {
	if key == connFieldPassword || key == connFieldDatabase {
		item := form.GetFormItemByLabel(connectFieldLabel(key))
		if input, ok := item.(*tview.InputField); ok {
			// Spaces can be part of the credential or the database identifier.
			return input.GetText()
		}
		return ""
	}
	return formInputValueByLabel(form, connectFieldLabel(key))
}

func formInputValueByLabel(form *tview.Form, label string) string {
	item := form.GetFormItemByLabel(label)
	if input, ok := item.(*tview.InputField); ok {
		return strings.TrimSpace(input.GetText())
	}
	return ""
}

func formCheckboxChecked(form *tview.Form, key connectFieldKey) bool {
	item := form.GetFormItemByLabel(connectFieldLabel(key))
	if item == nil && key == connFieldReadOnly {
		item = form.GetFormItemByLabel(connLabelSQLiteGuard)
	}
	if checkbox, ok := item.(*tview.Checkbox); ok {
		return checkbox.IsChecked()
	}
	return false
}

func setFormInputValue(form *tview.Form, key connectFieldKey, value string) {
	setFormInputValueByLabel(form, connectFieldLabel(key), value)
}

func setFormInputValueByLabel(form *tview.Form, label, value string) {
	item := form.GetFormItemByLabel(label)
	if input, ok := item.(*tview.InputField); ok {
		input.SetText(value)
	}
}

func (a *App) applyConnectionStringToForm(form *tview.Form) (*config.ConnectionConfig, error) {
	if formInputValue(form, connFieldDSN) == "" {
		return nil, fmt.Errorf("connection string is empty")
	}

	typeItem := form.GetFormItemByLabel(connLabelType)
	typeDropDown, ok := typeItem.(*tview.DropDown)
	if !ok {
		return nil, fmt.Errorf("could not read selected database type")
	}

	_, typeName := typeDropDown.GetCurrentOption()
	return importConnectionString(form, dbTypeFromName(typeName))
}

// Parse DSN, Find DBs, Test and Save consume the same one-time import. After
// success only the editable fields are authoritative, even if validation or
// the connection attempt subsequently fails.
func importConnectionString(form *tview.Form, dbType config.DBType) (*config.ConnectionConfig, error) {
	dsn := formInputValue(form, connFieldDSN)
	if dsn == "" {
		return nil, nil
	}

	parsedCfg, err := parseConnectionString(dbType, dsn)
	if err != nil {
		return nil, err
	}

	setFormInputValue(form, connFieldHost, parsedCfg.Host)
	setFormInputValue(form, connFieldPort, parsedCfg.Port)
	setFormInputValue(form, connFieldUser, parsedCfg.User)
	setFormInputValue(form, connFieldPassword, parsedCfg.Password)
	setFormInputValue(form, connFieldDatabase, parsedCfg.Database)
	if parsedCfg.SSLMode != "" {
		setFormInputValue(form, connFieldSSLMode, parsedCfg.SSLMode)
	}
	setFormInputValue(form, connFieldDSN, "")
	return parsedCfg, nil
}

func parseConnectionString(dbType config.DBType, connString string) (*config.ConnectionConfig, error) {
	switch dbType {
	case config.PostgreSQL:
		return parsePostgresConnectionString(connString)
	case config.MySQL:
		return parseMySQLConnectionString(connString)
	default:
		return nil, fmt.Errorf("connection strings are supported for PostgreSQL and MySQL only")
	}
}

func parseMySQLConnectionString(connString string) (*config.ConnectionConfig, error) {
	dsn := strings.TrimSpace(connString)
	// Passwords and socket paths can contain both '/' and '?'. Only the part
	// after the final slash can contain driver options. Check it before calling
	// ParseDSN, which panics on the removed "strict" option.
	_, query, _ := strings.Cut(dsn[strings.LastIndexByte(dsn, '/')+1:], "?")
	for option := range strings.SplitSeq(query, "&") {
		key, value, _ := strings.Cut(option, "=")
		switch key {
		case "tls":
			if !strings.EqualFold(value, "false") && value != "0" {
				return nil, fmt.Errorf("MySQL profiles cannot preserve TLS settings; this DSN cannot be imported")
			}
		case "", "timeout", "readTimeout", "writeTimeout", "parseTime", "charset", "collation", "loc":
		default:
			return nil, fmt.Errorf("unsupported MySQL DSN option; profiles support a TCP host, port, login and database")
		}
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		// Driver and URL errors may quote the input, including credentials.
		return nil, fmt.Errorf("invalid MySQL DSN; use user:password@tcp(host:port)/database")
	}
	if cfg.Net != "tcp" {
		return nil, fmt.Errorf("MySQL profiles support TCP only; socket and other network transports cannot be imported")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || strings.ContainsAny(host, `/\`) {
		return nil, fmt.Errorf("invalid MySQL TCP address")
	}
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "3306"
	}

	return &config.ConnectionConfig{
		Type:     config.MySQL,
		Host:     host,
		Port:     port,
		User:     cfg.User,
		Password: cfg.Passwd,
		Database: cfg.DBName,
	}, nil
}

func parsePostgresConnectionString(connString string) (*config.ConnectionConfig, error) {
	dsn := strings.TrimSpace(connString)
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		return parsePostgresURL(dsn)
	}
	return parsePostgresKeyValueDSN(dsn)
}

func parsePostgresURL(connString string) (*config.ConnectionConfig, error) {
	u, err := url.Parse(connString)
	if err != nil || u.Fragment != "" {
		return nil, fmt.Errorf("invalid PostgreSQL URL; check the host, port and percent-encoding")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return nil, fmt.Errorf("unsupported PostgreSQL URL scheme")
	}

	values := map[string]string{
		"host": u.Hostname(), "port": u.Port(), "dbname": strings.TrimPrefix(u.Path, "/"),
	}
	if u.User != nil {
		values["user"] = u.User.Username()
		values["password"], _ = u.User.Password()
	}
	options, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL URL options")
	}
	for key, option := range options {
		key = strings.ToLower(key)
		if len(option) != 1 || values[key] != "" {
			return nil, fmt.Errorf("duplicate PostgreSQL URL option")
		}
		values[key] = option[0]
	}
	return postgresConfigFromValues(values)
}

func parsePostgresKeyValueDSN(connString string) (*config.ConnectionConfig, error) {
	fields := splitConnectionStringTokens(connString)
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return nil, fmt.Errorf("invalid PostgreSQL DSN; expected key=value pairs")
		}
		key = strings.ToLower(key)
		if _, duplicate := values[key]; duplicate {
			return nil, fmt.Errorf("duplicate PostgreSQL DSN option")
		}
		// The tokenizer already removed delimiters. Spaces and escaped quotes
		// inside a quoted password are part of the credential.
		values[key] = value
	}
	return postgresConfigFromValues(values)
}

func postgresConfigFromValues(values map[string]string) (*config.ConnectionConfig, error) {
	for key := range values {
		switch key {
		case "sslmode":
			switch values[key] {
			case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
			default:
				return nil, fmt.Errorf("invalid PostgreSQL sslmode; use disable, allow, prefer, require, verify-ca or verify-full")
			}
		case "host", "port", "user", "password", "dbname", "database", "connect_timeout", "application_name":
		default:
			return nil, fmt.Errorf("unsupported PostgreSQL DSN option; profiles support a TCP host, port, login, database and sslmode")
		}
	}
	database := values["dbname"]
	if database != "" && values["database"] != "" {
		return nil, fmt.Errorf("specify the PostgreSQL database only once")
	}
	if database == "" {
		database = values["database"]
	}

	if values["host"] == "" && values["user"] == "" && values["password"] == "" && database == "" {
		return nil, fmt.Errorf("invalid PostgreSQL DSN")
	}

	host := values["host"]
	if strings.HasPrefix(host, "@") || strings.ContainsAny(host, `/\,`) || strings.Contains(values["port"], ",") {
		return nil, fmt.Errorf("PostgreSQL profiles require a single TCP host and port")
	}
	if host == "" {
		host = "localhost"
	}
	port := values["port"]
	if port == "" {
		port = "5432"
	}

	return &config.ConnectionConfig{
		Type:     config.PostgreSQL,
		Host:     host,
		Port:     port,
		User:     values["user"],
		Password: values["password"],
		Database: database,
		SSLMode:  values["sslmode"],
	}, nil
}

func splitConnectionStringTokens(connString string) []string {
	var (
		tokens  []string
		current strings.Builder
		quote   rune
		escaped bool
	)

	flush := func() {
		if current.Len() > 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}

	for _, r := range connString {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			current.WriteRune(r)
		}
	}
	if quote != 0 || escaped {
		return nil
	}
	flush()
	return tokens
}

// connectWithConfig connects and transitions to the main workspace
func (a *App) connectWithConfig(cfg *config.ConnectionConfig) {
	if cfg.Type == config.SQLite && !strings.HasPrefix(cfg.FilePath, "file:") {
		if !filepath.IsAbs(cfg.FilePath) {
			// Older profiles were relative to whichever directory launched
			// dbterm. Let the user review the exact target before saving.
			absolute, err := filepath.Abs(cfg.FilePath)
			if err != nil || cfg.FilePath == "" || cfg.FilePath == ":memory:" {
				a.ShowAlert("Edit this connection and choose an existing SQLite file.", "dashboard")
				return
			}
			form := a.showConnectionFormWithInitial(cfg, nil, nil, " Confirm SQLite file path ")
			setFormInputValue(form, connFieldFilePath, absolute)
			a.ShowAlert("This saved path is relative to your working directory.\n\nReview the resolved target before saving:\n"+tview.Escape(absolute), "connectModal")
			return
		}
		if !cfg.ReadOnly {
			if _, err := os.Stat(cfg.FilePath); os.IsNotExist(err) {
				a.confirmCreateSQLite(*cfg)
				return
			}
		}
	}
	if cfg.ID != "" && connectionNeedsDatabaseChoice(*cfg) {
		if a.pages.HasPage("connectModal") {
			a.pages.RemovePage("connectModal")
			// Discovery captures its return page and focus when the loader opens.
			// Give cancel and failure the newly saved list, not the pre-save one.
			a.showDashboard()
		}
		a.browseDatabasesForSavedConnection(*cfg)
		return
	}
	failureReturnPage := "dashboard"
	if a.pages.HasPage("connectModal") {
		failureReturnPage = "connectModal"
	}
	a.openWorkspace(cfg, failureReturnPage)
}

// Both Dashboard and Services must validate the saved login before publishing
// a pool, and leave the current workspace usable on connection failure.
func (a *App) openWorkspace(cfg *config.ConnectionConfig, failureReturnPage string) {
	loadingToken := a.showLoadingModal(fmt.Sprintf("%s Connecting to %s...", iconConnect, cfg.Name))
	var selectedTable string
	var currentTableIndex int
	if a.activeConn != nil && draftKey(a.activeConn) == draftKey(cfg) {
		selectedTable, currentTableIndex = a.selectedTable, a.tables.GetCurrentItem()
	}

	go func() {
		db, err := database.ConnectExisting(cfg)
		var snapshot *tableListSnapshot
		var tableLoadErr error
		if err == nil {
			snapshot, tableLoadErr = loadTableListSnapshot(db, cfg.Type, selectedTable, currentTableIndex)
		}

		a.app.QueueUpdateDraw(func() {
			if !a.finishLoadingModal(loadingToken) {
				if db != nil {
					_ = db.Close()
				}
				return
			}

			if err != nil {
				a.ShowAlert(fmt.Sprintf("%s Connection failed\n\n%s\n\n%s", iconFail,
					tview.Escape(err.Error()), tview.Escape(connectionHint(err, cfg))), failureReturnPage)
				return
			}

			var warnings []string
			if cfg.ID != "" {
				if err := a.store.MarkUsed(cfg.ID); err != nil {
					if errors.Is(err, config.ErrStaleConnection) {
						_ = db.Close()
						if latest, loadErr := config.LoadStore(); loadErr == nil {
							a.store = latest
							a.reconcileSavedConnection()
						}
						a.pages.RemovePage("connectModal")
						a.pages.RemovePage(serviceConnectionPage)
						a.pages.RemovePage("services")
						a.showDashboard()
						a.ShowAlert("The saved connection changed while opening it. Press R and check the target before reconnecting.", "dashboard")
						return
					}
					warnings = append(warnings, fmt.Sprintf("Could not update saved state:\n%s", tview.Escape(err.Error())))
				}
			}
			a.activateConnection(db, cfg)

			if tableLoadErr != nil {
				a.applyTableListSnapshot(&tableListSnapshot{
					items: []tableListSnapshotItem{{label: fmt.Sprintf("[gray]%s Tables could not be loaded[-]", iconWarn)}},
				})
				warnings = append(warnings, fmt.Sprintf("Could not load tables:\n%s\n\nYou can still run queries manually.", tview.Escape(tableLoadErr.Error())))
			} else {
				a.applyTableListSnapshot(snapshot)
				a.loadDatabaseObjects()
			}

			a.pages.RemovePage("connectModal")
			a.pages.RemovePage(serviceConnectionPage)
			a.pages.RemovePage("services")
			a.pages.RemovePage("dashboard")
			a.pages.SwitchToPage("main")
			a.setFocusWithColor(a.tables)
			if len(warnings) > 0 {
				a.ShowAlert(fmt.Sprintf("%s Connected with warnings:\n\n%s", iconWarn, strings.Join(warnings, "\n\n")), "main")
			}
		})
	}()
}

func (a *App) confirmCreateSQLite(cfg config.ConnectionConfig) {
	page, _ := a.pages.GetFrontPage()
	focus := a.app.GetFocus()
	modal := tview.NewModal().
		SetText("SQLite file not found:\n" + tview.Escape(cfg.FilePath) + "\n\nCreate an empty database here?").
		AddButtons([]string{"Cancel", "Create"}).
		SetDoneFunc(func(index int, _ string) {
			a.pages.RemovePage("createSQLite")
			a.app.SetFocus(focus)
			if index != 1 {
				return
			}
			file, err := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				err = file.Close()
			}
			if err != nil {
				a.ShowAlert("Could not create database:\n"+tview.Escape(err.Error()), page)
				return
			}
			a.connectWithConfig(&cfg)
		})
	modal.SetBackgroundColor(mantle).SetTextColor(text).SetButtonBackgroundColor(surface1)
	a.pages.AddPage("createSQLite", modal, true, true)
	a.app.SetFocus(modal)
}

// connectionHint provides a helpful suggestion based on the error
func connectionHint(err error, cfg *config.ConnectionConfig) string {
	errStr := strings.ToLower(err.Error())

	switch {
	case strings.Contains(errStr, "connection refused"):
		return fmt.Sprintf("💡 Is %s running on %s:%s?", cfg.TypeLabel(), cfg.Host, cfg.Port)
	case strings.Contains(errStr, "no such host") || strings.Contains(errStr, "lookup"):
		return fmt.Sprintf("💡 Could not resolve hostname \"%s\". Check spelling.", cfg.Host)
	case (strings.Contains(errStr, "password") || strings.Contains(errStr, "authentication") || strings.Contains(errStr, "access denied")) &&
		(cfg.Type == config.MySQL || cfg.Type == config.PostgreSQL) && isLocalDatabaseHost(cfg.Host):
		return "💡 The database name is optional, but the server still needs a valid database login. Use a saved login or enter its database username/password. Ubuntu MySQL root often uses socket-only authentication; use a TCP-capable database user. Do not use sudo: your Linux password is only for service management."
	case strings.Contains(errStr, "password") || strings.Contains(errStr, "authentication") || strings.Contains(errStr, "access denied"):
		return "💡 Check your username and password."
	case strings.Contains(errStr, "does not exist") || strings.Contains(errStr, "unknown database"):
		return fmt.Sprintf("💡 Database \"%s\" not found. Check the name.", cfg.Database)
	case strings.Contains(errStr, "timeout") || strings.Contains(errStr, "timed out") || strings.Contains(errStr, "deadline exceeded"):
		return "💡 Connection timed out. Check if the server is reachable."
	case strings.Contains(errStr, "no such file") || strings.Contains(errStr, "unable to open"):
		return fmt.Sprintf("💡 SQLite file not found: %s", cfg.FilePath)
	case strings.Contains(errStr, "permission"):
		return "💡 Permission denied. Check file/user permissions."
	default:
		return "💡 Double-check your connection details."
	}
}
