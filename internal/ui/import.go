package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	backupcore "github.com/shreyam1008/dbterm/internal/backup"
	"github.com/shreyam1008/dbterm/internal/config"
)

const (
	pageImportModal         = "importModal"
	pageImportProgressModal = "importProgressModal"

	importCommandTimeout  = 30 * time.Minute
	importOutputLineLimit = 220

	importLabelSQLPath     = "SQL File Path"
	importLabelStopOnError = "Stop on first error"
)

type importClientRequirement struct {
	binary string
	label  string
}

type importProgressModal struct {
	output                *tview.TextView
	notifyCancelRequested func()
}

// showImportModal opens a modal for importing SQL dumps into the active PG/MySQL connection.
func (a *App) showImportModal() {
	returnPage, _ := a.pages.GetFrontPage()
	if returnPage == "" {
		returnPage = "main"
	}

	cfg := a.currentConnectionConfig()
	if cfg == nil {
		a.ShowAlert(fmt.Sprintf("%s No active database connection.\n\nConnect to PostgreSQL or MySQL first, or import from Dashboard using a saved connection.", iconInfo), returnPage)
		return
	}

	a.showImportModalForConnection(cfg, returnPage)
}

func (a *App) showImportModalForConnection(cfg *config.ConnectionConfig, returnPage string) {
	if strings.TrimSpace(returnPage) == "" {
		returnPage = "main"
	}

	targetCfg, err := validateImportTarget(cfg)
	if err != nil {
		a.ShowAlert(fmt.Sprintf("%s %v", iconWarn, err), returnPage)
		return
	}

	if a.isImportRunning() {
		a.ShowAlert(fmt.Sprintf("%s Another SQL import is already running.\n\nWait for it to finish or cancel it first (Esc/Ctrl+C).", iconInfo), returnPage)
		return
	}

	defaultPath := ""
	if wd, err := os.Getwd(); err == nil && strings.TrimSpace(wd) != "" {
		candidate := filepath.Join(wd, "dump.sql")
		if _, statErr := os.Stat(candidate); statErr == nil {
			defaultPath = candidate
		}
	}

	form := tview.NewForm()
	form.SetBorder(true).
		SetTitle(" SQL Dump Import ").
		SetTitleColor(mauve).
		SetBorderColor(surface1)
	form.SetBackgroundColor(bg)
	form.SetFieldBackgroundColor(mantle).
		SetButtonBackgroundColor(surface1).
		SetButtonTextColor(green).
		SetLabelColor(text).
		SetFieldTextColor(text)

	pathInput := tview.NewInputField().SetLabel(importLabelSQLPath).SetText(defaultPath).SetFieldWidth(0)
	stopOnErrorInput := tview.NewCheckbox().SetLabel(importLabelStopOnError).SetChecked(true)
	form.AddFormItem(pathInput).AddFormItem(stopOnErrorInput)

	form.AddButton("Import", func() {
		if a.isImportRunning() {
			a.ShowAlert(fmt.Sprintf("%s Another SQL import is already running.", iconInfo), pageImportModal)
			return
		}

		sqlPath, err := resolveImportSQLPath(pathInput.GetText())
		if err != nil {
			a.ShowAlert(fmt.Sprintf("%s %v", iconWarn, err), pageImportModal)
			return
		}

		a.pages.RemovePage(pageImportModal)
		a.runSQLImport(targetCfg, sqlPath, stopOnErrorInput.IsChecked(), returnPage)
	})
	form.AddButton("Cancel", func() {
		a.pages.RemovePage(pageImportModal)
		a.pages.ShowPage(returnPage)
	})

	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.pages.RemovePage(pageImportModal)
			a.pages.ShowPage(returnPage)
			return nil
		}
		return event
	})

	footer := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	footer.SetText(fmt.Sprintf(
		" [#a6adc8]%s@%s:%s/%s[-]  │  [green]%s[-] recommended\n [#a6adc8]%s[-]\n %s",
		nonEmptyOr(targetCfg.User, "user"),
		nonEmptyOr(targetCfg.Host, "localhost"),
		defaultPortFor(targetCfg),
		nonEmptyOr(targetCfg.Database, "database"),
		importLabelStopOnError,
		importStopOnErrorHint(targetCfg.Type),
		importClientStatusText(targetCfg.Type),
	))

	container := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(form, 0, 1, true).
		AddItem(footer, 3, 0, false)

	modalW, modalH := a.modalSize(72, 112, 14, 20)
	grid := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(container, 1, 1, 1, 1, 0, 0, true)

	a.pages.AddPage(pageImportModal, grid, true, true)
	a.app.SetFocus(form)
}

