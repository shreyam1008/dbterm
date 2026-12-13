package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/shreyam1008/dbterm/internal/persist"
)

const (
	settingsFileName = "settings.json"

	AgentConnectionScopeActive = "active"
	AgentConnectionScopeAll    = "all"

	ActionFocusTables    = "focus_tables"
	ActionFocusQuery     = "focus_query"
	ActionFocusResults   = "focus_results"
	ActionDashboard      = "dashboard"
	ActionHelp           = "help"
	ActionServices       = "services"
	ActionFullscreen     = "fullscreen"
	ActionBackup         = "backup"
	ActionBackupCenter   = "backup_center"
	ActionChangeProfiler = "change_profiler"
	ActionExportCSV      = "export_csv"
	ActionHistory        = "history"
	ActionSettings       = "settings"
	ActionImportDump     = "import_dump"
	ActionInspectSchema  = "inspect_schema"
	ActionSelectAll      = "select_all"
	ActionClearSelection = "clear_selection"
	ActionCommandPalette = "command_palette"
)

// AgentAccessSettings controls the local, on-demand MCP server. Database
// access is intentionally read-only by default. Profile writes are a separate
// capability because a saved profile may contain credentials.
type AgentAccessSettings struct {
	ConnectionScope    string `json:"connection_scope"`
	AllowProfileWrites bool   `json:"allow_profile_writes"`
}

var defaultKeymapBindings = map[string][]string{
	ActionFocusTables:    {"alt+t"},
	ActionFocusQuery:     {"alt+q"},
	ActionFocusResults:   {"alt+r"},
	ActionDashboard:      {"alt+d"},
	ActionHelp:           {"alt+h"},
	ActionServices:       {"alt+s"},
	ActionFullscreen:     {"alt+f"},
	ActionBackup:         {"alt+b"},
	ActionBackupCenter:   {"alt+k"},
	ActionChangeProfiler: {"alt+w"},
	ActionExportCSV:      {"alt+e"},
	ActionHistory:        {"alt+y"},
	ActionSettings:       {"alt+,", "alt+g"},
	ActionImportDump:     {"alt+i"},
	ActionInspectSchema:  {"alt+m"},
	ActionSelectAll:      {"alt+a"},
	ActionClearSelection: {"alt+c"},
	ActionCommandPalette: {"ctrl+p"},
}

// Settings stores user-adjustable runtime settings.
type Settings struct {
	Keymap                map[string][]string                  `json:"keymap"`
	DashboardHealthChecks string                               `json:"dashboard_health_checks"`
	AgentAccess           AgentAccessSettings                  `json:"agent_access"`
	TableColumnWidths     map[string]map[string]map[string]int `json:"table_column_widths,omitempty"`
	PinnedTables          map[string][]string                  `json:"pinned_tables,omitempty"`

	// Immutable snapshot of what this editor saw. Only local changes relative
	// to it should be applied to a newer version written by another process.
	original *Settings
}

// DefaultSettings returns a deep-copied default settings value.
func DefaultSettings() *Settings {
	return &Settings{
		Keymap:                DefaultKeymapBindings(),
		DashboardHealthChecks: "auto",
		AgentAccess: AgentAccessSettings{
			ConnectionScope: AgentConnectionScopeActive,
		},
		TableColumnWidths: map[string]map[string]map[string]int{},
		PinnedTables:      map[string][]string{},
	}
}

// DefaultKeymapBindings returns a deep copy of default key bindings.
func DefaultKeymapBindings() map[string][]string {
	return cloneKeymapBindings(defaultKeymapBindings)
}

// Clone copies the editable values and retains the same read-only baseline.
func (s *Settings) Clone() *Settings {
	if s == nil {
		return DefaultSettings()
	}
	clone := *s
	clone.Keymap = cloneKeymapBindings(s.Keymap)
	clone.TableColumnWidths = cloneTableColumnWidths(s.TableColumnWidths)
	clone.PinnedTables = clonePinnedTables(s.PinnedTables)
	return &clone
}

// LoadSettings loads settings from the OS-native dbterm config directory.
// Missing or empty files are replaced with defaults on disk.
func LoadSettings() (*Settings, error) {
	settings, err := loadSettings()
	settings.original = settings.Clone()
	return settings, err
}

