package database

import (
	"strings"

	"github.com/shreyam1008/dbterm/internal/config"
)

// IsCheckpointJournalTable recognizes the reserved, random checkpoint object
// namespace. Similar user names outside that exact namespace remain visible.
func IsCheckpointJournalTable(dbType config.DBType, name string) bool {
	prefix, suffix := "", ""
	switch dbType {
	case config.SQLite, config.Turso:
		prefix = "__dbterm_cp_"
	case config.MySQL:
		prefix = "_dbterm_cp_"
		for _, candidate := range []string{"_events", "_gate"} {
			if strings.HasSuffix(name, candidate) {
				suffix = candidate
				break
			}
		}
		if suffix == "" {
			return false
		}
	case config.PostgreSQL:
		prefix = "dbterm_cp_"
		for _, candidate := range []string{".events", ".tables", ".session"} {
			if strings.HasSuffix(name, candidate) {
				suffix = candidate
				break
			}
		}
		if suffix == "" {
			return false
		}
	default:
		return false
	}
	if !strings.HasPrefix(name, prefix) || len(name) != len(prefix)+24+len(suffix) {
		return false
	}
	for _, char := range name[len(prefix) : len(prefix)+24] {
		if !(char >= '0' && char <= '9' || char >= 'a' && char <= 'f') {
			return false
		}
	}
	return true
}

// IsSQLiteCheckpointTrigger also recognizes orphaned triggers whose journal
// table is gone. Their namespace is reserved for both capture and backup.
func IsSQLiteCheckpointTrigger(name string) bool {
	const baseLength = len("__dbterm_cp_") + 24
	if len(name) <= baseLength+1 || name[baseLength] != '_' || !IsCheckpointJournalTable(config.SQLite, name[:baseLength]) {
		return false
	}
	index, action, ok := strings.Cut(name[baseLength+1:], "_")
	if !ok || index == "" || strings.Trim(index, "0123456789") != "" {
		return false
	}
	switch action {
	case "insert", "update", "delete", "probe_insert", "probe_update":
		return true
	default:
		return false
	}
}

// ListTablesQuery returns the appropriate SQL to list user tables for a DB type
func ListTablesQuery(dbType config.DBType) string {
	switch dbType {
	case config.DuckDB:
		return `SELECT schema_name || '.' || table_name FROM duckdb_tables()
WHERE database_name = current_database() AND NOT internal AND NOT temporary ORDER BY schema_name, table_name`
	case config.PostgreSQL:
		return `SELECT table_schema || '.' || table_name AS table_name
FROM information_schema.tables
WHERE table_type = 'BASE TABLE'
  AND table_schema NOT IN ('pg_catalog', 'information_schema')
ORDER BY table_schema, table_name`
	case config.MySQL:
		return `SELECT table_name
FROM information_schema.tables
WHERE table_type = 'BASE TABLE'
  AND table_schema = DATABASE()
ORDER BY table_name`
	case config.SQLite, config.Turso:
		return `SELECT name FROM sqlite_master WHERE type='table' AND substr(name, 1, 7) <> 'sqlite_' COLLATE NOCASE ORDER BY name`
	case config.CloudflareD1:
		return `SELECT name FROM sqlite_master
WHERE type = 'table' AND substr(name, 1, 7) <> 'sqlite_' COLLATE NOCASE
  AND name <> '_cf_METADATA' COLLATE NOCASE
ORDER BY name`
	default:
		return ""
	}
}

// DBObjectType represents a category of database objects for introspection.
type DBObjectType string

const (
	ObjViews            DBObjectType = "Views"
	ObjFunctions        DBObjectType = "Functions"
	ObjTriggers         DBObjectType = "Triggers"
	ObjStoredProcedures DBObjectType = "Procedures"
	ObjExtensions       DBObjectType = "Extensions"
)

