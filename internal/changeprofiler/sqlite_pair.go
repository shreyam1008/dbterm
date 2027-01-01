package changeprofiler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// A cursor owns one projected row. Never advance it until its values have
// been compared and, for changed rows, copied into the report.
type pairCursor struct {
	rows         *sql.Rows
	names, types []string
	values, dest []any
	key, count   int64
	valid        bool
}

func openPairCursor(ctx context.Context, source Queryer, anchor Anchor, plan TablePlan) (*pairCursor, error) {
	rows, names, types, err := queryTableRows(ctx, source, anchor, plan)
	if err != nil {
		return nil, err
	}
	c := &pairCursor{rows: rows, names: names, types: types, values: make([]any, len(names)), dest: make([]any, len(names))}
	for i := range c.values {
		c.dest[i] = &c.values[i]
	}
	return c, nil
}

func (c *pairCursor) next(anchor Anchor, keyColumn int) error {
	c.valid = c.rows.Next()
	if !c.valid {
		return c.rows.Err()
	}
	if err := anchor.scanSnapshotValues(c.rows, c.dest, c.values); err != nil {
		return err
	}
	key, ok := c.values[keyColumn].(int64)
	if !ok || (c.count != 0 && key <= c.key) {
		return fmt.Errorf("unexpected SQLite integer primary key or ordering; check the integrity of both backup images")
	}
	c.key = key
	c.count++
	return nil
}

// Match normalizeCell's storage classes, including malformed text and the
// sign of zero. SQL equality can coerce numbers and apply text collations.
func sameSQLiteValue(a, b any) bool {
	switch v := a.(type) {
	case sql.RawBytes:
		w, ok := b.(sql.RawBytes)
		return ok && bytes.Equal(v, w)
	case float64:
		w, ok := b.(float64)
		return ok && math.Float64bits(v) == math.Float64bits(w)
	case nil, string, invalidSQLiteText, int64, bool:
		return a == b
	default:
		return normalizeCell("", "", a) == normalizeCell("", "", b)
	}
}

func (c *pairCursor) packed() ([]byte, error) {
	raw, err := json.Marshal(normalizedRow(c.names, c.types, c.values))
	if err != nil {
		return nil, err
	}
	return packRow(raw)
}

func (p *sqlitePair) compareTable(ctx context.Context, tx *sql.Tx, anchor Anchor, plan TablePlan, key int, progress ProgressFunc) error {
	left, err := openPairCursor(ctx, p.before, anchor, plan)
	if err != nil {
		return err
	}
	defer left.rows.Close()
	right, err := openPairCursor(ctx, p.after, anchor, plan)
	if err != nil {
		return err
	}
	defer right.rows.Close()
	stmt, err := tx.PrepareContext(ctx, insertDiffSQL)
	if err != nil {
		return err
	}
	defer stmt.Close()
	advanceLeft, advanceRight := true, true
	var last time.Time
	var compared int64
	var changed []string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if advanceLeft {
			if err := left.next(anchor, key); err != nil {
				return err
			}
		}
		if advanceRight {
			if err := right.next(anchor, key); err != nil {
				return err
			}
		}
		if !left.valid && !right.valid {
			break
		}
		advanceLeft = left.valid && (!right.valid || left.key <= right.key)
		advanceRight = right.valid && (!left.valid || right.key <= left.key)
		compared++
		if progress != nil && (compared == 1 || time.Since(last) >= 200*time.Millisecond) {
			progress(Progress{Phase: "comparing", Table: plan.Name, Rows: compared})
			// Cancellation in the callback can close the statement before the
			// next write. Return the cancellation error directly.
			if err := ctx.Err(); err != nil {
				return err
			}
			last = time.Now()
		}
		var kind DiffKind
		changed = changed[:0]
		keyRow := right
		switch {
		case !advanceLeft:
			kind = DiffInserted
		case !advanceRight:
			kind, keyRow = DiffDeleted, left
		default:
			for i, value := range left.values {
				if !sameSQLiteValue(value, right.values[i]) {
					changed = append(changed, left.names[i])
				}
			}
			if len(changed) == 0 {
				continue
			}
			kind = DiffUpdated
		}
		keyCell := normalizeCell(keyRow.names[key], keyRow.types[key], keyRow.key)
		blob, hash, err := encodeRowKey(encodedRow{Cells: []encodedCell{keyCell}}, plan.KeyColumns, plan.KeyKind, 0)
		if err != nil {
			return err
		}
		var before, after []byte
		if advanceLeft {
			before, err = left.packed()
			if err != nil {
				return err
			}
		}
		if advanceRight {
			after, err = right.packed()
			if err != nil {
				return err
			}
		}
		columns := []byte("[]")
		if len(changed) > 0 {
			columns, err = json.Marshal(changed)
			if err != nil {
				return err
			}
		}
		if _, err := stmt.ExecContext(ctx, anchor.ID, plan.Name, hash, blob, kind, before, after, columns); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE profiler_tables SET baseline_rows=? WHERE anchor_id=? AND table_name=?`, left.count, anchor.ID, plan.Name); err != nil {
		return err
	}
	if progress != nil {
		progress(Progress{Phase: "comparing", Table: plan.Name, Rows: compared, Complete: true})
	}
	return ctx.Err()
}
