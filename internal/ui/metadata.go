package ui

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
)

func (a *App) showSelectedTableMetadata() {
	if a.db == nil {
		a.ShowAlert(fmt.Sprintf("%s Connect to a database first.", iconInfo), "main")
		return
	}
	tableName := a.selectedTable
	if selection := a.currentSidebarSelection(); selection.table != "" {
		tableName = selection.table
	}
	if tableName == "" {
		a.ShowAlert(fmt.Sprintf("%s Select a table first, then inspect its schema.", iconInfo), "main")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	var canceled atomic.Bool
	loadingToken := a.showLoadingModal(fmt.Sprintf("%s Inspecting %s...", iconTables, tableName),
		withLoadingCancel("Press Esc to cancel schema inspection.", func() {
			canceled.Store(true)
			cancel()
		}))

	source := a.metadataSource()
	go func() {
		defer cancel()
		summary, err := source.buildSelectedTableMetadata(ctx, tableName)
		a.app.QueueUpdateDraw(func() {
			if !a.finishLoadingModal(loadingToken) {
				return
			}
			if canceled.Load() {
				a.ShowAlert(fmt.Sprintf("%s Schema inspection canceled for %s.", iconWarn, tview.Escape(tableName)), "main")
				return
			}
			if err != nil {
				a.ShowAlert(fmt.Sprintf("%s Could not inspect %s:\n\n%s", iconWarn, tview.Escape(tableName), tview.Escape(err.Error())), "main")
				return
			}
			a.showMetadataModal(tableName, summary)
		})
	}()
}

func (a *App) showMetadataModal(tableName, summary string) {
	view := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(true).
		SetText(summary)
	view.SetBorder(true).
		SetTitle(fmt.Sprintf(" %s Structure: %s [yellow](Esc/Enter to close)[-] ", iconDatabase, tview.Escape(tableName))).
		SetBorderColor(surface1).
		SetTitleColor(mauve).
		SetBackgroundColor(mantle)

	view.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyEnter {
			a.pages.RemovePage("tableMetadata")
			a.restorePageFocus("main", nil)
			return nil
		}
		return event
	})

	frame := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(view, 0, 4, true).
			AddItem(nil, 0, 1, false),
			0, 4, true).
		AddItem(nil, 0, 1, false)

	a.pages.AddPage("tableMetadata", frame, true, true)
	a.app.SetFocus(view)
}

// Cancellation hands control back before the driver's final read returns.
// Keep the pool, namespace and display identity together for every query.
type metadataSource struct {
	db        *sql.DB
	dbType    config.DBType
	dbName    string
	namespace string
	profile   *config.ConnectionConfig
}

func (a *App) metadataSource() metadataSource {
	return metadataSource{
		db: a.db, dbType: a.dbType, dbName: a.dbName,
		namespace: a.defaultObjectNamespace(""), profile: a.currentConnectionConfig(),
	}
}

func (a metadataSource) buildSelectedTableMetadata(ctx context.Context, tableName string) (string, error) {
	switch a.dbType {
	case config.DuckDB:
		return a.buildDuckDBTableMetadata(ctx, tableName)
	case config.PostgreSQL:
		return a.buildPostgresTableMetadata(ctx, tableName)
	case config.MySQL:
		return a.buildMySQLTableMetadata(ctx, tableName)
	case config.SQLite, config.Turso, config.CloudflareD1:
		return a.buildSQLiteTableMetadata(ctx, tableName)
	default:
		return "", fmt.Errorf("schema inspection is not supported for %s", a.dbType)
	}
}

func (a metadataSource) buildDuckDBTableMetadata(ctx context.Context, table string) (string, error) {
	schema, name := splitQualifiedIdentifier(table)
	if schema == "" {
		schema = "main"
	}
	var out strings.Builder
	for _, section := range []struct{ title, query string }{
		{"Columns", `SELECT column_name || '  ' || data_type || IF(is_nullable, '', ' NOT NULL') ||
COALESCE(' DEFAULT ' || column_default, '') FROM duckdb_columns()
WHERE database_name = current_database() AND schema_name = ? AND table_name = ? ORDER BY column_index`},
		{"Constraints", `SELECT constraint_text FROM duckdb_constraints()
WHERE database_name = current_database() AND schema_name = ? AND table_name = ? ORDER BY constraint_index`},
		{"Indexes", `SELECT sql FROM duckdb_indexes()
WHERE database_name = current_database() AND schema_name = ? AND table_name = ? ORDER BY index_name`},
	} {
		rows, err := a.db.QueryContext(ctx, section.query, schema, name)
		if err != nil {
			return "", err
		}
		appendSectionTitle(&out, section.title)
		for rows.Next() {
			var item string
			if err := rows.Scan(&item); err != nil {
				rows.Close()
				return "", err
			}
			appendMetadataItem(&out, item)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", err
		}
		out.WriteByte('\n')
	}
	return out.String(), nil
}

