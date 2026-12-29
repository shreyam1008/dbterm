package changeprofiler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shreyam1008/dbterm/internal/config"
)

func (s *Store) Scan(ctx context.Context, source *sql.DB, anchorID string, finish bool, progress ProgressFunc) (Anchor, error) {
	anchor, err := s.GetAnchor(ctx, anchorID)
	if err != nil {
		return Anchor{}, err
	}
	if anchor.CaptureMode == CaptureJournal {
		return s.scanJournal(ctx, source, anchor, finish, progress)
	}
	release, err := s.lockJournalOperation()
	if err != nil {
		return Anchor{}, err
	}
	defer release()
	anchor, err = s.GetAnchor(ctx, anchorID)
	if err != nil {
		return Anchor{}, err
	}
	if isBackupPair(anchor.ConnectionKey) {
		return Anchor{}, fmt.Errorf("backup reports cannot be scanned against a live connection")
	}
	return s.scanSnapshotLocked(ctx, source, anchor, finish, progress, nil)
}

func (s *Store) scanSnapshotLocked(ctx context.Context, source *sql.DB, anchor Anchor, finish bool, progress ProgressFunc, pair *sqlitePair) (_ Anchor, returnErr error) {
	anchorID := anchor.ID
	if anchor.Status != StatusActive {
		return Anchor{}, fmt.Errorf("anchor %q is %s, not active", anchor.Name, anchor.Status)
	}
	if anchor.snapshotVersion != 0 && anchor.snapshotVersion != snapshotVersionFor(anchor.Engine) {
		return Anchor{}, fmt.Errorf("anchor %q uses unsupported snapshot encoding %d; use a compatible dbterm build", anchor.Name, anchor.snapshotVersion)
	}
	if anchor.Engine == config.DuckDB && anchor.snapshotVersion == 0 {
		// Early development builds projected different types and lost nested
		// JSON precision. Those keys cannot be upgraded from the stored image.
		incompatible := fmt.Errorf("anchor %q uses an obsolete DuckDB preview encoding. Its baseline and previous report are preserved. Create a new anchor to capture a fresh baseline", anchor.Name)
		if _, err := s.db.ExecContext(ctx, `UPDATE profiler_anchors SET status='failed',error=? WHERE id=? AND status='active'`, incompatible.Error(), anchorID); err != nil {
			return Anchor{}, err
		}
		return Anchor{}, incompatible
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE profiler_anchors SET status = 'comparing', error = '' WHERE id = ? AND status = 'active'`, anchorID); err != nil {
		return Anchor{}, err
	}
	restoreActive := func(scanErr error) {
		_, _ = s.db.ExecContext(context.Background(), `UPDATE profiler_anchors SET status = 'active', error = ? WHERE id = ? AND status = 'comparing'`, scanErr.Error(), anchorID)
	}
	// Registered before the source/local transaction defers, so rollback and
	// connection release always happen before status recovery uses the store.
	defer func() {
		if returnErr != nil {
			restoreActive(returnErr)
		}
	}()

	var queryer Queryer
	var currentPlans []TablePlan
	if pair != nil {
		queryer, currentPlans = pair.after, pair.current
	} else {
		q, closeSnapshot, err := beginSnapshot(ctx, source, anchor.Engine)
		if err != nil {
			return Anchor{}, err
		}
		defer closeSnapshot()
		queryer = q
		currentPlans, err = inspectAllTablesWithProgress(ctx, queryer, anchor.Engine, progress)
		if err != nil {
			return Anchor{}, err
		}
	}
	baselinePlans, err := s.loadPlans(ctx, anchorID)
	if err != nil {
		return Anchor{}, err
	}
	currentByName := make(map[string]TablePlan, len(currentPlans))
	for _, plan := range currentPlans {
		if isBackupPair(anchor.ConnectionKey) {
			usePortableIdentity(&plan)
		}
		currentByName[plan.Name] = plan
	}
	excluded, err := s.excludedTables(ctx, anchorID)
	if err != nil {
		return Anchor{}, err
	}
	for _, table := range excluded {
		delete(currentByName, table)
	}
	if anchor.Engine.IsSQLiteFamily() {
		for _, baseline := range baselinePlans {
			if current, exists := currentByName[baseline.Name]; exists && legacySQLiteIdentityNeedsRecapture(baseline, current) {
				incompatible := fmt.Errorf("anchor %q uses a legacy primary-key identity for table %q that permits NULL values and cannot be upgraded safely. This anchor is marked failed; its baseline and previous report are preserved. Create a new anchor to capture a fresh baseline", anchor.Name, baseline.Name)
				// Release the one-active-anchor slot without deleting historical
				// values. Ordinary scan failures still return to active below.
				if _, err := s.db.ExecContext(ctx, `UPDATE profiler_anchors SET status='failed',error=? WHERE id=? AND status='comparing'`, incompatible.Error(), anchorID); err != nil {
					return Anchor{}, err
				}
				return Anchor{}, incompatible
			}
		}
	}
	baselineNames := make(map[string]bool, len(baselinePlans))
	workPlans := append([]TablePlan(nil), baselinePlans...)
	for _, plan := range baselinePlans {
		baselineNames[plan.Name] = true
	}
	if pair != nil {
		for i, plan := range workPlans {
			if _, merge := pair.mergeKeys[plan.Name]; merge {
				workPlans[i].EstimatedRows = currentByName[plan.Name].EstimatedRows
			}
		}
	}
	var addedPlans []TablePlan
	for name, plan := range currentByName {
		if !baselineNames[name] {
			addedPlans = append(addedPlans, plan)
		}
	}
	sort.Slice(addedPlans, func(i, j int) bool { return addedPlans[i].Name < addedPlans[j].Name })
	workPlans = append(workPlans, addedPlans...)
	meter := newProgressMeter(workPlans, len(addedPlans) == 0 && pair == nil)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Anchor{}, err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`DELETE FROM profiler_seen_rows WHERE anchor_id = ?`,
		`DELETE FROM profiler_diff_rows WHERE anchor_id = ?`,
		`DELETE FROM profiler_schema_events WHERE anchor_id = ?`,
		`DELETE FROM profiler_tables WHERE anchor_id = ? AND baseline_present = 0`,
		`UPDATE profiler_tables SET inserted_count=0, updated_count=0, deleted_count=0, schema_changed=0 WHERE anchor_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, statement, anchorID); err != nil {
			return Anchor{}, err
		}
	}

	for _, baseline := range baselinePlans {
		tableProgress := ProgressFunc(nil)
		if progress != nil {
			progress(meter.decorate(Progress{Phase: "comparing", Table: baseline.Name}, false))
			tableProgress = func(event Progress) { progress(meter.decorate(event, event.Complete)) }
		}
		current, exists := currentByName[baseline.Name]
		if pair != nil {
			if key, merge := pair.mergeKeys[baseline.Name]; merge {
				if err := pair.compareTable(ctx, tx, anchor, current, key, tableProgress); err != nil {
					return Anchor{}, fmt.Errorf("compare %s: %w", baseline.Name, err)
				}
				continue
			}
		}
		if !exists {
			if err := recordSchemaEvent(ctx, tx, anchorID, baseline.Name, "table_dropped", "Table was removed after the anchor"); err != nil {
				return Anchor{}, err
			}
			if err := recordAllDeleted(ctx, tx, anchorID, baseline.Name); err != nil {
				return Anchor{}, err
			}
			if progress != nil {
				progress(meter.decorate(Progress{Phase: "comparing", Table: baseline.Name, Rows: baseline.EstimatedRows, Complete: true}, true))
			}
			continue
		}
		delete(currentByName, baseline.Name)
		_, currentHash, _ := tableSchemaPayload(current)
		_, baselineHash, _ := tableSchemaPayload(baseline)
		schemaChanged := !equalBytes(currentHash, baselineHash)
		if schemaChanged {
			if err := recordSchemaEvent(ctx, tx, anchorID, baseline.Name, "table_structure_changed", schemaChangeDescription(baseline, current)); err != nil {
				return Anchor{}, err
			}
		}
		canPair := sameKey(baseline, current) && columnsContain(current.Columns, baseline.KeyColumns)
		if !canPair {
			if err := recordAllDeleted(ctx, tx, anchorID, baseline.Name); err != nil {
				return Anchor{}, err
			}
			if err := scanCurrentTable(ctx, queryer, tx, anchor, current, nil, tableProgress); err != nil {
				return Anchor{}, err
			}
			continue
		}
		// Preserve the baseline identity while selecting current columns. This
		// pairs rows across ordinary column additions/removals without guessing.
		current.KeyColumns, current.KeyKind = baseline.KeyColumns, baseline.KeyKind
		if err := scanCurrentTable(ctx, queryer, tx, anchor, current, &baseline, tableProgress); err != nil {
			return Anchor{}, fmt.Errorf("compare %s: %w", baseline.Name, err)
		}
	}

	for _, current := range addedPlans {
		columns, _ := json.Marshal(current.Columns)
		keys, _ := json.Marshal(current.KeyColumns)
		_, schemaHash, _ := tableSchemaPayload(current)
		if _, err := tx.ExecContext(ctx, `INSERT INTO profiler_tables
			(anchor_id,table_name,columns_json,key_columns_json,key_kind,schema_hash,included,schema_changed,baseline_present)
			VALUES(?,?,?,?,?,?,1,1,0)`, anchorID, current.Name, columns, keys, current.KeyKind, schemaHash); err != nil {
			return Anchor{}, err
		}
		if err := recordSchemaEvent(ctx, tx, anchorID, current.Name, "table_created", "Table was created after the anchor"); err != nil {
			return Anchor{}, err
		}
		tableProgress := ProgressFunc(nil)
		if progress != nil {
			progress(meter.decorate(Progress{Phase: "comparing", Table: current.Name}, false))
			tableProgress = func(event Progress) { progress(meter.decorate(event, event.Complete)) }
		}
		if err := scanCurrentTable(ctx, queryer, tx, anchor, current, nil, tableProgress); err != nil {
			return Anchor{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE profiler_tables SET
		inserted_count=(SELECT COUNT(*) FROM profiler_diff_rows d WHERE d.anchor_id=profiler_tables.anchor_id AND d.table_name=profiler_tables.table_name AND d.kind='inserted'),
		updated_count=(SELECT COUNT(*) FROM profiler_diff_rows d WHERE d.anchor_id=profiler_tables.anchor_id AND d.table_name=profiler_tables.table_name AND d.kind='updated'),
		deleted_count=(SELECT COUNT(*) FROM profiler_diff_rows d WHERE d.anchor_id=profiler_tables.anchor_id AND d.table_name=profiler_tables.table_name AND d.kind='deleted'),
		schema_changed=CASE WHEN EXISTS(SELECT 1 FROM profiler_schema_events e WHERE e.anchor_id=profiler_tables.anchor_id AND e.table_name=profiler_tables.table_name) THEN 1 ELSE 0 END
		WHERE anchor_id=?`, anchorID); err != nil {
		return Anchor{}, err
	}
	now := time.Now().UTC()
	status := StatusActive
	finishedAt := ""
	if finish {
		status = StatusComplete
		finishedAt = formatTime(now)
		if _, err := tx.ExecContext(ctx, `DELETE FROM profiler_baseline_rows WHERE anchor_id=?`, anchorID); err != nil {
			return Anchor{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM profiler_seen_rows WHERE anchor_id=?`, anchorID); err != nil {
		return Anchor{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE profiler_anchors SET status=?, last_scanned_at=?, finished_at=NULLIF(?,''),
		inserted_count=(SELECT COALESCE(SUM(inserted_count),0) FROM profiler_tables WHERE anchor_id=?),
		updated_count=(SELECT COALESCE(SUM(updated_count),0) FROM profiler_tables WHERE anchor_id=?),
		deleted_count=(SELECT COALESCE(SUM(deleted_count),0) FROM profiler_tables WHERE anchor_id=?),
		schema_count=(SELECT COUNT(*) FROM profiler_schema_events WHERE anchor_id=?), error=''
		WHERE id=?`, status, formatTime(now), finishedAt, anchorID, anchorID, anchorID, anchorID, anchorID); err != nil {
		return Anchor{}, err
	}
	if err := tx.Commit(); err != nil {
		return Anchor{}, err
	}
	if finish {
		_, _ = s.db.ExecContext(context.Background(), `PRAGMA incremental_vacuum(2000)`)
	}
	// A cancel arriving after commit cannot undo the report. Return the
	// durable outcome rather than reporting a cancellation and deleting it.
	return s.GetAnchor(context.WithoutCancel(ctx), anchorID)
}

func (s *Store) loadPlans(ctx context.Context, anchorID string) ([]TablePlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT table_name, columns_json, key_columns_json, key_kind, risk, baseline_rows
		FROM profiler_tables WHERE anchor_id=? AND included=1 AND baseline_present=1 ORDER BY table_name`, anchorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var plans []TablePlan
	for rows.Next() {
		var plan TablePlan
		var columns, keys []byte
		var risk string
		if err := rows.Scan(&plan.Name, &columns, &keys, &plan.KeyKind, &risk, &plan.EstimatedRows); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(columns, &plan.Columns); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(keys, &plan.KeyColumns); err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, rows.Err()
}

func (s *Store) excludedTables(ctx context.Context, anchorID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT table_name FROM profiler_tables WHERE anchor_id=? AND included=0`, anchorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		result = append(result, table)
	}
	return result, rows.Err()
}

func recordAllDeleted(ctx context.Context, tx *sql.Tx, id, table string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO profiler_diff_rows
		(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json)
		SELECT anchor_id,table_name,key_hash,key_blob,'deleted',row_blob,NULL,'[]'
		FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=?`, id, table)
	return err
}

const insertDiffSQL = `INSERT INTO profiler_diff_rows
	(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json) VALUES(?,?,?,?,?,?,?,?)`

func scanCurrentTable(ctx context.Context, source Queryer, tx *sql.Tx, anchor Anchor, plan TablePlan, baseline *TablePlan, progress ProgressFunc) error {
	// For a much smaller source prefer the bulk anti-join for deletes. Only
	// retry a layout mismatch, on the same pinned SQLite read transaction.
	ordered := baseline != nil && baseline.EstimatedRows > maxCompactRows &&
		anchor.Engine == config.SQLite && anchor.snapshotVersion == typedSnapshotVersion &&
		!isBackupPair(anchor.ConnectionKey) && plan.rowIDPrimary &&
		(plan.EstimatedRows <= 0 || plan.EstimatedRows >= baseline.EstimatedRows/4)
	if ordered {
		if _, err := tx.ExecContext(ctx, "SAVEPOINT ordered_scan"); err != nil {
			return err
		}
		err := compareSnapshotRows(ctx, source, tx, anchor, plan, baseline, progress, true)
		if err != nil && err != errUnordered {
			return err
		}
		if err == errUnordered {
			if _, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO ordered_scan"); rollbackErr != nil {
				return rollbackErr
			}
		}
		if _, releaseErr := tx.ExecContext(ctx, "RELEASE ordered_scan"); releaseErr != nil {
			return releaseErr
		}
		if err == nil {
			return nil
		}
	}
	return compareSnapshotRows(ctx, source, tx, anchor, plan, baseline, progress, false)
}

func compareSnapshotRows(ctx context.Context, source Queryer, tx *sql.Tx, anchor Anchor, plan TablePlan, baseline *TablePlan, progress ProgressFunc, tryOrdered bool) error {
	rows, names, types, err := queryTableRows(ctx, source, anchor, plan)
	if err != nil {
		return err
	}
	defer rows.Close()
	lookup, err := tx.PrepareContext(ctx, `SELECT row_hash FROM profiler_baseline_rows
		WHERE anchor_id=? AND table_name=? AND key_hash=? AND key_blob=?`)
	if err != nil {
		return err
	}
	defer lookup.Close()
	beforeValues, err := tx.PrepareContext(ctx, `SELECT row_blob FROM profiler_baseline_rows
		WHERE anchor_id=? AND table_name=? AND key_hash=? AND key_blob=?`)
	if err != nil {
		return err
	}
	defer beforeValues.Close()
	seen, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO profiler_seen_rows(anchor_id,table_name,key_hash,key_blob) VALUES(?,?,?,?)`)
	if err != nil {
		return err
	}
	defer seen.Close()
	diff, err := tx.PrepareContext(ctx, insertDiffSQL)
	if err != nil {
		return err
	}
	defer diff.Close()
	values := make([]any, len(names))
	pointers := make([]any, len(names))
	for index := range values {
		pointers[index] = &values[index]
	}
	occurrences := map[[sha256.Size]byte]int{}
	var count, bytesRead int64
	var index *baselineIndex
	var ordered *orderedBaseline
	integerKey := snapshotIntegerKey(anchor, plan, names, types)
	row := encodedRow{Cells: make([]encodedCell, len(names))}
	lastProgress := time.Time{}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := anchor.scanSnapshotValues(rows, pointers, values); err != nil {
			return err
		}
		// An empty source only needs a bulk copy of the baseline.
		if count == 0 && baseline != nil {
			if tryOrdered && integerKey != nil {
				ordered, err = openOrderedBaseline(ctx, tx, anchor.ID, plan.Name, baseline.EstimatedRows, integerKey.integerLayout)
				if err == nil {
					defer ordered.close()
				}
			} else {
				index, err = loadBaselineIndex(ctx, tx, anchor.ID, plan.Name, baseline.EstimatedRows, integerKey != nil)
			}
			if err != nil {
				return err
			}
		}
		row.normalize(names, types, values)
		rowBlob, rowHash, keyBlob, keyHash, err := integerKey.identity(row, values, plan, occurrences)
		if err != nil {
			return err
		}
		var beforeHash, beforeBlob []byte
		lookupErr := sql.ErrNoRows
		if ordered != nil {
			beforeHash, lookupErr = ordered.match(ctx, keyBlob)
		} else if index != nil {
			beforeHash, lookupErr = index.match(keyHash, keyBlob)
		} else if baseline != nil {
			lookupErr = lookup.QueryRowContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob).Scan(&beforeHash)
		}
		switch {
		case lookupErr == nil:
			if index == nil && ordered == nil {
				if _, err := seen.ExecContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob); err != nil {
					return err
				}
			}
			if !equalBytes(beforeHash, rowHash) {
				if err := beforeValues.QueryRowContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob).Scan(&beforeBlob); err != nil {
					return err
				}
				beforeRow, err := unpackRow(beforeBlob)
				if err != nil {
					return err
				}
				var changed []string
				if anchor.sqliteStorageClasses() {
					changed, err = changedRowColumns(beforeRow, row)
				} else {
					// Other drivers can return non-UTF-8 strings that JSON
					// replaces during encoding. Compare their saved form.
					changed, err = changedColumns(beforeRow, rowBlob)
				}
				if err != nil {
					return err
				}
				afterBlob, err := packRow(rowBlob)
				if err != nil {
					return err
				}
				changedJSON, _ := json.Marshal(changed)
				if _, err := diff.ExecContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob, DiffUpdated, beforeBlob, afterBlob, changedJSON); err != nil {
					return err
				}
			}
		case lookupErr == sql.ErrNoRows:
			afterBlob, err := packRow(rowBlob)
			if err != nil {
				return err
			}
			if _, err := diff.ExecContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob, DiffInserted, nil, afterBlob, `[]`); err != nil {
				return err
			}
		default:
			return lookupErr
		}
		count++
		bytesRead += int64(len(rowBlob))
		if progress != nil && (count == 1 || time.Since(lastProgress) >= 200*time.Millisecond) {
			progress(Progress{Phase: "comparing", Table: plan.Name, Rows: count, Bytes: bytesRead})
			lastProgress = time.Now()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	bulkDelete := baseline != nil
	if count == 0 && baseline != nil {
		if err := recordAllDeleted(ctx, tx, anchor.ID, plan.Name); err != nil {
			return err
		}
		bulkDelete = false
	} else if ordered != nil {
		for ordered.valid {
			if err := ordered.deleteOne(ctx); err != nil {
				return err
			}
		}
		bulkDelete = false
	} else if index != nil {
		bulkDelete, err = index.recordDeletes(ctx, tx, seen, anchor.ID, plan.Name)
		if err != nil {
			return err
		}
	}
	if bulkDelete {
		_, err = tx.ExecContext(ctx, `INSERT INTO profiler_diff_rows
			(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json)
			SELECT b.anchor_id,b.table_name,b.key_hash,b.key_blob,'deleted',b.row_blob,NULL,'[]'
			FROM profiler_baseline_rows b WHERE b.anchor_id=? AND b.table_name=?
			AND NOT EXISTS(SELECT 1 FROM profiler_seen_rows s WHERE s.anchor_id=b.anchor_id AND s.table_name=b.table_name AND s.key_hash=b.key_hash AND s.key_blob=b.key_blob)`, anchor.ID, plan.Name)
		if err != nil {
			return err
		}
	}
	if progress != nil {
		progress(Progress{Phase: "comparing", Table: plan.Name, Rows: count, Bytes: bytesRead, Complete: true})
	}
	return nil
}

func recordSchemaEvent(ctx context.Context, tx *sql.Tx, anchorID, table, kind, details string) error {
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO profiler_schema_events(anchor_id,table_name,kind,details) VALUES(?,?,?,?)`, anchorID, table, kind, details)
	return err
}

func sameKey(left, right TablePlan) bool {
	if left.KeyKind != right.KeyKind || len(left.KeyColumns) != len(right.KeyColumns) {
		return false
	}
	for index := range left.KeyColumns {
		if left.KeyColumns[index] != right.KeyColumns[index] {
			return false
		}
	}
	return true
}

// Older captures treated every declared SQLite PRIMARY KEY as NOT NULL, even
// though ordinary rowid tables allow nullable text/composite/descending keys.
// A metadata correction must not manufacture a schema change and replace every
// row's identity on the next scan. The original captured identities cannot be
// safely rewritten without reading the source at the original point in time.
func legacySQLiteIdentityNeedsRecapture(baseline, current TablePlan) bool {
	if baseline.KeyKind != KeyPrimary || sameKey(baseline, current) || len(baseline.Columns) != len(current.Columns) {
		return false
	}
	correctedNullableKey := false
	for index, before := range baseline.Columns {
		after := current.Columns[index]
		if before.PrimaryPos > 0 && !before.Nullable && after.Nullable {
			correctedNullableKey = true
			after.Nullable = before.Nullable
		}
		if before != after {
			return false
		}
	}
	return correctedNullableKey
}

func columnsContain(columns []Column, names []string) bool {
	available := make(map[string]bool, len(columns)+1)
	for _, column := range columns {
		available[column.Name] = true
	}
	available["__dbterm_rowid"] = true
	for _, name := range names {
		if !available[name] {
			return false
		}
	}
	return true
}

func schemaChangeDescription(before, after TablePlan) string {
	oldNames := make(map[string]Column, len(before.Columns))
	for _, column := range before.Columns {
		oldNames[column.Name] = column
	}
	var changes []string
	seen := map[string]bool{}
	for _, column := range after.Columns {
		seen[column.Name] = true
		old, ok := oldNames[column.Name]
		if !ok {
			changes = append(changes, "added column "+column.Name)
		} else if old.Type != column.Type || old.Nullable != column.Nullable || old.Default != column.Default {
			changes = append(changes, "changed column "+column.Name)
		}
	}
	for _, column := range before.Columns {
		if !seen[column.Name] {
			changes = append(changes, "removed column "+column.Name)
		}
	}
	if !sameKey(before, after) {
		changes = append(changes, "changed row identity")
	}
	if len(changes) == 0 {
		return "Table structure changed"
	}
	return strings.Join(changes, "; ")
}