func (a *App) runSQLImport(cfg *config.ConnectionConfig, sqlPath string, stopOnError bool, returnPage string) {
	targetCfg, err := validateImportTarget(cfg)
	if err != nil {
		a.ShowAlert(fmt.Sprintf("%s %v", iconWarn, err), returnPage)
		return
	}

	if a.isImportRunning() {
		a.ShowAlert(fmt.Sprintf("%s Another SQL import is already running.", iconInfo), returnPage)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), importCommandTimeout)
	if !a.beginImportRun(cancel, nil) {
		cancel()
		a.ShowAlert(fmt.Sprintf("%s Another SQL import is already running.", iconInfo), returnPage)
		return
	}

	progress := a.showImportProgressModal(targetCfg, sqlPath, stopOnError)
	a.setImportCancelNotifier(progress.notifyCancelRequested)

	outputBuffer := newRollingImportOutput(importOutputLineLimit)
	appendOutput := func(line string) {
		line = strings.TrimRight(line, "\r\n")
		a.app.QueueUpdateDraw(func() {
			outputBuffer.Add(line)
			progress.output.SetText(outputBuffer.Text())
			progress.output.ScrollToEnd()
		})
	}

	go func() {
		defer cancel()
		defer a.finishImportRun()

		var isArchive bool
		var runErr error
		if targetCfg.Type == config.PostgreSQL {
			isArchive, runErr = inspectPostgresImportFile(ctx, sqlPath)
		}
		if runErr == nil {
			runErr = backupcore.ImportSQL(ctx, *targetCfg, sqlPath, isArchive, stopOnError, appendOutput)
		}

		a.app.QueueUpdateDraw(func() {
			a.pages.RemovePage(pageImportProgressModal)

			if runErr != nil {
				var missing *backupcore.ClientToolNotFound
				switch {
				case errors.Is(runErr, context.Canceled):
					a.ShowAlert(fmt.Sprintf("%s SQL import cancelled. Statements that already committed remain applied.\n\nDatabase: %s", iconWarn, tview.Escape(targetCfg.Database)), returnPage)
				case errors.Is(runErr, context.DeadlineExceeded):
					a.ShowAlert(fmt.Sprintf("%s SQL import timed out after %s. Check the target before retrying.", iconWarn, importCommandTimeout.Round(time.Minute)), returnPage)
				case errors.As(runErr, &missing):
					a.ShowAlert(fmt.Sprintf("%s %s\n\n%s", iconWarn, tview.Escape(runErr.Error()), tview.Escape(importClientSetupHint(missing.Name))), returnPage)
				default:
					a.ShowAlert(fmt.Sprintf("%s SQL import failed:\n\n%s", iconFail, tview.Escape(runErr.Error())), returnPage)
				}
				return
			}

			finished := buildImportCompletionMessage(targetCfg, sqlPath, stopOnError)
			if a.shouldRefreshAfterImport(targetCfg) {
				a.refreshDataAsyncWithCallbacks(refreshDataCallbacks{
					onSuccess: func() {
						a.ShowAlert(finished+"\nWorkspace: refreshed", returnPage)
					},
					onCancel: func() {
						a.ShowAlert(finished+"\n\nWorkspace refresh canceled. Press Ctrl+F5 to refresh.", returnPage)
					},
					onError: func(refreshErr error) {
						a.ShowAlert(finished+"\n\nWorkspace refresh failed:\n"+tview.Escape(refreshErr.Error()), returnPage)
					},
				})
				return
			}

			if returnPage == "dashboard" {
				finished += "\nTip: Press Enter on this connection to inspect imported data."
			}
			a.ShowAlert(finished, returnPage)
		})
	}()
}