func (a metadataSource) buildPostgresTableMetadata(ctx context.Context, tableName string) (string, error) {
	schemaName, tableOnly := splitQualifiedIdentifier(tableName)
	if schemaName == "" {
		schemaName = a.namespace
	}

	var out strings.Builder
	fmt.Fprintf(&out, "[::b][#89b4fa]%s[-][-]\n\n", tview.Escape(tableName))
	if cfg := a.profile; cfg != nil {
		fmt.Fprintf(&out, "[#a6adc8]Database:[-] %s\n", tview.Escape(nonEmptyOr(cfg.Database, a.dbName)))
	}
	fmt.Fprintf(&out, "[#a6adc8]Schema:[-] %s\n\n", tview.Escape(schemaName))

	appendSectionTitle(&out, "Columns")
	colRows, err := a.db.QueryContext(ctx, `SELECT column_name, data_type, is_nullable, COALESCE(column_default, '')
FROM information_schema.columns
WHERE table_schema = $1 AND table_name = $2
ORDER BY ordinal_position`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer colRows.Close()

	for colRows.Next() {
		var name, dataType, nullable, defaultValue string
		if err := colRows.Scan(&name, &dataType, &nullable, &defaultValue); err != nil {
			return "", err
		}
		line := fmt.Sprintf("%s  [%s]", name, dataType)
		if nullable == "NO" {
			line += " not null"
		}
		if strings.TrimSpace(defaultValue) != "" {
			line += " default=" + defaultValue
		}
		appendMetadataItem(&out, line)
	}

	appendSectionTitle(&out, "Primary / Unique")
	keyRows, err := a.db.QueryContext(ctx, `SELECT tc.constraint_type, tc.constraint_name, kcu.column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_name = kcu.constraint_name
 AND tc.table_schema = kcu.table_schema
 AND tc.table_name = kcu.table_name
WHERE tc.table_schema = $1
  AND tc.table_name = $2
  AND tc.constraint_type IN ('PRIMARY KEY', 'UNIQUE')
ORDER BY tc.constraint_type, tc.constraint_name, kcu.ordinal_position`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer keyRows.Close()
	if err := appendConstraintRows(&out, keyRows, "constraint"); err != nil {
		return "", err
	}

	appendSectionTitle(&out, "Foreign Keys")
	refs, err := loadPostgresForeignKeyReferences(ctx, a.db, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	for _, ref := range refs {
		for _, column := range ref.columns {
			appendMetadataItem(&out, fmt.Sprintf("%s: %s -> %s(%s)", ref.name, column.localColumn, ref.targetTable, column.targetColumn))
		}
	}

	appendSectionTitle(&out, "Indexes")
	indexRows, err := a.db.QueryContext(ctx, `SELECT indexname, indexdef
FROM pg_indexes
WHERE schemaname = $1 AND tablename = $2
ORDER BY indexname`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer indexRows.Close()
	for indexRows.Next() {
		var name, definition string
		if err := indexRows.Scan(&name, &definition); err != nil {
			return "", err
		}
		appendMetadataItem(&out, fmt.Sprintf("%s\n  %s", name, definition))
	}

	return strings.TrimSpace(out.String()), nil
}

func (a metadataSource) buildMySQLTableMetadata(ctx context.Context, tableName string) (string, error) {
	schemaName, tableOnly := splitQualifiedIdentifier(tableName)
	if schemaName == "" {
		schemaName = a.namespace
	}

	var out strings.Builder
	fmt.Fprintf(&out, "[::b][#f9e2af]%s[-][-]\n\n", tview.Escape(tableName))
	fmt.Fprintf(&out, "[#a6adc8]Database:[-] %s\n\n", tview.Escape(schemaName))

	appendSectionTitle(&out, "Columns")
	colRows, err := a.db.QueryContext(ctx, `SELECT column_name, column_type, is_nullable, COALESCE(column_default, ''), column_key, extra
FROM information_schema.columns
WHERE table_schema = ? AND table_name = ?
ORDER BY ordinal_position`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer colRows.Close()
	for colRows.Next() {
		var name, columnType, nullable, defaultValue, columnKey, extra string
		if err := colRows.Scan(&name, &columnType, &nullable, &defaultValue, &columnKey, &extra); err != nil {
			return "", err
		}
		line := fmt.Sprintf("%s  [%s]", name, columnType)
		if nullable == "NO" {
			line += " not null"
		}
		if columnKey != "" {
			line += " key=" + columnKey
		}
		if strings.TrimSpace(extra) != "" {
			line += " " + extra
		}
		if strings.TrimSpace(defaultValue) != "" {
			line += " default=" + defaultValue
		}
		appendMetadataItem(&out, line)
	}

	appendSectionTitle(&out, "Foreign Keys")
	fkRows, err := a.db.QueryContext(ctx, `SELECT constraint_name, column_name, referenced_table_schema, referenced_table_name, referenced_column_name
FROM information_schema.key_column_usage
WHERE table_schema = ?
  AND table_name = ?
  AND referenced_table_name IS NOT NULL
ORDER BY constraint_name, ordinal_position`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer fkRows.Close()
	for fkRows.Next() {
		var name, columnName, refSchema, refTable, refColumn string
		if err := fkRows.Scan(&name, &columnName, &refSchema, &refTable, &refColumn); err != nil {
			return "", err
		}
		appendMetadataItem(&out, fmt.Sprintf("%s: %s -> %s.%s(%s)", name, columnName, refSchema, refTable, refColumn))
	}

	appendSectionTitle(&out, "Indexes")
	indexRows, err := a.db.QueryContext(ctx, `SELECT index_name, non_unique, seq_in_index, column_name
FROM information_schema.statistics
WHERE table_schema = ? AND table_name = ?
ORDER BY index_name, seq_in_index`, schemaName, tableOnly)
	if err != nil {
		return "", err
	}
	defer indexRows.Close()
	for indexRows.Next() {
		var indexName, columnName string
		var nonUnique, seqInIndex int
		if err := indexRows.Scan(&indexName, &nonUnique, &seqInIndex, &columnName); err != nil {
			return "", err
		}
		kind := "unique"
		if nonUnique == 1 {
			kind = "index"
		}
		appendMetadataItem(&out, fmt.Sprintf("%s [%s] #%d %s", indexName, kind, seqInIndex, columnName))
	}

	return strings.TrimSpace(out.String()), nil
}

func (a metadataSource) buildSQLiteTableMetadata(ctx context.Context, tableName string) (string, error) {
	target := quoteIdentifier(a.dbType, tableName)

	var out strings.Builder
	fmt.Fprintf(&out, "[::b][#a6e3a1]%s[-][-]\n\n", tview.Escape(tableName))
	if cfg := a.profile; cfg != nil {
		switch a.dbType {
		case config.SQLite:
			fmt.Fprintf(&out, "[#a6adc8]File:[-] %s\n\n", tview.Escape(nonEmptyOr(cfg.FilePath, cfg.Name)))
		case config.Turso:
			fmt.Fprintf(&out, "[#a6adc8]Host:[-] %s\n\n", tview.Escape(nonEmptyOr(cfg.Host, cfg.Name)))
		case config.CloudflareD1:
			fmt.Fprintf(&out, "[#a6adc8]Database ID:[-] %s\n\n", tview.Escape(nonEmptyOr(cfg.DatabaseID, cfg.Name)))
		}
	}

	appendSectionTitle(&out, "Columns")
	colRows, err := a.db.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info(%s)`, target))
	if err != nil {
		return "", err
	}
	defer colRows.Close()
	for colRows.Next() {
		var cid, notNull, pk int
		var name, dataType string
		var defaultValue sql.NullString
		if err := colRows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			return "", err
		}
		line := fmt.Sprintf("%s  [%s]", name, dataType)
		if notNull == 1 {
			line += " not null"
		}
		if pk > 0 {
			line += fmt.Sprintf(" pk#%d", pk)
		}
		if defaultValue.Valid && strings.TrimSpace(defaultValue.String) != "" {
			line += " default=" + defaultValue.String
		}
		appendMetadataItem(&out, line)
	}

	appendSectionTitle(&out, "Foreign Keys")
	keys, err := database.SQLiteForeignKeys(ctx, a.db, []string{tableName}, "")
	if err != nil {
		return "", err
	}
	for _, key := range keys {
		column := key.TargetColumn.String
		if !key.TargetColumn.Valid {
			column = "unresolved primary key"
		}
		appendMetadataItem(&out, fmt.Sprintf("fk#%d.%d: %s -> %s(%s) on_update=%s on_delete=%s", key.ID, key.Seq, key.Column, key.Target, column, key.OnUpdate, key.OnDelete))
	}

	appendSectionTitle(&out, "Indexes")
	indexRows, err := a.db.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_list(%s)`, target))
	if err != nil {
		return "", err
	}
	defer indexRows.Close()
	for indexRows.Next() {
		var seq int
		var name, origin string
		var unique, partial int
		if err := indexRows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return "", err
		}
		kind := "index"
		if unique == 1 {
			kind = "unique"
		}
		appendMetadataItem(&out, fmt.Sprintf("%s [%s origin=%s partial=%t]", name, kind, origin, partial == 1))
	}

	return strings.TrimSpace(out.String()), nil
}

// Escape the complete item once: brackets around a plain type such as
// [INTEGER] would otherwise turn it into a tview style tag.
func appendMetadataItem(out *strings.Builder, item string) {
	out.WriteString("• ")
	out.WriteString(tview.Escape(item))
	out.WriteByte('\n')
}

func appendSectionTitle(out *strings.Builder, title string) {
	if out == nil {
		return
	}
	out.WriteString(fmt.Sprintf("[#a6adc8]%s[-]\n", title))
}

func appendConstraintRows(out *strings.Builder, rows *sql.Rows, emptyLabel string) error {
	if out == nil || rows == nil {
		return nil
	}

	var wrote bool
	for rows.Next() {
		var constraintType, constraintName, columnName string
		if err := rows.Scan(&constraintType, &constraintName, &columnName); err != nil {
			return err
		}
		wrote = true
		appendMetadataItem(out, fmt.Sprintf("%s [%s] %s", constraintName, strings.ToLower(constraintType), columnName))
	}
	if !wrote {
		appendMetadataItem(out, fmt.Sprintf("no %s metadata", emptyLabel))
	}
	return nil
}
