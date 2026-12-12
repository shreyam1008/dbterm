package changeprofiler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/shreyam1008/dbterm/internal/config"
)

const backupPairPrefix = "backup-pair:"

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
	plans, err := PreflightWithProgress(ctx, before, engine, progress)
	if err != nil {
		return Anchor{}, err
	}
	for i := range plans {
		plans[i].Included = true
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
	base, err := s.startLocked(ctx, before, StartRequest{
		Engine: engine, Mode: CaptureSnapshot, Tables: plans, Name: name + " · " + id[len(id)-8:],
		ConnectionKey: backupPairPrefix + id, ConnectionLabel: evidence, TargetLabel: (&config.ConnectionConfig{Type: engine}).TypeLabel() + " backups",
	}, progress)
	if err != nil {
		return Anchor{}, err
	}
	report, err := s.scanSnapshotLocked(ctx, after, base, true, progress)
	if err != nil {
		if cleanupErr := s.deleteAnchorLocked(context.Background(), base.ID); cleanupErr != nil {
			return Anchor{}, errors.Join(err, fmt.Errorf("remove incomplete comparison %s: %w", base.ID, cleanupErr))
		}
		return Anchor{}, err
	}
	return report, nil
}