func (a *App) showImportProgressModal(cfg *config.ConnectionConfig, sqlPath string, stopOnError bool) *importProgressModal {
	stopMode := "enabled"
	if !stopOnError {
		stopMode = "disabled"
	}

	header := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft).
		SetWrap(true)
	header.SetBackgroundColor(crust)
	header.SetText(fmt.Sprintf(
		" [#a6adc8]Importing into[-] [green]%s[-] [#a6adc8](%s)[-]\n [#a6adc8]File[-]: %s  │  [#a6adc8]Stop on error[-]: %s",
		nonEmptyOr(cfg.Database, "database"),
		cfg.TypeLabel(),
		sqlPath,
		stopMode,
	))

	outputView := tview.NewTextView().
		SetDynamicColors(false).
		SetScrollable(true).
		SetWrap(true)
	outputView.SetBorder(true).
		SetTitle(" Import Output ").
		SetTitleColor(mauve).
		SetBorderColor(surface1)
	outputView.SetBackgroundColor(bg)
	outputView.SetTextColor(text)
	outputView.SetText("Starting import...\n")

	footer := tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	footer.SetBackgroundColor(crust)
	footer.SetText(fmt.Sprintf(" [#a6adc8]Streaming client output... timeout: %s  │  [yellow]Esc[-]/[yellow]Ctrl+C[-] cancel[-] ", importCommandTimeout.Round(time.Minute)))

	var cancelOnce sync.Once
	notifyCancelRequested := func() {
		cancelOnce.Do(func() {
			a.app.QueueUpdateDraw(func() {
				footer.SetText(" [yellow]Cancel requested... waiting for database client to stop safely.[-] ")
				current := outputView.GetText(false)
				if strings.TrimSpace(current) == "" {
					current = "Starting import..."
				}
				if !strings.Contains(current, "Cancellation requested") {
					outputView.SetText(current + "\nCancellation requested... stopping import.")
					outputView.ScrollToEnd()
				}
			})
		})
	}

	outputView.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			a.requestImportCancel()
			return nil
		}
		return event
	})

	container := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(header, 2, 0, false).
		AddItem(outputView, 0, 1, true).
		AddItem(footer, 1, 0, false)

	modalW, modalH := a.modalSize(86, 124, 16, 28)
	grid := tview.NewGrid().
		SetColumns(0, modalW, 0).
		SetRows(0, modalH, 0).
		AddItem(container, 1, 1, 1, 1, 0, 0, true)

	a.pages.AddPage(pageImportProgressModal, grid, true, true)
	a.app.SetFocus(outputView)
	return &importProgressModal{
		output:                outputView,
		notifyCancelRequested: notifyCancelRequested,
	}
}

func validateImportTarget(cfg *config.ConnectionConfig) (*config.ConnectionConfig, error) {
	if cfg == nil {
		return nil, fmt.Errorf("could not resolve connection details for import")
	}

	target := cloneConnectionConfig(cfg)
	target.Host = strings.TrimSpace(target.Host)
	target.Port = strings.TrimSpace(target.Port)
	target.User = strings.TrimSpace(target.User)
	target.Database = strings.TrimSpace(target.Database)

	if target.Type != config.PostgreSQL && target.Type != config.MySQL {
		return nil, fmt.Errorf("SQL import is supported for PostgreSQL and MySQL only")
	}
	if target.ReadOnly {
		return nil, fmt.Errorf("SQL import is disabled for profiles marked read-only")
	}

	if target.Database == "" {
		return nil, fmt.Errorf("this is a server login without a selected database. Press A on it in Dashboard, open a database, then open Import from the workspace")
	}

	return target, nil
}

func importStopOnErrorHint(dbType config.DBType) string {
	if dbType == config.MySQL {
		return "Disable stop-on-error to run with mysql --force."
	}
	return "PostgreSQL uses ON_ERROR_STOP for SQL and --exit-on-error for archives; archive import never cleans existing objects."
}

func importClientRequirementForType(dbType config.DBType) (importClientRequirement, error) {
	switch dbType {
	case config.PostgreSQL:
		return importClientRequirement{binary: "psql", label: "PostgreSQL client"}, nil
	case config.MySQL:
		return importClientRequirement{binary: "mysql", label: "MySQL client"}, nil
	default:
		return importClientRequirement{}, fmt.Errorf("SQL import is not supported for %s", dbType)
	}
}