func loadSettings() (*Settings, error) {
	defaults := DefaultSettings()

	path, err := settingsFilePath()
	if err != nil {
		return defaults, err
	}

	// Even a normal load refreshes the vault. Serialize that refresh with
	// writers so an older read cannot replace a newer recovery snapshot.
	unlock, err := lockConfigFile(path)
	if err != nil {
		if snapshot, readErr := readSettingsSnapshot(path); readErr == nil {
			return snapshot, nil
		}
		return defaults, err
	}
	defer unlock()

	recoveryPath, err := profileRecoveryFilePath(settingsFileName)
	if err != nil {
		return defaults, fmt.Errorf("resolve settings recovery vault: %w", err)
	}

	data, err := os.ReadFile(path)
	missing := os.IsNotExist(err)
	if err != nil && !missing {
		return defaults, fmt.Errorf("read settings: %w", err)
	}

	if missing || len(bytes.TrimSpace(data)) == 0 {
		recovered, recoveryErr := readSettingsSnapshot(recoveryPath)
		if os.IsNotExist(recoveryErr) {
			if saveErr := writeSettings(path, recoveryPath, defaults); saveErr != nil {
				return defaults, fmt.Errorf("write default settings: %w", saveErr)
			}
			return defaults, nil
		}
		if recoveryErr != nil {
			return defaults, fmt.Errorf("settings are missing or empty and recovery failed: %w", recoveryErr)
		}
		if saveErr := persist.SaveJSON(path, recovered); saveErr != nil {
			return recovered, fmt.Errorf("restore settings from %s: %w", recoveryPath, saveErr)
		}
		if missing {
			return recovered, nil
		}
		return recovered, fmt.Errorf("settings file was empty and was restored from %s", recoveryPath)
	}

	merged, err := decodeSettings(data)
	if err != nil {
		recovered, recoveryErr := readSettingsSnapshot(recoveryPath)
		source := recoveryPath
		if os.IsNotExist(recoveryErr) {
			// Without a vault, leave a usable primary for later edits. Never
			// overwrite a corrupt or inaccessible vault with defaults.
			recovered, source = defaults, "defaults"
		} else if recoveryErr != nil {
			return defaults, fmt.Errorf("parse settings: %w; recovery failed: %v", err, recoveryErr)
		}
		preservedPath := fmt.Sprintf("%s.corrupt-%s", path, time.Now().Format("20060102-150405.000000000"))
		if preserveErr := os.WriteFile(preservedPath, data, 0o600); preserveErr != nil {
			return recovered, fmt.Errorf("parse settings: %w; additionally could not preserve unreadable file: %v", err, preserveErr)
		}
		if saveErr := persist.SaveJSON(path, recovered); saveErr != nil {
			return recovered, fmt.Errorf("parse settings: %w; recovery restore failed: %v", err, saveErr)
		}
		return recovered, fmt.Errorf("settings were unreadable and restored from %s; original preserved at %s", source, preservedPath)
	}

	if err := persist.SaveJSON(recoveryPath, merged); err != nil {
		return merged, fmt.Errorf("refresh settings recovery vault: %w", err)
	}
	return merged, nil
}

// SaveSettings merges changes to loaded settings and refreshes the caller's
// snapshot. A newly constructed Settings value initializes the whole file.
func SaveSettings(settings *Settings) error {
	return SaveValidatedSettings(settings, nil)
}

// SaveValidatedSettings validates the merged result before committing it.
// The validator runs under the settings lock and must not call back into storage.
func SaveValidatedSettings(settings *Settings, validate func(*Settings) error) error {
	return saveSettings(settings, false, validate)
}

// SaveTablePreferences applies only pin and width changes. The live TUI keeps
// its own view, including the keymap currently bound to its input handlers.
func SaveTablePreferences(settings *Settings) error {
	return saveSettings(settings, true, nil)
}