// ListObjectsQuery returns the SQL to list objects of a given type, or "" if unsupported.
func ListObjectsQuery(dbType config.DBType, objType DBObjectType) string {
	switch dbType {
	case config.DuckDB:
		if objType == ObjViews {
			return `SELECT schema_name || '.' || view_name FROM duckdb_views()
WHERE database_name = current_database() AND NOT internal AND NOT temporary ORDER BY schema_name, view_name`
		}
	case config.PostgreSQL:
		switch objType {
		case ObjViews:
			return `SELECT table_schema || '.' || table_name AS name
FROM information_schema.views
WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
ORDER BY table_schema, table_name`
		case ObjFunctions:
			return `SELECT routine_schema || '.' || routine_name AS name
FROM information_schema.routines
WHERE routine_schema NOT IN ('pg_catalog', 'information_schema')
  AND routine_type = 'FUNCTION'
ORDER BY routine_schema, routine_name`
		case ObjTriggers:
			return `SELECT trigger_schema || '.' || trigger_name AS name
FROM information_schema.triggers
WHERE trigger_schema NOT IN ('pg_catalog', 'information_schema')
ORDER BY trigger_schema, trigger_name`
		case ObjStoredProcedures:
			return `SELECT routine_schema || '.' || routine_name AS name
FROM information_schema.routines
WHERE routine_schema NOT IN ('pg_catalog', 'information_schema')
  AND routine_type = 'PROCEDURE'
ORDER BY routine_schema, routine_name`
		case ObjExtensions:
			return `SELECT extname FROM pg_extension WHERE extname != 'plpgsql' ORDER BY extname`
		}
	case config.MySQL:
		switch objType {
		case ObjViews:
			return `SELECT table_name
FROM information_schema.views
WHERE table_schema = DATABASE()
ORDER BY table_name`
		case ObjFunctions:
			return `SELECT routine_name
FROM information_schema.routines
WHERE routine_schema = DATABASE()
  AND routine_type = 'FUNCTION'
ORDER BY routine_name`
		case ObjTriggers:
			return `SELECT trigger_name
FROM information_schema.triggers
WHERE trigger_schema = DATABASE()
ORDER BY trigger_name`
		case ObjStoredProcedures:
			return `SELECT routine_name
FROM information_schema.routines
WHERE routine_schema = DATABASE()
  AND routine_type = 'PROCEDURE'
ORDER BY routine_name`
		}
	case config.SQLite, config.Turso, config.CloudflareD1:
		switch objType {
		case ObjViews:
			return `SELECT name FROM sqlite_master WHERE type='view' ORDER BY name`
		case ObjTriggers:
			return `SELECT name FROM sqlite_master WHERE type='trigger' ORDER BY name`
		}
	}
	return ""
}

// SupportedObjectTypes returns the object types supported for introspection by a DB type.
func SupportedObjectTypes(dbType config.DBType) []DBObjectType {
	switch dbType {
	case config.DuckDB:
		return []DBObjectType{ObjViews}
	case config.PostgreSQL:
		return []DBObjectType{ObjViews, ObjFunctions, ObjTriggers, ObjStoredProcedures, ObjExtensions}
	case config.MySQL:
		return []DBObjectType{ObjViews, ObjFunctions, ObjTriggers, ObjStoredProcedures}
	case config.SQLite, config.Turso, config.CloudflareD1:
		return []DBObjectType{ObjViews, ObjTriggers}
	default:
		return nil
	}
}

// ListDatabasesQuery returns the SQL to list databases in a server instance.
func ListDatabasesQuery(dbType config.DBType) string {
	switch dbType {
	case config.PostgreSQL:
		return `SELECT datname
FROM pg_database
WHERE datistemplate = false
  AND has_database_privilege(datname, 'CONNECT')
ORDER BY datname`
	case config.MySQL:
		return `SELECT schema_name
FROM information_schema.schemata
WHERE schema_name NOT IN ('information_schema', 'mysql', 'performance_schema', 'sys')
ORDER BY schema_name`
	default:
		return ""
	}
}

// ListDatabaseSizesQuery returns the SQL to list databases with their estimated sizes.
func ListDatabaseSizesQuery(dbType config.DBType) string {
	switch dbType {
	case config.PostgreSQL:
		return `SELECT datname, pg_database_size(datname) AS size FROM pg_database WHERE datistemplate = false ORDER BY datname`
	case config.MySQL:
		return `SELECT table_schema AS datname, SUM(data_length + index_length) AS size FROM information_schema.tables GROUP BY table_schema ORDER BY table_schema`
	default:
		return ""
	}
}
