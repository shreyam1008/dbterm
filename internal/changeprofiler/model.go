package changeprofiler

import (
	"context"
	"database/sql"
	"time"

	"github.com/shreyam1008/dbterm/internal/config"
)

type Status string

const (
	StatusCapturing Status = "capturing"
	StatusActive    Status = "active"
	StatusComparing Status = "comparing"
	StatusComplete  Status = "complete"
	StatusFailed    Status = "failed"
)

type Consistency string

const (
	ConsistencySnapshot   Consistency = "consistent snapshot"
	ConsistencyJournal    Consistency = "committed change journal"
	ConsistencyBestEffort Consistency = "best effort, table by table"
)

type DiffKind string

const (
	DiffInserted DiffKind = "inserted"
	DiffUpdated  DiffKind = "updated"
	DiffDeleted  DiffKind = "deleted"
)

type KeyKind string

const (
	KeyPrimary KeyKind = "primary"
	KeyUnique  KeyKind = "unique"
	KeyRowID   KeyKind = "rowid"
	KeyFullRow KeyKind = "full_row"
)

type Risk string

const (
	RiskKeyless     Risk = "no stable key; updates appear as removed plus added"
	RiskLargeRows   Risk = "large estimated row count"
	RiskLargeBytes  Risk = "large estimated data size"
	RiskLargeDB     Risk = "large SQLite database; per-table size is unknown"
	RiskUnknownSize Risk = "remote table size is unknown"
)

type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Nullable   bool   `json:"nullable"`
	Default    string `json:"default,omitempty"`
	PrimaryPos int    `json:"primary_pos,omitempty"`
}

type TablePlan struct {
	Name           string   `json:"name"`
	Columns        []Column `json:"columns"`
	KeyColumns     []string `json:"key_columns,omitempty"`
	KeyKind        KeyKind  `json:"key_kind"`
	EstimatedRows  int64    `json:"estimated_rows,omitempty"`
	EstimatedBytes int64    `json:"estimated_bytes,omitempty"`
	Risks          []Risk   `json:"risks,omitempty"`
	Included       bool     `json:"included"`
	// Valid only for freshly inspected SQLite metadata, never inferred from
	// a saved column declaration (e.g. INTEGER PRIMARY KEY DESC).
	rowIDPrimary bool
}

type Anchor struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	ConnectionKey   string        `json:"connection_key"`
	ExactKey        string        `json:"exact_key,omitempty"`
	ConnectionLabel string        `json:"connection_label"`
	Engine          config.DBType `json:"engine"`
	TargetLabel     string        `json:"target_label"`
	Status          Status        `json:"status"`
	Consistency     Consistency   `json:"consistency"`
	StartedAt       time.Time     `json:"started_at"`
	LastScannedAt   time.Time     `json:"last_scanned_at,omitempty"`
	FinishedAt      time.Time     `json:"finished_at,omitempty"`
	Inserted        int64         `json:"inserted"`
	Updated         int64         `json:"updated"`
	Deleted         int64         `json:"deleted"`
	SchemaChanges   int64         `json:"schema_changes"`
	Error           string        `json:"error,omitempty"`
	CaptureMode     CaptureMode   `json:"capture_mode,omitempty"`
	CleanupPending  bool          `json:"cleanup_pending,omitempty"`
	snapshotVersion int
}

// Zero means the original, driver-derived encoding. Keep remote projections
// distinct so a reader that only knows version 1 cannot rescan them as raw SQL.
const (
	typedSnapshotVersion  = 1
	remoteSnapshotVersion = 2
)

func snapshotVersionFor(engine config.DBType) int {
	switch engine {
	case config.SQLite, config.DuckDB:
		return typedSnapshotVersion
	case config.Turso, config.CloudflareD1:
		return remoteSnapshotVersion
	default:
		return 0
	}
}

func (a Anchor) sqliteStorageClasses() bool {
	return a.snapshotVersion != 0 && a.Engine.IsSQLiteFamily()
}

// Target retains the original, case-folded lock key so older releases and
// pending journals still exclude a second capture. New server checkpoints
// additionally bind to an exact login. Legacy anchors stored the literal
// database name separately, but did not store a separate user identifier.
type Target struct {
	ConnectionKey string
	ExactKey      string
	Database      string
}

func (t Target) Matches(anchor Anchor) bool {
	return t.ConnectionKey != "" && t.ConnectionKey == anchor.ConnectionKey &&
		(anchor.ExactKey == "" || t.ExactKey == anchor.ExactKey) &&
		(t.Database == "" || t.Database == anchor.TargetLabel)
}

type TableSummary struct {
	Name          string   `json:"name"`
	Inserted      int64    `json:"inserted"`
	Updated       int64    `json:"updated"`
	Deleted       int64    `json:"deleted"`
	SchemaChanged bool     `json:"schema_changed"`
	SchemaDetails string   `json:"schema_details,omitempty"`
	KeyKind       KeyKind  `json:"key_kind"`
	KeyColumns    []string `json:"key_columns"`
	Risk          string   `json:"risk,omitempty"`
}

type Value struct {
	Kind string `json:"kind"`
	Type string `json:"type"`
	Text string `json:"text"`
	Null bool   `json:"null"`
}

type DiffRow struct {
	Table          string           `json:"table"`
	Kind           DiffKind         `json:"kind"`
	Key            string           `json:"key"`
	Before         map[string]Value `json:"before"`
	After          map[string]Value `json:"after"`
	ChangedColumns []string         `json:"changed_columns"`
}

type Activity struct {
	OccurredAt      time.Time
	ConnectionLabel string
	SQL             string
	RowsAffected    int64
}

type Progress struct {
	Phase         string
	Table         string
	TableIndex    int
	TableCount    int
	Rows          int64
	EstimatedRows int64
	Bytes         int64
	Percent       int
	Approximate   bool
	Complete      bool
}

type ProgressFunc func(Progress)

type StartRequest struct {
	Name               string
	ConnectionKey      string
	ExactKey           string
	ConnectionLabel    string
	TargetLabel        string
	Engine             config.DBType
	Tables             []TablePlan
	Mode               CaptureMode
	AllowSourceObjects bool
}

// Queryer is implemented by sql.DB and sql.Tx.
type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