func saveSettings(settings *Settings, tablesOnly bool, validate func(*Settings) error) error {
	if settings == nil {
		return fmt.Errorf("settings are required")
	}

	path, err := settingsFilePath()
	if err != nil {
		return err
	}
	unlock, err := lockConfigFile(path)
	if err != nil {
		return err
	}
	defer unlock()

	recoveryPath, err := profileRecoveryFilePath(settingsFileName)
	if err != nil {
		return fmt.Errorf("resolve settings recovery vault: %w", err)
	}

	// A missing primary may still have a complete vault. Leave unreadable
	// files for LoadSettings to preserve and repair before accepting edits.
	latest, err := readSettingsSnapshot(path)
	if os.IsNotExist(err) {
		latest, err = readSettingsSnapshot(recoveryPath)
		if os.IsNotExist(err) {
			latest, err = DefaultSettings(), nil
		}
	}
	if err != nil {
		return fmt.Errorf("read latest settings: %w", err)
	}

	edited := normalizeSettings(settings)
	if err := latest.applyEdits(settings.original, edited, tablesOnly); err != nil {
		return err
	}
	if validate != nil {
		if err := validate(latest); err != nil {
			return err
		}
	}
	if err := writeSettings(path, recoveryPath, latest); err != nil {
		return err
	}
	if tablesOnly {
		settings.original = edited
	} else {
		*settings = *latest
		settings.original = latest.Clone()
	}
	return nil
}

func (latest *Settings) applyEdits(original, edited *Settings, tablesOnly bool) error {
	if original == nil {
		if !tablesOnly {
			*latest = *edited
			return nil
		}
		original = DefaultSettings()
	}
	latest.applyPinEdits(original, edited)
	latest.applyWidthEdits(original, edited)
	if tablesOnly {
		return nil
	}

	if edited.DashboardHealthChecks != original.DashboardHealthChecks {
		latest.DashboardHealthChecks = edited.DashboardHealthChecks
	}
	if edited.AgentAccess.ConnectionScope != original.AgentAccess.ConnectionScope {
		latest.AgentAccess.ConnectionScope = edited.AgentAccess.ConnectionScope
	}
	if edited.AgentAccess.AllowProfileWrites != original.AgentAccess.AllowProfileWrites {
		latest.AgentAccess.AllowProfileWrites = edited.AgentAccess.AllowProfileWrites
	}
	for action, bindings := range edited.Keymap {
		before, current := original.Keymap[action], latest.Keymap[action]
		if slices.Equal(bindings, before) || slices.Equal(bindings, current) {
			continue
		}
		if !slices.Equal(before, current) {
			return fmt.Errorf("binding for %s changed in another session; reopen Settings and retry", action)
		}
		latest.Keymap[action] = bindings
	}
	return nil
}

// Retain the latest pin order. Never re-add a pin removed in another session
// or erase one that was not shown when this editor opened.
func (latest *Settings) applyPinEdits(original, edited *Settings) {
	for connection, before := range original.PinnedTables {
		after := edited.PinnedTables[connection]
		if slices.Equal(before, after) {
			continue
		}
		removed := pinSet(before)
		for _, table := range after {
			delete(removed, table)
		}
		pins := slices.DeleteFunc(latest.PinnedTables[connection], func(table string) bool {
			return removed[table]
		})
		if len(pins) == 0 {
			delete(latest.PinnedTables, connection)
		} else {
			latest.PinnedTables[connection] = pins
		}
	}
	for connection, after := range edited.PinnedTables {
		before := original.PinnedTables[connection]
		if slices.Equal(before, after) {
			continue
		}
		known := pinSet(before)
		for _, table := range latest.PinnedTables[connection] {
			known[table] = true
		}
		for _, table := range after {
			if !known[table] {
				latest.PinnedTables[connection] = append(latest.PinnedTables[connection], table)
			}
		}
	}
}

func pinSet(tables []string) map[string]bool {
	set := make(map[string]bool, len(tables))
	for _, table := range tables {
		set[table] = true
	}
	return set
}

func (latest *Settings) applyWidthEdits(original, edited *Settings) {
	// A reset removes only the overrides visible to the editor.
	for connection, tables := range original.TableColumnWidths {
		current := latest.TableColumnWidths[connection]
		for table, columns := range tables {
			after := edited.TableColumnWidths[connection][table]
			for column := range columns {
				if _, ok := after[column]; !ok {
					delete(current[table], column)
				}
			}
			if len(current[table]) == 0 {
				delete(current, table)
			}
		}
		if len(current) == 0 {
			delete(latest.TableColumnWidths, connection)
		}
	}
	for connection, tables := range edited.TableColumnWidths {
		for table, columns := range tables {
			before := original.TableColumnWidths[connection][table]
			for column, width := range columns {
				if old, ok := before[column]; !ok || old != width {
					latest.setColumnWidth(connection, table, column, width)
				}
			}
		}
	}
}

