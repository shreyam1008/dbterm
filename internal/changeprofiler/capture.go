package changeprofiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/d1sql"
	"github.com/shreyam1008/dbterm/internal/database"
)

func (s *Store) Start(ctx context.Context, source *sql.DB, request StartRequest, progress ProgressFunc) (Anchor, error) {
	if s == nil || s.db == nil {
		return Anchor{}, fmt.Errorf("change profiler store is not open")
	}
	if source == nil {
		return Anchor{}, fmt.Errorf("source database is required")
	}
	release, err := s.lockJournalOperation()
	if err != nil {
		return Anchor{}, err
	}
	defer release()
	return s.startLocked(ctx, source, request, progress, nil)
}

func (s *Store) startLocked(ctx context.Context, source *sql.DB, request StartRequest, progress ProgressFunc, pair *sqlitePair) (Anchor, error) {
	// A second spelling of the same SQLite file (including pre-upgrade
	// relative paths) must not bypass the catalog's per-connection lock.
	if request.Engine == config.SQLite {
		var check Queryer = source
		if pair != nil {
			check = pair.before
		}
		if err := checkSQLiteJournalConflict(ctx, check); err != nil {
			return Anchor{}, err
		}
	}
	if request.Mode == CaptureJournal {
		return s.startJournal(ctx, source, request, progress)
	}
	if request.Mode != "" && request.Mode != CaptureSnapshot {
		return Anchor{}, fmt.Errorf("unknown checkpoint capture mode %q", request.Mode)
	}
	request.Name = strings.TrimSpace(request.Name)
	if request.Name == "" || strings.TrimSpace(request.ConnectionKey) == "" {
		return Anchor{}, fmt.Errorf("anchor name and connection identity are required")
	}
	selected := make([]TablePlan, 0, len(request.Tables))
	for _, plan := range request.Tables {
		if plan.Included {
			selected = append(selected, plan)
		}
	}
	if len(selected) == 0 && !isBackupPair(request.ConnectionKey) {
		return Anchor{}, fmt.Errorf("select at least one table")
	}
	id, err := newID()
	if err != nil {
		return Anchor{}, err
	}
	consistency := ConsistencySnapshot
	if request.Engine == config.CloudflareD1 {
		consistency = ConsistencyBestEffort
	}
	now := time.Now().UTC()
	anchor := Anchor{ID: id, Name: request.Name, ConnectionKey: request.ConnectionKey, ExactKey: request.ExactKey,
		ConnectionLabel: request.ConnectionLabel, Engine: request.Engine, TargetLabel: request.TargetLabel,
		Status: StatusCapturing, Consistency: consistency, StartedAt: now}
	anchor.snapshotVersion = snapshotVersionFor(request.Engine)
	var queryer Queryer
	if pair != nil {
		queryer = pair.before
	} else {
		var closeSnapshot func()
		queryer, closeSnapshot, err = beginSnapshot(ctx, source, request.Engine)
		if err != nil {
			return Anchor{}, err
		}
		defer closeSnapshot()
	}
	// Re-read table metadata inside the source snapshot. The review screen is
	// advisory; the baseline must use the exact structure captured at Start.
	fresh := make([]TablePlan, 0, len(selected))
	for index, reviewed := range selected {
		if progress != nil {
			progress(Progress{Phase: "validating", Table: reviewed.Name, TableIndex: index + 1, TableCount: len(selected), Percent: index * 100 / len(selected)})
		}
		plan := reviewed
		if pair == nil { // A staged pair was just inspected in this same transaction.
			var inspectErr error
			plan, inspectErr = inspectTable(ctx, queryer, request.Engine, reviewed.Name)
			if inspectErr != nil {
				return Anchor{}, fmt.Errorf("revalidate table %s: %w", reviewed.Name, inspectErr)
			}
		}
		plan.Included = true
		if isBackupPair(request.ConnectionKey) {
			usePortableIdentity(&plan)
		}
		fresh = append(fresh, plan)
		if progress != nil {
			progress(Progress{Phase: "validating", Table: reviewed.Name, TableIndex: index + 1, TableCount: len(selected), Percent: (index + 1) * 100 / len(selected)})
		}
	}
	selected = fresh
	capturePlans := selected
	if pair != nil {
		pair.planMerge(selected)
		capturePlans = make([]TablePlan, 0, len(selected)-len(pair.mergeKeys))
		for _, plan := range selected {
			if _, merge := pair.mergeKeys[plan.Name]; !merge {
				capturePlans = append(capturePlans, plan)
			}
		}
	}
	meter := newProgressMeter(capturePlans, false)
	allPlans := append([]TablePlan(nil), request.Tables...)
	freshByName := make(map[string]TablePlan, len(selected))
	for _, plan := range selected {
		freshByName[plan.Name] = plan
	}
	for index := range allPlans {
		if freshPlan, ok := freshByName[allPlans[index].Name]; ok {
			allPlans[index] = freshPlan
		}
	}
	if err := s.insertAnchor(ctx, anchor, allPlans); err != nil {
		return Anchor{}, err
	}

	for _, plan := range capturePlans {
		if err := ctx.Err(); err != nil {
			_ = s.deleteAnchorLocked(context.Background(), id)
			return Anchor{}, err
		}
		if progress != nil {
			progress(meter.decorate(Progress{Phase: "capturing", Table: plan.Name}, false))
		}
		tableProgress := ProgressFunc(nil)
		if progress != nil {
			tableProgress = func(event Progress) { progress(meter.decorate(event, false)) }
		}
		count, err := s.captureBaselineTable(ctx, queryer, anchor, plan, tableProgress)
		if err != nil {
			_ = s.deleteAnchorLocked(context.Background(), id)
			return Anchor{}, fmt.Errorf("capture %s: %w", plan.Name, err)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE profiler_tables SET baseline_rows = ? WHERE anchor_id = ? AND table_name = ?`, count, id, plan.Name); err != nil {
			_ = s.deleteAnchorLocked(context.Background(), id)
			return Anchor{}, err
		}
		if progress != nil {
			progress(meter.decorate(Progress{Phase: "capturing", Table: plan.Name, Rows: count}, true))
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE profiler_anchors SET status = 'active' WHERE id = ? AND status = 'capturing'`, id); err != nil {
		_ = s.deleteAnchorLocked(context.Background(), id)
		return Anchor{}, err
	}
	anchor.Status = StatusActive
	return anchor, nil
}

func (s *Store) insertAnchor(ctx context.Context, anchor Anchor, plans []TablePlan) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO profiler_anchors
		(id,name,connection_key,connection_label,engine,target_label,status,consistency,started_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, anchor.ID, anchor.Name, anchor.ConnectionKey, anchor.ConnectionLabel,
		anchor.Engine, anchor.TargetLabel, anchor.Status, anchor.Consistency, formatTime(anchor.StartedAt))
	if err != nil {
		return fmt.Errorf("create named anchor: %w", err)
	}
	if anchor.ExactKey != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO profiler_targets(anchor_id, exact_key) VALUES(?,?)`, anchor.ID, anchor.ExactKey); err != nil {
			return fmt.Errorf("bind checkpoint to login: %w", err)
		}
	}
	if anchor.snapshotVersion != 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO profiler_snapshot_encodings(anchor_id,version) VALUES(?,?)`, anchor.ID, anchor.snapshotVersion); err != nil {
			return fmt.Errorf("record snapshot encoding: %w", err)
		}
	}
	for _, plan := range plans {
		columns, _ := json.Marshal(plan.Columns)
		keys, _ := json.Marshal(plan.KeyColumns)
		_, schemaHash, err := tableSchemaPayload(plan)
		if err != nil {
			return err
		}
		risks := make([]string, len(plan.Risks))
		for index := range plan.Risks {
			risks[index] = string(plan.Risks[index])
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO profiler_tables
			(anchor_id,table_name,columns_json,key_columns_json,key_kind,schema_hash,included,risk)
			VALUES(?,?,?,?,?,?,?,?)`, anchor.ID, plan.Name, columns, keys, plan.KeyKind, schemaHash, plan.Included, strings.Join(risks, "; ")); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func beginSnapshot(ctx context.Context, db *sql.DB, engine config.DBType) (Queryer, func(), error) {
	if engine == config.CloudflareD1 {
		return db, func() {}, nil
	}
	options := &sql.TxOptions{}
	switch engine {
	case config.PostgreSQL, config.MySQL:
		options.Isolation = sql.LevelRepeatableRead
		options.ReadOnly = true
	case config.SQLite, config.Turso, config.DuckDB:
		options = nil
	}
	tx, err := db.BeginTx(ctx, options)
	if err != nil {
		return nil, func() {}, fmt.Errorf("start consistent change profiler snapshot: %w", err)
	}
	return tx, func() { _ = tx.Rollback() }, nil
}

func (s *Store) captureBaselineTable(ctx context.Context, source Queryer, anchor Anchor, plan TablePlan, progress ProgressFunc) (int64, error) {
	rows, names, types, err := queryTableRows(ctx, source, anchor, plan)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO profiler_baseline_rows
		(anchor_id,table_name,key_hash,key_blob,row_hash,row_blob) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer statement.Close()
	values := make([]any, len(names))
	pointers := make([]any, len(names))
	for index := range values {
		pointers[index] = &values[index]
	}
	occurrences := map[[sha256.Size]byte]int{}
	integerKey := snapshotIntegerKey(anchor, plan, names, types)
	row := encodedRow{Cells: make([]encodedCell, len(names))}
	var count, bytesRead int64
	lastProgress := time.Time{}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if err := anchor.scanSnapshotValues(rows, pointers, values); err != nil {
			return 0, err
		}
		row.normalize(names, types, values)
		rowBlob, rowHash, keyBlob, keyHash, err := integerKey.identity(row, values, plan, occurrences)
		if err != nil {
			return 0, err
		}
		storedRow, err := packRow(rowBlob)
		if err != nil {
			return 0, err
		}
		if _, err := statement.ExecContext(ctx, anchor.ID, plan.Name, keyHash, keyBlob, rowHash, storedRow); err != nil {
			return 0, err
		}
		count++
		bytesRead += int64(len(rowBlob))
		if progress != nil && (count == 1 || time.Since(lastProgress) >= 200*time.Millisecond) {
			progress(Progress{Phase: "capturing", Table: plan.Name, Rows: count, Bytes: bytesRead})
			lastProgress = time.Now()
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (a Anchor) scanSnapshotValues(rows *sql.Rows, pointers, values []any) error {
	if err := rows.Scan(pointers...); err != nil {
		return err
	}
	if a.sqliteStorageClasses() {
		if a.snapshotVersion == remoteSnapshotVersion {
			if err := database.DecodeRemoteSQLiteValues(a.Engine, values); err != nil {
				return err
			}
		}
		preserveSQLiteStorage(values)
	}
	return nil
}

func preserveSQLiteStorage(values []any) {
	for i, value := range values {
		switch v := value.(type) {
		case []byte:
			// A BLOB in a TEXT column must not share a key with a string.
			// The codec encodes RawBytes as binary regardless of affinity.
			values[i] = sql.RawBytes(v)
		case string:
			if !utf8.ValidString(v) {
				values[i] = invalidSQLiteText(v)
			}
		}
	}
}

func snapshotQuery(anchor Anchor, plan TablePlan) string {
	engine := anchor.Engine
	table := quoteIdentifier(engine, plan.Name)
	remote := anchor.snapshotVersion == remoteSnapshotVersion
	var names []string
	selectColumns := make([]string, 0, len(plan.Columns)+1)
	if plan.KeyKind == KeyRowID {
		rowID := sqliteRowIDAlias(plan.Columns)
		if remote {
			names = append(names, "__dbterm_rowid")
		}
		selectColumns = append(selectColumns, rowID+` AS "__dbterm_rowid"`)
	}
	for _, column := range plan.Columns {
		if remote {
			names = append(names, column.Name)
			continue
		}
		name := quoteName(engine, column.Name)
		expr := name
		if anchor.sqliteStorageClasses() {
			expr = database.SQLiteValueSQL(engine, plan.Name, column.Name) + " AS " + name
		} else if engine == config.DuckDB {
			expr = database.DuckDBColumnSQL(column.Name, column.Type)
		}
		selectColumns = append(selectColumns, expr)
	}
	if remote {
		selectColumns = append(selectColumns, "*")
	}
	query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(selectColumns, ", "), table)
	if plan.KeyKind != KeyFullRow && len(plan.KeyColumns) > 0 {
		order := make([]string, len(plan.KeyColumns))
		for index, column := range plan.KeyColumns {
			if plan.KeyKind == KeyRowID && column == "__dbterm_rowid" {
				order[index] = sqliteRowIDAlias(plan.Columns)
			} else {
				order[index] = quoteName(engine, column)
				if anchor.sqliteStorageClasses() {
					// ORDER BY the raw key, not the +key output alias. The
					// latter forces a temp B-tree even for INTEGER PRIMARY KEY.
					order[index] = table + "." + order[index]
				}
			}
		}
		query += " ORDER BY " + strings.Join(order, ", ")
	}
	if remote {
		return database.RemoteSQLiteProjection(engine, names)(query)
	}
	return query
}

func queryTableRows(ctx context.Context, source Queryer, anchor Anchor, plan TablePlan) (*sql.Rows, []string, []string, error) {
	rows, err := source.QueryContext(ctx, snapshotQuery(anchor, plan))
	if errors.Is(err, d1sql.ErrResultTooLarge) {
		// Separate D1 requests cannot share a snapshot. Splitting a scan
		// here could silently miss or double-count rows under concurrent edits.
		return nil, nil, nil, fmt.Errorf("%w; exclude this table from a new checkpoint or use D1's native backup export", err)
	}
	if err != nil {
		return nil, nil, nil, err
	}
	names, err := rows.Columns()
	if err != nil {
		_ = rows.Close()
		return nil, nil, nil, err
	}
	types := make([]string, len(names))
	if anchor.snapshotVersion != 0 {
		want := len(plan.Columns)
		if plan.KeyKind == KeyRowID {
			want++
		}
		if len(names) != want {
			_ = rows.Close()
			return nil, nil, nil, fmt.Errorf("expected %d columns for %s, received %d", want, plan.Name, len(names))
		}
		// Projections can change driver metadata. Keep the source type in
		// reports and key hashes, accounting for a synthetic rowid prefix.
		offset := len(names) - len(plan.Columns)
		if offset == 1 {
			types[0] = "INTEGER"
		}
		for i, column := range plan.Columns {
			types[offset+i] = column.Type
		}
		return rows, names, types, nil
	}
	columnTypes, _ := rows.ColumnTypes()
	for index := range columnTypes {
		if index < len(types) && columnTypes[index] != nil {
			types[index] = columnTypes[index].DatabaseTypeName()
		}
	}
	return rows, names, types, nil
}

func equalBytes(left, right []byte) bool { return bytes.Equal(left, right) }

var errBaselineNotFound = errors.New("baseline row not found")
