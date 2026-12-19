package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SQLiteForeignKey is one ordered component. An omitted target column is
// resolved only when the parent primary key has the same arity.
type SQLiteForeignKey struct {
	Source, Target, Column string
	ID, Seq                int
	TargetColumn           sql.NullString
	OnUpdate, OnDelete     string
}

type sqliteQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// SQLiteForeignKeys reads only the caller's table list, in order. Grouping
// sources cuts round trips on remote SQLite without caching stale DDL.
func SQLiteForeignKeys(ctx context.Context, db sqliteQueryer, tables []string, onlyTarget string) ([]SQLiteForeignKey, error) {
	batch := 64 // below D1's bound-parameter limit
	var keys []SQLiteForeignKey
	for len(tables) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := min(batch, len(tables))
		group, err := sqliteKeyBatch(ctx, db, tables[:n], onlyTarget)
		if err != nil && n > 1 && ctx.Err() == nil {
			// Some providers allow PRAGMA but not its table-valued form.
			// Discard any partial batch, then use single reads for the rest.
			batch = 1
			continue
		}
		if err != nil {
			return nil, err
		}
		keys = append(keys, group...)
		tables = tables[n:]
	}

	// All cursors are closed before querying the parent, including on single
	// connections and inside an MCP read-only transaction.
	parents := make(map[string]map[int]string)
	for start := 0; start < len(keys); {
		first := keys[start]
		end := start + 1
		for end < len(keys) && keys[end].Source == first.Source && keys[end].ID == first.ID {
			end++
		}
		if !first.TargetColumn.Valid {
			pk, ok := parents[first.Target]
			if !ok {
				var err error
				pk, err = sqlitePrimaryKey(ctx, db, first.Target)
				if err != nil {
					return nil, err
				}
				parents[first.Target] = pk
			}
			if len(pk) == end-start {
				for i := start; i < end; i++ {
					keys[i].TargetColumn.String, keys[i].TargetColumn.Valid = pk[keys[i].Seq+1]
				}
			}
		}
		start = end
	}
	return keys, ctx.Err()
}

func sqliteKeyBatch(ctx context.Context, db sqliteQueryer, tables []string, target string) ([]SQLiteForeignKey, error) {
	var rows *sql.Rows
	var err error
	if len(tables) == 1 {
		rows, err = db.QueryContext(ctx, `PRAGMA foreign_key_list(`+sqliteName(tables[0])+`)`)
	} else {
		var query strings.Builder
		query.WriteString(`WITH sources(n,tbl) AS (VALUES `)
		args := make([]any, len(tables))
		for i, table := range tables {
			if i > 0 {
				query.WriteByte(',')
			}
			fmt.Fprintf(&query, "(%d,?)", i)
			args[i] = table
		}
		query.WriteString(`) SELECT s.n,f.id,f.seq,f."table",f."from",f."to",f.on_update,f.on_delete,f."match"
			FROM sources AS s CROSS JOIN pragma_foreign_key_list(s.tbl) AS f ORDER BY s.n,f.id,f.seq`)
		rows, err = db.QueryContext(ctx, query.String(), args...)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []SQLiteForeignKey
	var index int
	var key SQLiteForeignKey
	var match string
	dest := []any{&index, &key.ID, &key.Seq, &key.Target, &key.Column, &key.TargetColumn, &key.OnUpdate, &key.OnDelete, &match}
	if len(tables) == 1 {
		dest = dest[1:]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if index < 0 || index >= len(tables) {
			return nil, fmt.Errorf("unexpected SQLite relationship source index %d", index)
		}
		if target == "" || SQLiteNameEqual(key.Target, target) {
			key.Source = tables[index]
			keys = append(keys, key)
		}
	}
	return keys, rows.Err()
}

// SQLiteNameEqual follows SQLite's ASCII-only case folding. Tables named
// "Café" and "CAFÉ" can coexist and must not share incoming relationships.
func SQLiteNameEqual(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] == b[i] {
			continue
		}
		if lower := a[i] | 0x20; lower < 'a' || lower > 'z' || lower != b[i]|0x20 {
			return false
		}
	}
	return true
}

func sqlitePrimaryKey(ctx context.Context, db sqliteQueryer, table string) (map[int]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+sqliteName(table)+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[int]string)
	for rows.Next() {
		var cid, notNull, pk int
		var name, dataType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		if pk > 0 {
			columns[pk] = name
		}
	}
	return columns, rows.Err()
}
