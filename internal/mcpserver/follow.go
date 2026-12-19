package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"github.com/shreyam1008/dbterm/internal/readsql"
)

const maxRelationships = 50

func (s *service) followRecord(ctx context.Context, input followRecordInput) (followRecordOutput, error) {
	auditID := s.auditID()
	started := time.Now()
	if len(input.Key) == 0 {
		return followRecordOutput{}, fmt.Errorf("at least one key column is required [%s]", auditID)
	}
	// JSON numbers in an untyped key are decoded into float64. A rounded
	// identifier can select a different, equally unique row.
	for _, value := range input.Key {
		if number, ok := value.(float64); ok && math.Abs(number) >= 1<<53 {
			return followRecordOutput{}, fmt.Errorf("provide large key values as decimal strings to avoid rounding [%s]", auditID)
		}
	}
	if _, _, err := splitTableName(input.Table); err != nil {
		return followRecordOutput{}, fmt.Errorf("invalid source table [%s]: %w", auditID, err)
	}
	cfg, err := s.resolveConnection(input.ConnectionID)
	if err != nil {
		return followRecordOutput{}, fmt.Errorf("resolve connection [%s]: %w", auditID, err)
	}
	db, queryCtx, closeFn, err := s.connect(ctx, cfg)
	if err != nil {
		return followRecordOutput{}, fmt.Errorf("follow record failed [%s]: %w", auditID, err)
	}
	defer closeFn()
	q, finish, err := readsql.Begin(queryCtx, db, cfg)
	if err != nil {
		return followRecordOutput{}, fmt.Errorf("follow record failed [%s]: %s", auditID, redactError(err, cfg))
	}
	defer finish()

	sourceResult, err := s.selectExact(queryCtx, q, cfg.Type, input.Table, input.Key, 1)
	if err != nil {
		return followRecordOutput{}, fmt.Errorf("load source record [%s]: %s", auditID, redactError(err, cfg))
	}
	if len(sourceResult.Rows) == 0 {
		return followRecordOutput{}, fmt.Errorf("source record not found [%s]", auditID)
	}
	if sourceResult.Truncated {
		return followRecordOutput{}, fmt.Errorf("key matched more than one source record; provide a unique key [%s]", auditID)
	}
	source := sourceResult.Rows[0]
	perLink := input.RowsPerLink
	if perLink <= 0 {
		perLink = 5
	}
	if perLink > 20 {
		perLink = 20
	}
	result := followRecordOutput{SourceTable: input.Table, Source: source, Related: []relatedRows{}, AuditID: auditID}
	usedBytes := encodedSize(result)
	if usedBytes > s.limits.maxOutputBytes {
		return followRecordOutput{}, fmt.Errorf("source record exceeds output limit [%s]", auditID)
	}

	outgoing, err := loadForeignKeysWith(queryCtx, q, cfg, input.Table)
	if err != nil {
		return followRecordOutput{}, fmt.Errorf("load outgoing relationships [%s]: %s", auditID, redactError(err, cfg))
	}
	full := false
	for _, fk := range outgoing {
		rows, err := s.selectRelated(queryCtx, q, cfg.Type, input, fk, true, source, perLink)
		if err != nil {
			return followRecordOutput{}, fmt.Errorf("follow outgoing relationship %s [%s]: %s", fk.Name, auditID, redactError(err, cfg))
		}
		if rows == nil {
			continue
		}
		relation, fits := boundedRelationship(relatedRows{Direction: "outgoing", Constraint: fk.Name, Table: fk.TargetTable, Rows: rows.Rows, Truncated: rows.Truncated}, &usedBytes, s.limits.maxOutputBytes)
		if !fits {
			result.Truncated = true
			full = true
			break
		}
		result.Related = append(result.Related, relation)
		result.Truncated = result.Truncated || relation.Truncated
		if len(result.Related) >= maxRelationships {
			result.Truncated = true
			full = true
			break
		}
	}

	if !full {
		if err := s.followIncoming(queryCtx, q, cfg, input, &result, &usedBytes, perLink); err != nil {
			return followRecordOutput{}, fmt.Errorf("follow incoming relationships [%s]: %s", auditID, redactError(err, cfg))
		}
	}
	s.logAudit(auditID, "follow_record", cfg.ID, "ok", fmt.Sprintf("relationships=%d", len(result.Related)), started)
	return result, nil
}