func importClientStatusText(dbType config.DBType) string {
	req, err := importClientRequirementForType(dbType)
	if err != nil {
		return "[#6c7086]Import client unavailable for this database type[-]"
	}

	if _, lookErr := exec.LookPath(req.binary); lookErr == nil {
		return fmt.Sprintf(" [green]%s ready[-] ([#a6adc8]%s in PATH[-])", req.label, req.binary)
	}

	return fmt.Sprintf(" [red]%s missing[-] ([#a6adc8]%s[-])  │  [yellow]Install once to enable import[-]", req.label, req.binary)
}

func importClientSetupHint(binary string) string {
	switch runtime.GOOS {
	case "linux":
		switch binary {
		case "psql":
			return "Install PostgreSQL client tools and retry.\nUbuntu/Debian: sudo apt install postgresql-client\nFedora/RHEL: sudo dnf install postgresql\nArch: sudo pacman -S postgresql"
		case "pg_restore":
			return "Install PostgreSQL client tools and retry.\nUbuntu/Debian: sudo apt install postgresql-client\nFedora/RHEL: sudo dnf install postgresql\nArch: sudo pacman -S postgresql"
		case "mysql":
			return "Install MySQL client tools and retry.\nUbuntu/Debian: sudo apt install mysql-client\nFedora/RHEL: sudo dnf install community-mysql\nArch: sudo pacman -S mysql-clients"
		}
	case "darwin":
		switch binary {
		case "psql":
			return "Install PostgreSQL client tools and retry.\nHomebrew: brew install libpq && brew link --force libpq"
		case "pg_restore":
			return "Install PostgreSQL client tools and retry.\nHomebrew: brew install libpq && brew link --force libpq"
		case "mysql":
			return "Install MySQL client tools and retry.\nHomebrew: brew install mysql-client\nThen add to PATH (if needed): export PATH=\"$(brew --prefix)/opt/mysql-client/bin:$PATH\""
		}
	case "windows":
		switch binary {
		case "psql":
			return "Install PostgreSQL command-line tools and retry.\nwinget: winget install PostgreSQL.PostgreSQL\nThen reopen terminal so PATH updates."
		case "pg_restore":
			return "Install PostgreSQL command-line tools and retry.\nwinget: winget install PostgreSQL.PostgreSQL\nThen reopen terminal so PATH updates."
		case "mysql":
			return "Install MySQL command-line tools and retry.\nwinget: winget install Oracle.MySQL\nThen reopen terminal so PATH updates."
		}
	}

	return fmt.Sprintf("Install %q and ensure it is available in PATH, then retry.", binary)
}

func (a *App) beginImportRun(cancel context.CancelFunc, notify func()) bool {
	a.importMu.Lock()
	defer a.importMu.Unlock()

	if a.importRunning {
		return false
	}

	a.importRunning = true
	a.importCancelRequested = false
	a.importCancel = cancel
	a.importCancelNotify = notify
	return true
}

func (a *App) setImportCancelNotifier(notify func()) {
	a.importMu.Lock()
	defer a.importMu.Unlock()

	if !a.importRunning {
		return
	}
	a.importCancelNotify = notify
}

func (a *App) isImportRunning() bool {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	return a.importRunning
}

func (a *App) requestImportCancel() bool {
	var cancel func()
	var notify func()

	a.importMu.Lock()
	if !a.importRunning || a.importCancelRequested {
		a.importMu.Unlock()
		return false
	}
	a.importCancelRequested = true
	cancel = a.importCancel
	notify = a.importCancelNotify
	a.importMu.Unlock()

	if notify != nil {
		notify()
	}
	if cancel != nil {
		cancel()
	}
	return true
}

func (a *App) finishImportRun() {
	a.importMu.Lock()
	defer a.importMu.Unlock()

	a.importRunning = false
	a.importCancelRequested = false
	a.importCancel = nil
	a.importCancelNotify = nil
}

func (a *App) shouldRefreshAfterImport(importCfg *config.ConnectionConfig) bool {
	if a == nil || a.db == nil || importCfg == nil {
		return false
	}

	activeCfg := a.currentConnectionConfig()
	if activeCfg == nil {
		return false
	}

	return sameImportConnection(activeCfg, importCfg)
}

