package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadSettingsCreatesDefaultsWhenMissing(t *testing.T) {
	configDir := useTestConfigDir(t)

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if settings == nil {
		t.Fatal("LoadSettings() returned nil settings")
	}

	if got := settings.Keymap[ActionFocusTables]; len(got) != 1 || got[0] != "alt+t" {
		t.Fatalf("unexpected default binding for %s: %#v", ActionFocusTables, got)
	}

	path := filepath.Join(configDir, "settings.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("default settings file not created at %s: %v", path, err)
	}
	vault, err := profileRecoveryFilePath(settingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vault); err != nil {
		t.Fatalf("default settings recovery vault not created at %s: %v", vault, err)
	}
}

func TestLoadSettingsMergesPartialOverrides(t *testing.T) {
	configDir := useTestConfigDir(t)
	path := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	data := []byte(`{
  "keymap": {
    "export_csv": ["Ctrl-E"],
    "history": ["alt-h"]
  }
}
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}

	if got := settings.Keymap[ActionExportCSV]; len(got) != 1 || got[0] != "Ctrl-E" {
		t.Fatalf("expected override for %s, got %#v", ActionExportCSV, got)
	}

	if got := settings.Keymap[ActionBackup]; len(got) != 1 || got[0] != "alt+b" {
		t.Fatalf("expected default fallback for %s, got %#v", ActionBackup, got)
	}
}

func TestLoadSettingsInvalidJSONFallsBackToDefaults(t *testing.T) {
	configDir := useTestConfigDir(t)
	path := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	if err := os.WriteFile(path, []byte(`{"keymap":`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	settings, err := LoadSettings()
	if err == nil {
		t.Fatal("LoadSettings() expected error for invalid JSON, got nil")
	}
	if settings == nil {
		t.Fatal("LoadSettings() returned nil settings on error")
	}

	if got := settings.Keymap[ActionFocusQuery]; len(got) != 1 || got[0] != "alt+q" {
		t.Fatalf("expected default fallback for %s, got %#v", ActionFocusQuery, got)
	}
	preserved, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(preserved) != 1 {
		t.Fatalf("expected one preserved copy, got %v (%v)", preserved, err)
	}
	if original, err := os.ReadFile(preserved[0]); err != nil || string(original) != `{"keymap":` {
		t.Fatal("corrupt primary was not preserved verbatim")
	}
	settings.PinnedTables["db"] = []string{"items"}
	if err := SaveTablePreferences(settings); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mustLoadSettings(t).PinnedTables["db"], []string{"items"}) {
		t.Fatal("could not save new preferences after falling back to defaults")
	}
}

func TestLoadSettingsIncludesDashboardHealthCheckDefault(t *testing.T) {
	useTestConfigDir(t)

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}

	if settings.DashboardHealthChecks != "auto" {
		t.Fatalf("expected default dashboard health checks to be auto, got %q", settings.DashboardHealthChecks)
	}
}

func TestLoadSettingsIncludesSafeAgentAccessDefaults(t *testing.T) {
	useTestConfigDir(t)

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}

	if settings.AgentAccess.ConnectionScope != AgentConnectionScopeActive {
		t.Fatalf("agent connection scope = %q, want %q", settings.AgentAccess.ConnectionScope, AgentConnectionScopeActive)
	}
	if settings.AgentAccess.AllowProfileWrites {
		t.Fatalf("agent access defaults must be read-only, got %+v", settings.AgentAccess)
	}
}

func TestLoadSettingsNormalizesAgentAccess(t *testing.T) {
	configDir := useTestConfigDir(t)
	path := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	data := []byte(`{
  "agent_access": {
    "connection_scope": "ALL",
    "allow_profile_writes": true
  },
  "keymap": {}
}
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if settings.AgentAccess.ConnectionScope != AgentConnectionScopeAll || !settings.AgentAccess.AllowProfileWrites {
		t.Fatalf("unexpected agent access settings: %+v", settings.AgentAccess)
	}
}

func TestLoadSettingsRejectsUnknownAgentConnectionScope(t *testing.T) {
	configDir := useTestConfigDir(t)
	path := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	data := []byte(`{"agent_access":{"connection_scope":"some-profile"},"keymap":{}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if settings.AgentAccess.ConnectionScope != AgentConnectionScopeActive {
		t.Fatalf("unknown agent scope should fail closed to active, got %q", settings.AgentAccess.ConnectionScope)
	}
}

func TestLoadSettingsMergesDashboardHealthCheckOverride(t *testing.T) {
	configDir := useTestConfigDir(t)
	path := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	data := []byte(`{
  "dashboard_health_checks": "disabled",
  "keymap": {}
}
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}

	if settings.DashboardHealthChecks != "manual" {
		t.Fatalf("expected disabled alias to normalize to manual, got %q", settings.DashboardHealthChecks)
	}
}

func TestSaveSettingsPreservesTableColumnWidths(t *testing.T) {
	useTestConfigDir(t)
	settings := DefaultSettings()
	settings.TableColumnWidths["connection"] = map[string]map[string]int{
		"users": {"id": 18, "profile": 42},
	}

	if err := SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	reloaded, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if got := reloaded.TableColumnWidths["connection"]["users"]["profile"]; got != 42 {
		t.Fatalf("reloaded profile width = %d, want 42", got)
	}
}

func TestSaveSettingsPreservesPinnedTablesPerConnection(t *testing.T) {
	useTestConfigDir(t)
	settings := DefaultSettings()
	settings.PinnedTables["connection-a"] = []string{"orders", "users", "orders", " "}
	settings.PinnedTables["connection-b"] = []string{"events"}

	if err := SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	reloaded, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if got := reloaded.PinnedTables["connection-a"]; len(got) != 2 || got[0] != "orders" || got[1] != "users" {
		t.Fatalf("connection-a pins = %#v, want [orders users]", got)
	}
	if got := reloaded.PinnedTables["connection-b"]; len(got) != 1 || got[0] != "events" {
		t.Fatalf("connection-b pins = %#v, want [events]", got)
	}
}

func mustLoadSettings(t *testing.T) *Settings {
	t.Helper()
	s, err := LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStaleSettingsSavePreservesOtherEdits(t *testing.T) {
	dir := useTestConfigDir(t)
	settings := DefaultSettings()
	settings.AgentAccess = AgentAccessSettings{ConnectionScope: AgentConnectionScopeAll, AllowProfileWrites: true}
	if err := SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	first, second := mustLoadSettings(t), mustLoadSettings(t)
	first.AgentAccess = DefaultSettings().AgentAccess
	first.Keymap[ActionHelp][0] = "f1"
	first.PinnedTables["production"] = []string{"orders"}
	first.TableColumnWidths["production"] = map[string]map[string]int{"orders": {"id": 18}}
	if err := SaveSettings(first); err != nil {
		t.Fatal(err)
	}

	// The second form was opened while profile writes were still allowed.
	second.DashboardHealthChecks = "manual"
	if err := SaveSettings(second); err != nil {
		t.Fatal(err)
	}
	check := func(s *Settings) {
		t.Helper()
		if s.AgentAccess != DefaultSettings().AgentAccess {
			t.Errorf("stale form re-enabled agent permissions: %+v", s.AgentAccess)
		}
		if s.DashboardHealthChecks != "manual" || !slices.Equal(s.Keymap[ActionHelp], []string{"f1"}) ||
			!slices.Equal(s.PinnedTables["production"], []string{"orders"}) || s.TableColumnWidths["production"]["orders"]["id"] != 18 {
			t.Error("lost concurrent keymap, dashboard, pin or width edit")
		}
	}
	check(second)
	// Exercise the saved vault before another LoadSettings can refresh it.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	check(mustLoadSettings(t))
}

func TestTablePreferencesMergeOnlyLocalPinAndWidthEdits(t *testing.T) {
	dir := useTestConfigDir(t)
	editor := DefaultSettings()
	editor.AgentAccess = AgentAccessSettings{ConnectionScope: AgentConnectionScopeAll, AllowProfileWrites: true}
	editor.PinnedTables["db"] = []string{"users", "orders"}
	editor.TableColumnWidths["db"] = map[string]map[string]int{"users": {"id": 12, "name": 20}}
	if err := SaveSettings(editor); err != nil {
		t.Fatal(err)
	}
	workbench := mustLoadSettings(t)
	editor.AgentAccess = DefaultSettings().AgentAccess
	editor.DashboardHealthChecks = "manual"
	editor.Keymap[ActionHelp] = []string{"f1"}
	editor.PinnedTables["db"] = []string{"users", "audit"}
	editor.TableColumnWidths["db"]["users"]["id"] = 24
	editor.TableColumnWidths["db"]["users"]["status"] = 17
	if err := SaveSettings(editor); err != nil {
		t.Fatal(err)
	}

	workbench.Keymap[ActionHelp] = []string{"f2"} // even dirty non-table values must be ignored
	workbench.PinnedTables["db"] = []string{"orders", "events"}
	workbench.TableColumnWidths["db"]["users"]["name"] = 32
	if err := SaveTablePreferences(workbench); err != nil {
		t.Fatal(err)
	}
	saved := mustLoadSettings(t)
	if saved.AgentAccess != editor.AgentAccess || saved.DashboardHealthChecks != "manual" || !slices.Equal(saved.Keymap[ActionHelp], []string{"f1"}) {
		t.Fatal("table edit replaced newer MCP, dashboard or keymap settings")
	}
	if !slices.Equal(saved.PinnedTables["db"], []string{"audit", "events"}) ||
		!maps.Equal(saved.TableColumnWidths["db"]["users"], map[string]int{"id": 24, "name": 32, "status": 17}) {
		t.Fatalf("merged pins = %v, widths = %v", saved.PinnedTables, saved.TableColumnWidths)
	}

	// The next edit must also work from the vault, even after losing the
	// whole config directory. Unpinning and resetting must persist deletions.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	delete(workbench.PinnedTables, "db")
	delete(workbench.TableColumnWidths, "db")
	if err := SaveTablePreferences(workbench); err != nil {
		t.Fatal(err)
	}
	saved = mustLoadSettings(t)
	if saved.AgentAccess != editor.AgentAccess || !slices.Equal(saved.PinnedTables["db"], []string{"audit"}) ||
		!maps.Equal(saved.TableColumnWidths["db"]["users"], map[string]int{"status": 17}) {
		t.Fatalf("reset lost unrelated preferences: agent = %+v, pins = %v, widths = %v", saved.AgentAccess, saved.PinnedTables, saved.TableColumnWidths)
	}
}

func TestConcurrentTablePreferencesKeepEveryEditAndMatchingVault(t *testing.T) {
	dir := useTestConfigDir(t)
	base := mustLoadSettings(t)
	const workers = 6
	start := make(chan struct{})
	results := make(chan error, workers)
	for i := range workers {
		editor := base.Clone()
		name := fmt.Sprintf("table-%d", i)
		editor.PinnedTables["db"] = []string{name}
		editor.TableColumnWidths["db"] = map[string]map[string]int{name: {"id": 20 + i}}
		go func() {
			<-start
			results <- SaveTablePreferences(editor)
		}()
	}
	close(start)
	for range workers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	vault, err := profileRecoveryFilePath(settingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	primary, err := os.ReadFile(filepath.Join(dir, settingsFileName))
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := os.ReadFile(vault)
	if err != nil || !bytes.Equal(primary, mirror) {
		t.Fatalf("vault does not match committed primary: %v", err)
	}
	saved := mustLoadSettings(t)
	for i := range workers {
		name := fmt.Sprintf("table-%d", i)
		if !slices.Contains(saved.PinnedTables["db"], name) || saved.TableColumnWidths["db"][name]["id"] != 20+i {
			t.Errorf("missing concurrent edit for %s", name)
		}
	}
}

func TestSettingsValidateMergedBindingsBeforeCommit(t *testing.T) {
	useTestConfigDir(t)
	first := mustLoadSettings(t)
	second := first.Clone()
	first.Keymap[ActionHelp][0] = "f1"
	if err := SaveSettings(first); err != nil {
		t.Fatal(err)
	}
	second.Keymap[ActionDashboard][0] = "f1"
	second.AgentAccess.AllowProfileWrites = true
	duplicate := errors.New("duplicate shortcut")
	err := SaveValidatedSettings(second, func(merged *Settings) error {
		if slices.Equal(merged.Keymap[ActionDashboard], merged.Keymap[ActionHelp]) {
			return duplicate
		}
		return nil
	})
	if !errors.Is(err, duplicate) {
		t.Fatalf("expected validation of both edits, got %v", err)
	}
	saved := mustLoadSettings(t)
	if saved.AgentAccess.AllowProfileWrites || saved.Keymap[ActionHelp][0] != "f1" || saved.Keymap[ActionDashboard][0] != "alt+d" {
		t.Fatal("failed validation partially committed settings")
	}
}

func TestTablePreferencesLeaveUnreadableSettingsForRecovery(t *testing.T) {
	dir := useTestConfigDir(t)
	editor := mustLoadSettings(t)
	path := filepath.Join(dir, settingsFileName)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	editor.PinnedTables["db"] = []string{"users"}
	if err := SaveTablePreferences(editor); err == nil {
		t.Fatal("table edit replaced unreadable settings")
	}
	recovered, err := LoadSettings()
	if err == nil || !strings.Contains(err.Error(), "restored") || len(recovered.PinnedTables) != 0 {
		t.Fatalf("original snapshot unavailable after failed edit: %v", err)
	}
	if err := SaveTablePreferences(editor); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mustLoadSettings(t).PinnedTables["db"], []string{"users"}) {
		t.Fatal("failed edit was marked saved before retry")
	}
}

func TestSettingsReadOnlySnapshotDoesNotRequireWritableLock(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, settingsFileName)
	if err := os.WriteFile(path, []byte(`{"dashboard_health_checks":"manual"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	s := mustLoadSettings(t)
	if s.DashboardHealthChecks != "manual" {
		t.Fatal("failed to read valid primary without a writable lock")
	}
	s.DashboardHealthChecks = "auto"
	if err := SaveSettings(s); err == nil {
		t.Error("settings write succeeded without a lock")
	}
	s.PinnedTables["db"] = []string{"users"}
	if err := SaveTablePreferences(s); err == nil {
		t.Error("table edit succeeded without a lock")
	}
	vault, err := profileRecoveryFilePath(settingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vault); !os.IsNotExist(err) {
		t.Errorf("unlocked read or write changed the vault: %v", err)
	}
}

func TestLoadSettingsRestoresAfterWholeConfigDirectoryDisappears(t *testing.T) {
	configDir := useTestConfigDir(t)
	settings := DefaultSettings()
	settings.DashboardHealthChecks = "manual"
	settings.PinnedTables["production"] = []string{"orders"}
	if err := SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(configDir); err != nil {
		t.Fatal(err)
	}

	recovered, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if recovered.DashboardHealthChecks != "manual" || len(recovered.PinnedTables["production"]) != 1 {
		t.Fatalf("recovered settings = %#v", recovered)
	}
	if _, err := os.Stat(filepath.Join(configDir, settingsFileName)); err != nil {
		t.Fatalf("primary settings were not rebuilt: %v", err)
	}
}

func TestLoadSettingsRestoresCorruptPrimaryAndPreservesIt(t *testing.T) {
	configDir := useTestConfigDir(t)
	settings := DefaultSettings()
	settings.DashboardHealthChecks = "manual"
	if err := SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, settingsFileName)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	recovered, err := LoadSettings()
	if err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("LoadSettings() error = %v, want recovery notice", err)
	}
	if recovered.DashboardHealthChecks != "manual" {
		t.Fatalf("recovered settings = %#v", recovered)
	}
	matches, globErr := filepath.Glob(path + ".corrupt-*")
	if globErr != nil || len(matches) != 1 {
		t.Fatalf("preserved corrupt settings = %#v, %v", matches, globErr)
	}
}