func (s *service) followIncoming(queryCtx context.Context, q readsql.Queryer, cfg config.ConnectionConfig, input followRecordInput, result *followRecordOutput, usedBytes *int, perLink int) error {
	tables, tablesTruncated, err := listTablesWith(queryCtx, q, cfg.Type, s.limits.maxTables)
	if err != nil {
		return err
	}
	result.Truncated = result.Truncated || tablesTruncated
	var incoming map[string][]foreignKeyInfo
	if cfg.Type.IsSQLiteFamily() {
		_, target, _ := splitTableName(input.Table)
		keys, err := database.SQLiteForeignKeys(queryCtx, q, tables, target)
		if err != nil {
			return err
		}
		incoming = sqliteKeysByTable(keys)
	}
	for _, table := range tables {
		fks := incoming[table]
		if incoming == nil {
			fks, err = loadForeignKeysWith(queryCtx, q, cfg, table)
			if err != nil {
				return err
			}
		}
		for _, fk := range fks {
			if !sameTable(cfg, fk.TargetTable, input.Table) {
				continue
			}
			rows, err := s.selectRelated(queryCtx, q, cfg.Type, input, fk, false, result.Source, perLink)
			if err != nil {
				return err
			}
			if rows == nil {
				continue
			}
			relation, fits := boundedRelationship(relatedRows{Direction: "incoming", Constraint: fk.Name, Table: table, Rows: rows.Rows, Truncated: rows.Truncated}, usedBytes, s.limits.maxOutputBytes)
			if !fits {
				result.Truncated = true
				return nil
			}
			result.Related = append(result.Related, relation)
			result.Truncated = result.Truncated || relation.Truncated
			if len(result.Related) >= maxRelationships {
				result.Truncated = true
				return nil
			}
		}
	}
	return nil
}

func boundedRelationship(relation relatedRows, used *int, maximum int) (relatedRows, bool) {
	header := relation
	header.Rows = []map[string]any{}
	base := encodedSize(header) + 1 // allow for the array separator
	if *used+base > maximum {
		return relatedRows{}, false
	}
	*used += base
	kept := relation.Rows[:0]
	for _, row := range relation.Rows {
		size := encodedSize(row) + 1
		if *used+size > maximum {
			relation.Truncated = true
			break
		}
		*used += size
		kept = append(kept, row)
	}
	relation.Rows = kept
	return relation, true
}

func encodedSize(value any) int {
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(encoded)
}

func (s *service) selectExact(ctx context.Context, q readsql.Queryer, dbType config.DBType, table string, key map[string]any, maxRows int) (queryOutput, error) {
	quotedTable, err := quoteTable(dbType, table)
	if err != nil {
		return queryOutput{}, err
	}
	where, args, err := exactPredicates(dbType, key)
	if err != nil {
		return queryOutput{}, err
	}
	// Bound the generated read at the server as well: remote drivers may
	// buffer the entire response. The extra row detects non-unique keys.
	query := fmt.Sprintf("SELECT * FROM %s AS s WHERE %s LIMIT %d", quotedTable, where, maxRows+1)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return queryOutput{}, err
	}
	return collectRows(rows, maxRows, s.limits)
}