func sameImportConnection(activeCfg, importCfg *config.ConnectionConfig) bool {
	if activeCfg == nil || importCfg == nil {
		return false
	}

	if activeCfg.Type != importCfg.Type {
		return false
	}

	if !strings.EqualFold(strings.TrimSpace(activeCfg.Host), strings.TrimSpace(importCfg.Host)) {
		return false
	}

	if normalizeImportPort(activeCfg) != normalizeImportPort(importCfg) {
		return false
	}

	if strings.TrimSpace(activeCfg.User) != strings.TrimSpace(importCfg.User) {
		return false
	}

	if strings.TrimSpace(activeCfg.Database) != strings.TrimSpace(importCfg.Database) {
		return false
	}

	return true
}

func normalizeImportPort(cfg *config.ConnectionConfig) string {
	if cfg == nil {
		return ""
	}

	port := strings.TrimSpace(cfg.Port)
	if port != "" {
		return port
	}
	if cfg.Type == config.MySQL {
		return "3306"
	}
	if cfg.Type == config.PostgreSQL {
		return "5432"
	}
	return ""
}

func buildImportCompletionMessage(cfg *config.ConnectionConfig, sqlPath string, stopOnError bool) string {
	title := iconSuccess + " SQL import complete."
	if !stopOnError {
		title = iconInfo + " SQL import finished.\n\nStop on first error was off. Some statements may have failed."
	}
	return fmt.Sprintf("%s\n\nType: %s\nDatabase: %s\nFile: %s",
		title,
		cfg.TypeLabel(),
		tview.Escape(nonEmptyOr(cfg.Database, "database")),
		tview.Escape(sqlPath),
	)
}

func resolveImportSQLPath(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("SQL file path is required")
	}

	expanded, err := expandHomePath(trimmed)
	if err != nil {
		return "", err
	}

	cleaned := filepath.Clean(expanded)
	if abs, absErr := filepath.Abs(cleaned); absErr == nil {
		cleaned = abs
	}

	info, err := os.Stat(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("SQL file not found: %s", cleaned)
		}
		return "", fmt.Errorf("could not access SQL file %s: %w", cleaned, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("SQL input must be a regular file: %s", cleaned)
	}

	f, err := os.Open(cleaned)
	if err != nil {
		return "", fmt.Errorf("could not read SQL file %s: %w", cleaned, err)
	}
	_ = f.Close()

	return cleaned, nil
}

func inspectPostgresImportFile(ctx context.Context, path string) (bool, error) {
	inspection, err := backupcore.Inspect(ctx, path, backupcore.InspectOptions{})
	if err != nil {
		return false, fmt.Errorf("inspect import file content: %w", err)
	}
	if len(inspection.Wrappers) > 0 {
		return false, fmt.Errorf("this backup is wrapped with %v; use Backup Center restore so dbterm can verify and unwrap it safely", inspection.Wrappers)
	}
	switch inspection.Format {
	case backupcore.FormatPostgresCustom, backupcore.FormatPostgresTar:
		return true, nil
	case backupcore.FormatMySQLSQL, backupcore.FormatSQLiteDatabase, backupcore.FormatSQLiteSQL:
		return false, fmt.Errorf("the selected file contains a %s backup, not a PostgreSQL backup", inspection.Engine)
	default:
		// Hand-written and dialect-ambiguous SQL remains valid here because the
		// user explicitly selected a PostgreSQL target. The safe restore flow in
		// Backup Center applies stricter dump-only classification.
		return false, nil
	}
}

func expandHomePath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("could not resolve home directory for path %q: %w", path, err)
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

type rollingImportOutput struct {
	lines   []string
	limit   int
	clipped bool
}

func newRollingImportOutput(limit int) *rollingImportOutput {
	if limit < 1 {
		limit = 1
	}
	return &rollingImportOutput{limit: limit}
}

func (r *rollingImportOutput) Add(line string) {
	if len(r.lines) >= r.limit {
		copy(r.lines, r.lines[1:])
		r.lines[r.limit-1] = line
		r.clipped = true
		return
	}
	r.lines = append(r.lines, line)
}

func (r *rollingImportOutput) Text() string {
	if len(r.lines) == 0 {
		return "Waiting for command output..."
	}

	var b strings.Builder
	if r.clipped {
		b.WriteString("(showing latest output)\n")
	}
	for i, line := range r.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	return b.String()
}
