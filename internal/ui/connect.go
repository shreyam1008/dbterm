package ui

import (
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

// DirectConnect connects to a database using provided parameters
func (a *App) DirectConnect(dbType config.DBType, dsn, name string) error {
	// Create a temporary config
	cfg := &config.ConnectionConfig{
		Name: name,
		Type: dbType,
	}

	// For DirectConnect, we need to handle DSN differently since database.Connect expects
	// specific fields for some DBs, or we can patch it to use DSN if available.
	// parseConnectionString fills the structured fields used below.
	// Since we constructed the DSN in services.go, let's parse it back to config fields!
	// This ensures database.Connect (which uses fields) works correctly.

	parsed, err := parseConnectionString(dbType, dsn)
	if err != nil {
		return err
	}
	// Copy parsed fields to our config
	cfg.Host = parsed.Host
	cfg.Port = parsed.Port
	cfg.User = parsed.User
	cfg.Password = parsed.Password
	cfg.Database = parsed.Database
	cfg.SSLMode = parsed.SSLMode

	// Connect
	db, err := database.Connect(cfg)
	if err != nil {
		return err
	}

	// Update App state
	a.cleanup()
	a.db = db
	a.dbType = cfg.Type
	a.dbName = cfg.Name
	a.activeConn = cloneConnectionConfig(cfg)

	// Load tables
	if err := a.LoadTables(); err != nil {
		// We connected but failed to list tables. This is a partial success/warning state.
		// For DirectConnect, let's just return the error so the UI shows it,
		// but we keep the connection open.
		return fmt.Errorf("connected but failed to list tables: %w", err)
	}

	// Reset page title for results
	a.results.SetTitle(a.workspacePanelTitle(iconResults, "Results", actionFocusResults, ""))

	return nil
}

func cloneConnectionConfig(cfg *config.ConnectionConfig) *config.ConnectionConfig {
	if cfg == nil {
		return nil
	}
	copyCfg := *cfg
	return &copyCfg
}

const (
	connLabelName       = "Name (*)"
	connLabelType       = "Type (*) " + iconDropdown
	connLabelReadOnly   = "Read-Only Guard (not DB-enforced)"
	connLabelDSN        = "Connection String (Optional)"
	connLabelHost       = "Host"
	connLabelPort       = "Port"
	connLabelUser       = "User"
	connLabelPassword   = "Password"
	connLabelDatabase   = "Default Database (optional)"
	connLabelSSLMode    = "SSL Mode (PostgreSQL)"
	connLabelFilePath   = "File Path (SQLite)"
	connLabelAuthToken  = "Auth Token"
	connLabelAccountID  = "Account ID"
	connLabelDatabaseID = "Database ID (UUID)"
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
func (a *App) showConnectionForm(editConn *config.ConnectionConfig, editIndex int) {
	a.showConnectionFormWithContinuation(editConn, editIndex, nil)
}

// showNewConnectionForBackup keeps the user's backup intent while they add a
// connection. Scheduled jobs must reference a saved connection so the
// background agent can resolve it after the interactive TUI exits.
func (a *App) showNewConnectionForBackup(onSaved func(config.ConnectionConfig)) *tview.Form {
	return a.showConnectionFormWithContinuation(nil, -1, &connectionSaveContinuation{
		title:                   fmt.Sprintf(" %s Add Database for Backup ", iconConnect),
		buttonLabel:             "Save & Continue",
		requireSpecificDatabase: true,
		onSaved:                 onSaved,
		returnFocus:             a.app.GetFocus(),
	})
}

func (a *App) showConnectionFormWithContinuation(editConn *config.ConnectionConfig, editIndex int, continuation *connectionSaveContinuation) *tview.Form {
	return a.showConnectionFormWithInitial(editConn, editIndex, continuation, nil, "")
}

// showPrefilledConnectionForm creates a distinct saved connection while
// retaining the selected server's credentials and transport settings.
func (a *App) showPrefilledConnectionForm(prefill *config.ConnectionConfig, title string) *tview.Form {
	return a.showConnectionFormWithInitial(nil, -1, nil, prefill, title)
}

func (a *App) showSQLiteConnectionForm() {
	a.showPrefilledConnectionForm(&config.ConnectionConfig{Type: config.SQLite}, " Connect a SQLite file ")
}

func (a *App) showConnectionFormWithInitial(editConn *config.ConnectionConfig, editIndex int, continuation *connectionSaveContinuation, prefill *config.ConnectionConfig, titleOverride string) *tview.Form {
	isEdit := editConn != nil
	initialConn := editConn
	if initialConn == nil {
		initialConn = prefill
	}

	form := tview.NewForm()

	dbTypes := []string{"PostgreSQL", "MySQL", "SQLite", "Turso", "Cloudflare D1"}
	initialType := 0
	nameDefault := ""
	connStringDefault := ""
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

	fieldValues := map[connectFieldKey]string{
		connFieldDSN:        connStringDefault,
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
		form.AddInputField(connLabelDSN, fieldValues[connFieldDSN], 0, nil, nil)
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

	var footer *tview.TextView
	updateFooter := func() {
		if footer == nil {
			return
		}
		screenW, _ := a.getScreenSize()
		footer.SetText(connectFooterText(screenW, dbTypeFromName(currentTypeName)))
	}

	applyFieldsForType := func(typeName string) {
		removeDynamicFields()
		currentTypeName = typeName
		switch typeName {
		case "SQLite":
			addSQLiteFields()
		case "Turso":
			addTursoFields()
		case "Cloudflare D1":
			addD1Fields()
		default:
			// Auto-default ports for network DBs if empty or swapped.
			switch typeName {
			case "PostgreSQL":
				if fieldValues[connFieldPort] == "" || fieldValues[connFieldPort] == "3306" {
					fieldValues[connFieldPort] = "5432"
				}
			case "MySQL":
				if fieldValues[connFieldPort] == "" || fieldValues[connFieldPort] == "5432" {
					fieldValues[connFieldPort] = "3306"
				}
			}
			addNetworkFields(typeName)
		}
		updateFooter()
	}

	typeDropDown := form.GetFormItemByLabel(connLabelType).(*tview.DropDown)
	typeDropDown.SetSelectedFunc(func(option string, _ int) {
		applyFieldsForType(option)
	})
	applyFieldsForType(initialTypeName)

	// ── Buttons ──
	title := fmt.Sprintf(" %s New Connection ", iconConnect)
	btnLabel := "Save & Connect"
	if strings.TrimSpace(titleOverride) != "" {
		title = titleOverride
	}
	if isEdit {
		title = fmt.Sprintf(" ✎ Edit %s ", iconConnect)
		btnLabel = "Update & Connect"
	}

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
			saved := a.store.Connections[len(a.store.Connections)-1]
			a.pages.RemovePage("connectModal")
			if continuation.onSaved != nil {
				continuation.onSaved(saved)
			}
		})
	} else {
		form.AddButton(btnLabel, func() {
			cfg := a.buildConfigFromForm(form)
			if cfg == nil {
				return
			}
			if isEdit {
				if err := a.store.Update(editIndex, *cfg); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not update connection:\n\n%v", iconWarn, err), "connectModal")
					return
				}
				saved := a.store.Connections[editIndex]
				a.connectWithConfig(&saved, editIndex)
			} else {
				if err := a.store.Add(*cfg); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not save connection:\n\n%v", iconWarn, err), "connectModal")
					return
				}
				idx := len(a.store.Connections) - 1
				saved := a.store.Connections[idx]
				a.connectWithConfig(&saved, idx)
			}
		})

		form.AddButton("Save Only", func() {
			cfg := a.buildConfigFromForm(form)
			if cfg == nil {
				return
			}
			if isEdit {
				if err := a.store.Update(editIndex, *cfg); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not update connection:\n\n%v", iconWarn, err), "connectModal")
					return
				}
			} else {
				if err := a.store.Add(*cfg); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Could not save connection:\n\n%v", iconWarn, err), "connectModal")
					return
				}
			}
			a.pages.RemovePage("connectModal")
			a.pages.RemovePage("dashboard")
			a.showDashboard()
		})
	}

	form.AddButton("Find DBs", func() {
		a.discoverConnectionDatabases(form)
	})

	form.AddButton("Test", func() {
		cfg := a.buildConfigFromForm(form)
		if cfg == nil {
			return
		}
		a.testConnection(cfg)
	})

	form.AddButton("Parse DSN", func() {
		if _, err := a.applyConnectionStringToForm(form); err != nil {
			a.ShowAlert(fmt.Sprintf("%s Could not parse connection string:\n\n%v", iconWarn, err), "connectModal")
		}
	})

	closeForm := func() {
		a.pages.RemovePage("connectModal")
		if continuation != nil && continuation.returnFocus != nil {
			a.app.SetFocus(continuation.returnFocus)
			return
		}
		front, _ := a.pages.GetFrontPage()
		if front == "" {
			a.showDashboard()
		}
	}
	form.AddButton("Cancel", closeForm)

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

	modalW, modalH := a.modalSize(56, 88, 18, 28)
	connectModal := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(formWithFooter, 1, 1, 1, 1, 0, 0, true)

	a.pages.AddPage("connectModal", connectModal, true, true)
	a.app.SetFocus(form)
	return form
}