// Keys must never make a round trip through a display value. In
// particular, a BLOB and text can look identical, dates can be driver-parsed,
// and long values can be clipped. Reuse the original bound source predicate.
func (s *service) selectRelated(ctx context.Context, q readsql.Queryer, engine config.DBType, input followRecordInput, fk foreignKeyInfo, outgoing bool, row map[string]any, maxRows int) (*queryOutput, error) {
	table, parent, child := fk.SourceTable, "s.", "r."
	if outgoing {
		table, parent, child = fk.TargetTable, "r.", "s."
	}
	source, err := quoteTable(engine, input.Table)
	if err != nil {
		return nil, err
	}
	// SQLite's catalog returns single names which may contain literal dots.
	related := quoteIdentifier(engine, table)
	if !engine.IsSQLiteFamily() {
		related, err = quoteTable(engine, table)
		if err != nil {
			return nil, err
		}
	}
	where, args, err := exactPredicates(engine, input.Key)
	if err != nil {
		return nil, err
	}
	var conditions []string
	var childColumns []columnInfo
	for _, col := range fk.Columns {
		lookup := col.Target
		if outgoing {
			lookup = col.Source
		}
		value := sourceColumn(engine, row, lookup)
		if value == nil {
			return nil, nil // a NULL or missing component is not a link
		}
		left := parent + quoteIdentifier(engine, col.Target)
		right := child + quoteIdentifier(engine, col.Source)
		if !engine.IsSQLiteFamily() {
			conditions = append(conditions, left+" = "+right)
			continue
		}
		// The parent supplies the collation and affinity. Unary + removes
		// the child's affinity without changing its storage class.
		conditions = append(conditions, left+" = +"+right)
		if outgoing {
			continue
		}
		// Also expose the bare child column for indexed reverse lookups
		// when equality cannot exclude a valid link. In particular, TEXT
		// parent '123' can match INTEGER 123 in a BLOB-affinity child,
		// even though comparing those columns directly returns false.
		switch value.(type) {
		case int64, float64:
		default:
			if childColumns == nil {
				childColumns, err = sqliteColumns(ctx, q, table)
				if err != nil {
					return nil, err
				}
			}
			if !sqliteTextColumn(childColumns, col.Source) {
				continue
			}
		}
		conditions = append(conditions, left+" = "+right)
	}
	query := fmt.Sprintf("SELECT r.* FROM %s AS s JOIN %s AS r ON %s WHERE %s LIMIT %d",
		source, related, strings.Join(conditions, " AND "), where, maxRows+1)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	result, err := collectRows(rows, maxRows, s.limits)
	return &result, err
}

func sqliteTextColumn(columns []columnInfo, name string) bool {
	for _, col := range columns {
		if database.SQLiteNameEqual(col.Name, name) {
			// SQLite tests for INT before checking the text affinity names.
			typ := strings.ToUpper(col.Type)
			return !strings.Contains(typ, "INT") && (strings.Contains(typ, "CHAR") ||
				strings.Contains(typ, "CLOB") || strings.Contains(typ, "TEXT"))
		}
	}
	return false
}

func exactPredicates(dbType config.DBType, values map[string]any) (string, []any, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		if !readsql.SimpleIdentifier(key) {
			return "", nil, fmt.Errorf("unsafe or unsupported column identifier %q", key)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys))
	for _, key := range keys {
		quoted := "s." + quoteIdentifier(dbType, key)
		if values[key] == nil {
			parts = append(parts, quoted+" IS NULL")
			continue
		}
		args = append(args, values[key])
		placeholder := "?"
		if dbType == config.PostgreSQL {
			placeholder = fmt.Sprintf("$%d", len(args))
		}
		parts = append(parts, quoted+" = "+placeholder)
	}
	return strings.Join(parts, " AND "), args, nil
}

func sourceColumn(engine config.DBType, row map[string]any, lookup string) any {
	if value, ok := row[lookup]; ok || (!engine.IsSQLiteFamily() && engine != config.MySQL) {
		return value
	}
	for name, value := range row {
		if database.SQLiteNameEqual(name, lookup) {
			return value
		}
	}
	return nil
}

func sameTable(cfg config.ConnectionConfig, a, b string) bool {
	as, at, aerr := splitTableName(a)
	bs, bt, berr := splitTableName(b)
	if aerr != nil || berr != nil {
		return false
	}

	defaultSchema := ""
	switch cfg.Type {
	case config.PostgreSQL:
		defaultSchema = "public"
	case config.MySQL:
		defaultSchema = cfg.Database
	case config.SQLite, config.Turso, config.CloudflareD1:
		defaultSchema = "main"
	}
	if as == "" {
		as = defaultSchema
	}
	if bs == "" {
		bs = defaultSchema
	}
	if cfg.Type == config.PostgreSQL {
		return as == bs && at == bt
	}
	if cfg.Type.IsSQLiteFamily() {
		return database.SQLiteNameEqual(as, bs) && database.SQLiteNameEqual(at, bt)
	}
	return strings.EqualFold(as, bs) && strings.EqualFold(at, bt)
}

func listTablesWith(ctx context.Context, q readsql.Queryer, dbType config.DBType, max int) ([]string, bool, error) {
	query := database.ListTablesQuery(dbType)
	if query == "" {
		return nil, false, fmt.Errorf("unsupported database type %q", dbType)
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var result []string
	truncated := false
	for rows.Next() {
		if len(result) >= max {
			truncated = true
			break
		}
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, false, err
		}
		result = append(result, name)
	}
	return result, truncated, rows.Err()
}
