package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	mysql "github.com/go-sql-driver/mysql"
	"github.com/shreyam1008/dbterm/internal/appdirs"
	"github.com/shreyam1008/dbterm/internal/persist"
)

func TestBuildMySQLConnStringPreservesTemporalLexemes(t *testing.T) {
	cfg := ConnectionConfig{
		Type: MySQL, Host: "localhost", Port: "3306", User: "dbterm", Database: "app",
	}
	parsed, err := mysql.ParseDSN(cfg.BuildConnString())
	if err != nil {
		t.Fatalf("parse MySQL DSN: %v", err)
	}
	if parsed.ParseTime {
		t.Fatal("MySQL DSN enables parseTime; zero dates and fractional precision would be lost")
	}
}

func TestBuildConnStringCloudflareD1UsesDriverDSN(t *testing.T) {
	cfg := ConnectionConfig{
		Type:       CloudflareD1,
		AccountID:  "account-id",
		DatabaseID: "01234567-89ab-cdef-0123-456789abcdef",
		AuthToken:  "token:/with?reserved#characters",
	}

	dsn := cfg.BuildConnString()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse D1 DSN %q: %v", dsn, err)
	}
	if parsed.Scheme != "d1" {
		t.Fatalf("D1 DSN scheme = %q, want d1", parsed.Scheme)
	}
	if parsed.Host != cfg.DatabaseID {
		t.Fatalf("D1 DSN host = %q, want database ID %q", parsed.Host, cfg.DatabaseID)
	}
	if parsed.User == nil || parsed.User.Username() != cfg.AccountID {
		t.Fatalf("D1 DSN account = %v, want %q", parsed.User, cfg.AccountID)
	}
	password, ok := parsed.User.Password()
	if !ok || password != cfg.AuthToken {
		t.Fatalf("D1 DSN token round trip = %q, %v; want %q, true", password, ok, cfg.AuthToken)
	}
	if got := cfg.DriverName(); got != "dbterm-d1" {
		t.Fatalf("D1 driver = %q, want dbterm's ordered raw adapter", got)
	}
}

func TestPostgreSQLServerProfileUsesMaintenanceDatabase(t *testing.T) {
	cfg := ConnectionConfig{Type: PostgreSQL, Host: "localhost", Port: "5432", User: "alice"}
	parsed, err := url.Parse(cfg.BuildConnString())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Path != "/postgres" {
		t.Fatalf("server profile path = %q, want /postgres", parsed.Path)
	}
	if cfg.Database != "" {
		t.Fatalf("BuildConnString mutated saved default database to %q", cfg.Database)
	}
}

func useTestConfigDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create test config directory: %v", err)
	}
	t.Setenv("DBTERM_CONFIG_DIR", dir)
	t.Setenv("DBTERM_STATE_DIR", filepath.Join(root, "state"))
	return dir
}

func TestLoadStoreGeneratesAndPersistsMissingConnectionIDs(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	original := []ConnectionConfig{
		{ID: "existing-id", Name: "existing", Type: PostgreSQL},
		{Name: "legacy-one", Type: MySQL},
		{Name: "legacy-two", Type: SQLite, FilePath: "local.db"},
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal legacy connections: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write legacy connections: %v", err)
	}

	store, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore() error = %v", err)
	}
	if len(store.Connections) != 3 {
		t.Fatalf("connection count = %d, want 3", len(store.Connections))
	}
	if store.Connections[0].ID != "existing-id" {
		t.Fatalf("existing ID changed to %q", store.Connections[0].ID)
	}
	firstGenerated := store.Connections[1].ID
	secondGenerated := store.Connections[2].ID
	if firstGenerated == "" || secondGenerated == "" || firstGenerated == secondGenerated {
		t.Fatalf("generated IDs are not non-empty and unique: %q, %q", firstGenerated, secondGenerated)
	}

	reloaded, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore(reload) error = %v", err)
	}
	if reloaded.Connections[0].ID != "existing-id" || reloaded.Connections[1].ID != firstGenerated || reloaded.Connections[2].ID != secondGenerated {
		t.Fatalf("connection IDs were not stable after reload: %#v", reloaded.Connections)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat connections file: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("connections file mode = %o, want 600", got)
		}
	}
}

func TestStoreUpdatePreservesConnectionID(t *testing.T) {
	dir := useTestConfigDir(t)
	store := &Store{configPath: filepath.Join(dir, "connections.json")}
	if err := store.Add(ConnectionConfig{Name: "before", Type: PostgreSQL}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	originalID := store.Connections[0].ID
	if originalID == "" {
		t.Fatal("Add() did not generate an ID")
	}

	updated := ConnectionConfig{ID: "caller-supplied-replacement", Name: "after", Type: MySQL}
	if _, err := store.Update(store.Connections[0], updated); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got := store.Connections[0].ID; got != originalID {
		t.Fatalf("Update() changed ID from %q to %q", originalID, got)
	}
	if store.Connections[0].Name != "after" {
		t.Fatalf("Update() did not update editable fields: %#v", store.Connections[0])
	}

	reloaded, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore() error = %v", err)
	}
	if got := reloaded.Connections[0].ID; got != originalID {
		t.Fatalf("persisted ID = %q, want %q", got, originalID)
	}
}