func connectionNeedsDatabaseChoice(connection config.ConnectionConfig) bool {
	return (connection.Type == config.PostgreSQL || connection.Type == config.MySQL) && strings.TrimSpace(connection.Database) == ""
}

// testConnection tries to connect and shows a result toast
func (a *App) testConnection(cfg *config.ConnectionConfig) {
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
					err.Error(), connectionHint(err, cfg)), "connectModal")
				return
			}
			a.ShowAlert(fmt.Sprintf("%s Connection successful\n\n%s -> %s", iconSuccess,
				cfg.TypeLabel(), cfg.Name), "connectModal")
		})
	}()
}

// buildConfigFromForm builds and validates a ConnectionConfig from form fields
func (a *App) buildConfigFromForm(form *tview.Form) *config.ConnectionConfig {
	getText := func(key connectFieldKey) string { return formInputValue(form, key) }

	name := getText(connFieldName)
	if name == "" {
		a.ShowAlert(fmt.Sprintf("%s Connection name is required.\n\nGive it a short, descriptive name like \"local-dev\" or \"prod-db\".", iconInfo), "connectModal")
		return nil
	}

	_, typeName := form.GetFormItemByLabel(connLabelType).(*tview.DropDown).GetCurrentOption()
	dbType := dbTypeFromName(typeName)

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

	// Optional network DSN: if present, parse and auto-fill individual fields.
	if dbType != config.SQLite && dbType != config.Turso && dbType != config.CloudflareD1 {
		if connString := getText(connFieldDSN); connString != "" {
			parsedCfg, err := parseConnectionString(dbType, connString)
			if err != nil {
				a.ShowAlert(fmt.Sprintf("%s Could not parse connection string:\n\n%v", iconWarn, err), "connectModal")
				return nil
			}
			if parsedCfg.Host != "" {
				cfg.Host = parsedCfg.Host
				setFormInputValue(form, connFieldHost, parsedCfg.Host)
			}
			if parsedCfg.Port != "" {
				cfg.Port = parsedCfg.Port
				setFormInputValue(form, connFieldPort, parsedCfg.Port)
			}
			if parsedCfg.User != "" {
				cfg.User = parsedCfg.User
				setFormInputValue(form, connFieldUser, parsedCfg.User)
			}
			if parsedCfg.Password != "" {
				cfg.Password = parsedCfg.Password
				setFormInputValue(form, connFieldPassword, parsedCfg.Password)
			}
			if parsedCfg.Database != "" {
				cfg.Database = parsedCfg.Database
				setFormInputValue(form, connFieldDatabase, parsedCfg.Database)
			}
			if parsedCfg.SSLMode != "" {
				cfg.SSLMode = parsedCfg.SSLMode
			}
		}
	}

	// ── Validation ──
	switch dbType {
	case config.SQLite:
		if cfg.FilePath == "" {
			a.ShowAlert(fmt.Sprintf("%s File path is required for SQLite.\n\nExample: /home/user/data.db\nA new file will be created if it doesn't exist.", iconInfo), "connectModal")
			return nil
		}
		// Check parent directory exists for new files
		dir := filepath.Dir(cfg.FilePath)
		if dir != "." && dir != "" {
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				a.ShowAlert(fmt.Sprintf("%s Directory does not exist:\n%s\n\nPlease create it first.", iconWarn, dir), "connectModal")
				return nil
			}
		}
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
	case config.SQLite:
		switch {
		case width < 78:
			return fmt.Sprintf(" [yellow]Tab[-] Next  │  [yellow]Esc[-] Back %s", iconBack)
		default:
			return fmt.Sprintf(" [yellow]Tab[-] Navigate  │  [yellow]Esc[-] Back %s  │  [#a6adc8]Enter a name and a local file path[-]", iconBack)
		}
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
	if key == connFieldPassword {
		item := form.GetFormItemByLabel(connectFieldLabel(key))
		if input, ok := item.(*tview.InputField); ok {
			// Passwords are opaque credentials; surrounding spaces may be part of
			// the value and must not be normalized like ordinary form text.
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
	dsn := formInputValue(form, connFieldDSN)
	if dsn == "" {
		return nil, fmt.Errorf("connection string is empty")
	}

	typeItem := form.GetFormItemByLabel(connLabelType)
	typeDropDown, ok := typeItem.(*tview.DropDown)
	if !ok {
		return nil, fmt.Errorf("could not read selected database type")
	}

	_, typeName := typeDropDown.GetCurrentOption()
	dbType := dbTypeFromName(typeName)
	if dbType == config.SQLite || dbType == config.Turso || dbType == config.CloudflareD1 {
		return nil, fmt.Errorf("this database type does not support DSN parsing here")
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
	setFormInputValue(form, connFieldSSLMode, parsedCfg.SSLMode)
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
	cfg, err := mysql.ParseDSN(strings.TrimSpace(connString))
	if err != nil {
		return nil, fmt.Errorf("invalid MySQL DSN: %w", err)
	}

	host, port := splitHostPortWithDefault(cfg.Addr, "3306")
	if cfg.Net == "unix" {
		host = "localhost"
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
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL URL: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return nil, fmt.Errorf("unsupported PostgreSQL URL scheme: %s", u.Scheme)
	}

	host, port := splitHostPortWithDefault(u.Host, "5432")
	database := strings.TrimPrefix(u.Path, "/")

	user := ""
	password := ""
	if u.User != nil {
		user = u.User.Username()
		password, _ = u.User.Password()
	}

	return &config.ConnectionConfig{
		Type:     config.PostgreSQL,
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
		Database: database,
		SSLMode:  u.Query().Get("sslmode"),
	}, nil
}

func parsePostgresKeyValueDSN(connString string) (*config.ConnectionConfig, error) {
	fields := splitConnectionStringTokens(connString)
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		keyValue := strings.SplitN(field, "=", 2)
		if len(keyValue) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(keyValue[0]))
		value := strings.TrimSpace(keyValue[1])
		value = strings.Trim(value, `"'`)
		values[key] = value
	}

	database := values["dbname"]
	if database == "" {
		database = values["database"]
	}

	if values["host"] == "" && values["user"] == "" && values["password"] == "" && database == "" {
		return nil, fmt.Errorf("invalid PostgreSQL DSN")
	}

	host := values["host"]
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
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return tokens
}

func splitHostPortWithDefault(address, defaultPort string) (string, string) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "localhost", defaultPort
	}

	if host, port, err := net.SplitHostPort(address); err == nil {
		if host == "" {
			host = "localhost"
		}
		if port == "" {
			port = defaultPort
		}
		return host, port
	}

	// Handle plain host:port forms that may not be bracketed IPv6 values.
	if strings.Count(address, ":") == 1 && !strings.HasPrefix(address, "[") {
		parts := strings.SplitN(address, ":", 2)
		host := strings.TrimSpace(parts[0])
		port := strings.TrimSpace(parts[1])
		if host == "" {
			host = "localhost"
		}
		if port == "" {
			port = defaultPort
		}
		return host, port
	}

	return address, defaultPort
}

