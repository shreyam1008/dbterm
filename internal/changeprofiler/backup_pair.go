package changeprofiler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/shreyam1008/dbterm/internal/config"
)

const backupPairPrefix = "backup-pair:"

// Only used while both staged SQLite snapshots are pinned. A table missing
// from mergeKeys must have its full baseline captured before comparison.
type sqlitePair struct {
	before, after Queryer
	current       []TablePlan
	mergeKeys     map[string]int
}

func (p *sqlitePair) planMerge(plans []TablePlan) {
	byName := make(map[string]TablePlan, len(p.current))
	for _, plan := range p.current {
		byName[plan.Name] = plan
	}
	p.mergeKeys = make(map[string]int)
	for _, plan := range plans {
		other := byName[plan.Name]
		if !plan.rowIDPrimary || !other.rowIDPrimary || plan.KeyKind != KeyPrimary ||
			!sameKey(plan, other) || !slices.Equal(plan.Columns, other.Columns) {
			continue
		}
		for i, col := range plan.Columns {
			if col.Name == plan.KeyColumns[0] {
				p.mergeKeys[plan.Name] = i
			}
		}
	}
}

func isBackupPair(key string) bool { return strings.HasPrefix(key, backupPairPrefix) }

// VACUUM INTO can renumber implicit rowids. Preserve multiplicity, not
// physical row order, when comparing two independently produced files.
func usePortableIdentity(plan *TablePlan) {
	if plan.KeyKind == KeyRowID {
		plan.KeyKind, plan.KeyColumns = KeyFullRow, nil
		plan.Risks = append(plan.Risks, RiskKeyless)
	}
}

// CompareBackups builds an ordinary finished snapshot report with its
// own identity. Neither side is a saved connection or a resumable live target.
func (s *Store) CompareBackups(ctx context.Context, before, after *sql.DB, engine config.DBType, name, evidence string, progress ProgressFunc) (Anchor, error) {
	if before == nil || after == nil {
		return Anchor{}, fmt.Errorf("both database images are required")
	}
	id, err := newID()
	if err != nil {
		return Anchor{}, err
	}
	// OpenStore performs crash recovery under this same lock. Keep it across
	// both phases, including the short interval with an active baseline.
	release, err := s.lockJournalOperation()
	if err != nil {
		return Anchor{}, err
	}
	defer release()
	var pair *sqlitePair
	var source Queryer = before
	// A shared handle may have just one connection. Use the sequential
	// workflow there instead of waiting for a second transaction.
	if engine == config.SQLite && before != after {
		left, closeLeft, err := beginSnapshot(ctx, before, engine)
		if err != nil {
			return Anchor{}, err
		}
		defer closeLeft()
		right, closeRight, err := beginSnapshot(ctx, after, engine)
		if err != nil {
			return Anchor{}, err
		}
		defer closeRight()
		if err := checkSQLiteJournalConflict(ctx, right); err != nil {
			return Anchor{}, err
		}
		current, err := inspectAllTablesWithProgress(ctx, right, engine, progress)
		if err != nil {
			return Anchor{}, err
		}
		pair = &sqlitePair{before: left, after: right, current: current}
		source = left
	}
	plans, err := inspectAllTablesWithProgress(ctx, source, engine, progress)
	if err != nil {
		return Anchor{}, err
	}
	for i := range plans {
		plans[i].Included = true
	}
	base, err := s.startLocked(ctx, before, StartRequest{
		Engine: engine, Mode: CaptureSnapshot, Tables: plans, Name: name + " · " + id[len(id)-8:],
		ConnectionKey: backupPairPrefix + id, ConnectionLabel: evidence, TargetLabel: (&config.ConnectionConfig{Type: engine}).TypeLabel() + " backups",
	}, progress, pair)
	if err != nil {
		return Anchor{}, err
	}
	report, err := s.scanSnapshotLocked(ctx, after, base, true, progress, pair)
	if err != nil {
		if cleanupErr := s.deleteAnchorLocked(context.Background(), base.ID); cleanupErr != nil {
			return Anchor{}, errors.Join(err, fmt.Errorf("remove incomplete comparison %s: %w", base.ID, cleanupErr))
		}
		return Anchor{}, err
	}
	return report, nil
}