func (s *Settings) setColumnWidth(connection, table, column string, width int) {
	if s.TableColumnWidths[connection] == nil {
		s.TableColumnWidths[connection] = make(map[string]map[string]int)
	}
	tables := s.TableColumnWidths[connection]
	if tables[table] == nil {
		tables[table] = make(map[string]int)
	}
	tables[table][column] = width
}

func settingsFilePath() (string, error) {
	return persist.DefaultConfigFile(settingsFileName)
}

func writeSettings(path, recoveryPath string, settings *Settings) error {
	if err := persist.SaveJSON(recoveryPath, settings); err != nil {
		return fmt.Errorf("write settings recovery vault: %w", err)
	}
	if err := persist.SaveJSON(path, settings); err != nil {
		return fmt.Errorf("write settings file: %w", err)
	}

	return nil
}

func readSettingsSnapshot(path string) (*Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	settings, err := decodeSettings(data)
	if err != nil {
		return nil, fmt.Errorf("parse settings %s: %w", path, err)
	}
	return settings, nil
}

func decodeSettings(data []byte) (*Settings, error) {
	var loaded *Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		return nil, err
	}
	if loaded == nil {
		return nil, fmt.Errorf("expected a settings object")
	}
	return normalizeSettings(loaded), nil
}

func normalizeSettings(loaded *Settings) *Settings {
	merged := DefaultSettings()
	merged.DashboardHealthChecks = normalizeDashboardHealthChecks(loaded.DashboardHealthChecks)
	merged.AgentAccess = normalizeAgentAccess(loaded.AgentAccess)
	merged.TableColumnWidths = cloneTableColumnWidths(loaded.TableColumnWidths)
	merged.PinnedTables = clonePinnedTables(loaded.PinnedTables)

	for action, bindings := range loaded.Keymap {
		name := strings.ToLower(strings.TrimSpace(action))
		if name == "" {
			continue
		}

		cleaned := cleanBindingList(bindings)
		if len(cleaned) == 0 {
			continue
		}

		merged.Keymap[name] = cleaned
	}

	return merged
}

func normalizeAgentAccess(access AgentAccessSettings) AgentAccessSettings {
	scope := strings.ToLower(strings.TrimSpace(access.ConnectionScope))
	if scope != AgentConnectionScopeAll {
		scope = AgentConnectionScopeActive
	}

	return AgentAccessSettings{
		ConnectionScope:    scope,
		AllowProfileWrites: access.AllowProfileWrites,
	}
}

func clonePinnedTables(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for connection, tables := range in {
		seen := make(map[string]bool, len(tables))
		for _, table := range tables {
			table = strings.TrimSpace(table)
			if table == "" || seen[table] {
				continue
			}
			seen[table] = true
			out[connection] = append(out[connection], table)
		}
		if len(out[connection]) == 0 {
			delete(out, connection)
		}
	}
	return out
}

func cloneTableColumnWidths(in map[string]map[string]map[string]int) map[string]map[string]map[string]int {
	out := make(map[string]map[string]map[string]int, len(in))
	for connection, tables := range in {
		out[connection] = make(map[string]map[string]int, len(tables))
		for table, columns := range tables {
			out[connection][table] = make(map[string]int, len(columns))
			for column, width := range columns {
				out[connection][table][column] = width
			}
		}
	}
	return out
}

func cloneKeymapBindings(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return map[string][]string{}
	}

	out := make(map[string][]string, len(in))
	for action, bindings := range in {
		out[action] = cleanBindingList(bindings)
	}
	return out
}

func cleanBindingList(bindings []string) []string {
	if len(bindings) == 0 {
		return nil
	}

	cleaned := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		item := strings.TrimSpace(binding)
		if item == "" {
			continue
		}
		cleaned = append(cleaned, item)
	}
	return cleaned
}

func normalizeDashboardHealthChecks(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "auto":
		return "auto"
	case "manual", "disabled", "off":
		return "manual"
	default:
		return "auto"
	}
}