func TestConcurrentStoresUpdateByIDWithoutLosingProfiles(t *testing.T) {
	useTestConfigDir(t)
	load := func() *Store {
		t.Helper()
		store, err := LoadStore()
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	first := load()
	for _, name := range []string{"removed", "edited", "retained"} {
		if err := first.Add(ConnectionConfig{ID: name, Name: name, Type: SQLite}); err != nil {
			t.Fatal(err)
		}
	}
	second, third := load(), load()
	stale := second.Connections[1]
	if err := first.Delete("removed"); err != nil {
		t.Fatal(err)
	}
	if err := first.Add(ConnectionConfig{ID: "new", Name: "new", Type: SQLite}); err != nil {
		t.Fatal(err)
	}
	if err := second.MarkUsed("edited"); err != nil {
		t.Fatal(err)
	}
	if selected, err := third.Update(third.Connections[1], ConnectionConfig{Name: "renamed", Type: SQLite}); err != nil || selected != 0 {
		t.Fatalf("updated index = %d, error = %v; want index 0 after preceding deletion", selected, err)
	}
	saved := load().Connections
	if len(saved) != 3 || saved[0].ID != "edited" || saved[0].Name != "renamed" || !saved[0].Active ||
		saved[1].ID != "retained" || saved[2].ID != "new" {
		t.Fatalf("concurrent edit lost profiles, changed identity, or erased usage: %+v", saved)
	}
	if _, err := second.Update(stale, ConnectionConfig{Name: "stale edit", Type: SQLite}); err == nil {
		t.Fatal("a stale editor overwrote the newer edit to the same profile")
	}
	if err := second.MarkUsed("edited"); !errors.Is(err, ErrStaleConnection) {
		t.Fatalf("marking an edited login used: got %v, want stale connection", err)
	}
	if err := first.Delete("edited"); err != nil {
		t.Fatal(err)
	}
	if err := second.MarkUsed("edited"); !errors.Is(err, ErrStaleConnection) {
		t.Fatalf("marking a deleted login used: got %v, want stale connection", err)
	}
}

func TestCompleteStoreCanLoadWithoutWritableLock(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	if err := os.WriteFile(path, []byte(`[{"id":"stable","name":"fixture","type":"sqlite"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory at the lock path makes it impossible to open for writing
	// on every supported platform, even when tests run with elevated rights.
	if err := os.Mkdir(path+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := LoadStore()
	if err != nil || len(store.Connections) != 1 || store.Connections[0].ID != "stable" {
		t.Fatalf("load complete read-only snapshot = %#v, %v", store, err)
	}
	if err := store.MarkUsed("stable"); err == nil {
		t.Fatal("profile mutation succeeded without an advisory lock")
	}
	if _, err := os.Stat(path + connectionsBackupSuffix); !os.IsNotExist(err) {
		t.Fatalf("read-only load wrote a recovery copy: %v", err)
	}
}

func TestConcurrentProfileAddsPreserveEveryEntry(t *testing.T) {
	useTestConfigDir(t)
	const workers = 8
	results := make(chan error, workers)
	start := make(chan struct{})
	for range workers {
		store, err := LoadStore()
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			<-start
			results <- store.Add(ConnectionConfig{Name: "parallel", Type: SQLite})
		}()
	}
	close(start)
	for range workers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	saved, err := LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Connections) != workers {
		t.Fatalf("saved %d out of %d concurrently added profiles", len(saved.Connections), workers)
	}
}

func TestStoreAddRejectsDuplicateConnectionID(t *testing.T) {
	dir := useTestConfigDir(t)
	store := &Store{configPath: filepath.Join(dir, "connections.json")}
	if err := store.Add(ConnectionConfig{ID: "stable-id", Name: "one", Type: PostgreSQL}); err != nil {
		t.Fatalf("first Add() error = %v", err)
	}
	if err := store.Add(ConnectionConfig{ID: "stable-id", Name: "two", Type: MySQL}); err == nil {
		t.Fatal("second Add() accepted a duplicate ID")
	}
	if len(store.Connections) != 1 {
		t.Fatalf("duplicate Add() changed store length to %d", len(store.Connections))
	}
}

func TestLoadStoreRejectsDuplicatePersistedConnectionIDs(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	data := []byte(`[
  {"id":"duplicate","name":"one","type":"postgresql"},
  {"id":"duplicate","name":"two","type":"mysql"}
]`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write duplicate connections: %v", err)
	}

	store, err := LoadStore()
	if err == nil {
		t.Fatal("LoadStore() accepted duplicate persisted IDs")
	}
	if store == nil || len(store.Connections) != 2 {
		t.Fatalf("LoadStore() should retain decoded connections for diagnosis: %#v", store)
	}
}

func TestStoreSaveMaintainsPrivateRecoveryGenerations(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	store := &Store{configPath: path}

	if err := store.Add(ConnectionConfig{ID: "one", Name: "primary", Type: PostgreSQL}); err != nil {
		t.Fatalf("first Add() error = %v", err)
	}
	if err := store.Add(ConnectionConfig{ID: "two", Name: "analytics", Type: MySQL}); err != nil {
		t.Fatalf("second Add() error = %v", err)
	}

	vault, err := connectionsRecoveryFilePath()
	if err != nil {
		t.Fatal(err)
	}
	var current, mirror, previous, vaultCurrent, vaultPrevious []ConnectionConfig
	for candidate, target := range map[string]*[]ConnectionConfig{
		path:                                   &current,
		path + connectionsBackupSuffix:         &mirror,
		path + connectionsPreviousBackupSuffix: &previous,
		vault:                                  &vaultCurrent,
		vault + ".previous":                    &vaultPrevious,
	} {
		data, err := os.ReadFile(candidate)
		if err != nil {
			t.Fatalf("read %s: %v", candidate, err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatalf("decode %s: %v", candidate, err)
		}
		if runtime.GOOS != "windows" {
			info, err := os.Stat(candidate)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Fatalf("%s mode = %o, want 600", candidate, got)
			}
		}
	}
	if len(current) != 2 || len(mirror) != 2 {
		t.Fatalf("primary/mirror counts = %d/%d, want 2/2", len(current), len(mirror))
	}
	if len(previous) != 1 || previous[0].ID != "one" {
		t.Fatalf("previous generation = %#v, want first saved state", previous)
	}
	if len(vaultCurrent) != 2 || len(vaultPrevious) != 1 || vaultPrevious[0].ID != "one" {
		t.Fatalf("state-vault generations = %#v / %#v", vaultCurrent, vaultPrevious)
	}
}

func TestLoadStoreRestoresMissingPrimaryFromRecoveryCopy(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	store := &Store{configPath: path}
	if err := store.Add(ConnectionConfig{ID: "stable", Name: "production", Type: PostgreSQL}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore() error = %v", err)
	}
	if len(reloaded.Connections) != 1 || reloaded.Connections[0].ID != "stable" {
		t.Fatalf("recovered connections = %#v", reloaded.Connections)
	}
	if !strings.Contains(reloaded.RecoveryNotice(), connectionsBackupSuffix) {
		t.Fatalf("recovery notice = %q", reloaded.RecoveryNotice())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("primary was not restored: %v", err)
	}
}

func TestLoadStoreRestoresAfterWholeConfigDirectoryDisappears(t *testing.T) {
	dir := useTestConfigDir(t)
	store, err := LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(ConnectionConfig{ID: "stable", Name: "production", Type: PostgreSQL}); err != nil {
		t.Fatal(err)
	}
	vault, err := connectionsRecoveryFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vault); err != nil {
		t.Fatalf("state recovery vault missing: %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore() error = %v", err)
	}
	if len(reloaded.Connections) != 1 || reloaded.Connections[0].ID != "stable" {
		t.Fatalf("recovered connections = %#v", reloaded.Connections)
	}
	if !strings.Contains(reloaded.RecoveryNotice(), "profile-recovery") {
		t.Fatalf("recovery notice = %q", reloaded.RecoveryNotice())
	}
	if _, err := os.Stat(filepath.Join(dir, "connections.json")); err != nil {
		t.Fatalf("primary profile was not rebuilt: %v", err)
	}
}

func TestRecoveryVaultIsolatedByConfigDirectory(t *testing.T) {
	first := useTestConfigDir(t)
	second := filepath.Join(t.TempDir(), "config") // same basename and state directory
	for _, dir := range []string{first, second} {
		t.Setenv("DBTERM_CONFIG_DIR", dir)
		store, err := LoadStore()
		if err != nil {
			t.Fatal(err)
		}
		if len(store.Connections) != 0 || store.RecoveryNotice() != "" {
			t.Errorf("new config %s imported profiles from another directory", dir)
		}
		settings, err := LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if settings.AgentAccess != DefaultSettings().AgentAccess || len(settings.PinnedTables) != 0 {
			t.Errorf("new config %s inherited agent permissions or pins", dir)
		}

		name := "secondary"
		if dir == first {
			name = "primary"
			settings.AgentAccess = AgentAccessSettings{ConnectionScope: AgentConnectionScopeAll, AllowProfileWrites: true}
		}
		settings.PinnedTables[name] = []string{"orders"}
		if err := SaveSettings(settings); err != nil {
			t.Fatal(err)
		}
		if err := store.Add(ConnectionConfig{ID: name, Name: name, Type: PostgreSQL, Password: "fixture-" + name}); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}

	for dir, name := range map[string]string{first: "primary", second: "secondary"} {
		t.Setenv("DBTERM_CONFIG_DIR", dir)
		store, err := LoadStore()
		if err != nil {
			t.Fatal(err)
		}
		if len(store.Connections) != 1 || store.Connections[0].ID != name || store.Connections[0].Password != "fixture-"+name {
			t.Errorf("config %s did not recover only its own profile and credentials", dir)
		}
		settings, err := LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if settings.AgentAccess.AllowProfileWrites != (dir == first) || len(settings.PinnedTables) != 1 || len(settings.PinnedTables[name]) != 1 {
			t.Errorf("config %s did not recover only its own permissions and pins", dir)
		}
	}
}

func TestLegacyVaultOnlyRestoresDefaultConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("DBTERM_STATE_DIR", "")
	t.Setenv("DBTERM_CONFIG_DIR", t.TempDir())
	state, err := appdirs.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	vault := filepath.Join(state, "profile-recovery")
	if err := persist.SaveJSON(filepath.Join(vault, "connections.json.previous"), []ConnectionConfig{
		{ID: "legacy", Name: "legacy", Type: Turso, AuthToken: "fixture-token"},
	}); err != nil {
		t.Fatal(err)
	}
	legacy := DefaultSettings()
	legacy.AgentAccess = AgentAccessSettings{ConnectionScope: AgentConnectionScopeAll, AllowProfileWrites: true}
	if err := persist.SaveJSON(filepath.Join(vault, settingsFileName), legacy); err != nil {
		t.Fatal(err)
	}

	store, err := LoadStore()
	if err != nil || len(store.Connections) != 0 {
		t.Errorf("custom config trusted an unscoped recovery generation: %v", err)
	}
	settings, err := LoadSettings()
	if err != nil || settings.AgentAccess != DefaultSettings().AgentAccess {
		t.Errorf("custom config trusted unscoped agent permissions: %v", err)
	}

	t.Setenv("DBTERM_CONFIG_DIR", "")
	store, err = LoadStore()
	if err != nil || len(store.Connections) != 1 || store.Connections[0].AuthToken != "fixture-token" {
		t.Errorf("native config lost access to its legacy vault: %v", err)
	}
	settings, err = LoadSettings()
	if err != nil || settings.AgentAccess != legacy.AgentAccess {
		t.Errorf("native config lost access to its legacy settings: %v", err)
	}
}

func TestLoadStoreRestoresCorruptPrimaryAndPreservesEvidence(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	store := &Store{configPath: path}
	if err := store.Add(ConnectionConfig{ID: "stable", Name: "production", Type: PostgreSQL}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadStore()
	if err != nil {
		t.Fatalf("LoadStore() error = %v", err)
	}
	if len(reloaded.Connections) != 1 || reloaded.Connections[0].ID != "stable" {
		t.Fatalf("recovered connections = %#v", reloaded.Connections)
	}
	matches, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("preserved corrupt files = %#v, %v", matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil || string(data) != "{broken" {
		t.Fatalf("preserved corrupt data = %q, %v", data, err)
	}
}

func TestLoadStoreKeepsIntentionalEmptyPrimary(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	if err := persist.SaveJSON(path+connectionsBackupSuffix, []ConnectionConfig{{ID: "old", Name: "old", Type: PostgreSQL}}); err != nil {
		t.Fatal(err)
	}
	if err := persist.SaveJSON(path, []ConnectionConfig{}); err != nil {
		t.Fatal(err)
	}

	store, err := LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	if len(store.Connections) != 0 || store.RecoveryNotice() != "" {
		t.Fatalf("empty primary was not authoritative: %#v, notice %q", store.Connections, store.RecoveryNotice())
	}
}

func TestLoadStoreDoesNotSilentlyIgnoreInvalidRecoveryCopy(t *testing.T) {
	dir := useTestConfigDir(t)
	path := filepath.Join(dir, "connections.json")
	if err := os.WriteFile(path+connectionsBackupSuffix, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := LoadStore()
	if err == nil {
		t.Fatal("LoadStore() silently accepted an invalid recovery copy")
	}
	if store == nil || len(store.Connections) != 0 {
		t.Fatalf("store = %#v", store)
	}
	if !strings.Contains(err.Error(), "no valid connection recovery copy") {
		t.Fatalf("LoadStore() error = %v", err)
	}
}