// connectWithConfig connects and transitions to the main workspace
func (a *App) connectWithConfig(cfg *config.ConnectionConfig, storeIndex int) {
	if cfg != nil && storeIndex >= 0 &&
		(cfg.Type == config.PostgreSQL || cfg.Type == config.MySQL) && strings.TrimSpace(cfg.Database) == "" {
		a.pages.RemovePage("connectModal")
		a.browseDatabasesForSavedConnection(storeIndex)
		return
	}
	loadingToken := a.showLoadingModal(fmt.Sprintf("%s Connecting to %s...", iconConnect, cfg.Name))
	failureReturnPage := "dashboard"
	if a.pages.HasPage("connectModal") {
		failureReturnPage = "connectModal"
	}

	selectedTable := a.selectedTable
	currentTableIndex := a.tables.GetCurrentItem()

	go func() {
		db, err := database.Connect(cfg)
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
					err.Error(), connectionHint(err, cfg)), failureReturnPage)
				return
			}

			// Close previous connection only after the new one is ready.
			a.cleanup()
			a.db = db
			a.dbType = cfg.Type
			a.dbName = cfg.Name
			a.activeConn = cloneConnectionConfig(cfg)

			if storeIndex >= 0 {
				if err := a.store.MarkUsed(storeIndex); err != nil {
					a.ShowAlert(fmt.Sprintf("%s Connected, but failed to update saved state:\n\n%v", iconWarn, err), "main")
				}
			}

			if tableLoadErr != nil {
				a.applyTableListSnapshot(&tableListSnapshot{
					items: []tableListSnapshotItem{{label: fmt.Sprintf("[gray]%s Tables could not be loaded[-]", iconWarn)}},
				})
				a.ShowAlert(fmt.Sprintf("%s Connected, but could not load tables:\n\n%v\n\nYou can still run queries manually.", iconWarn, tableLoadErr), "main")
			} else {
				a.applyTableListSnapshot(snapshot)
				a.loadDatabaseObjects()
			}

			a.updateStatusBar("", 0)
			a.results.SetTitle(a.workspacePanelTitle(iconResults, "Results", actionFocusResults, ""))

			a.pages.RemovePage("connectModal")
			a.pages.RemovePage("dashboard")
			a.pages.ShowPage("main")
			a.app.SetFocus(a.tables)
		})
	}()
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
