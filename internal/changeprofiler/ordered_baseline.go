package changeprofiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"

	"github.com/shreyam1008/dbterm/internal/config"
)

type sqliteIntegerKey struct {
	integerLayout
	column int
}

// Derive the exact bytes from the current projection. Even a change in the
// spelling of a declared type can change the stored identity.
func snapshotIntegerKey(anchor Anchor, plan TablePlan, names, types []string) *sqliteIntegerKey {
	if anchor.Engine != config.SQLite || anchor.snapshotVersion != typedSnapshotVersion ||
		!plan.rowIDPrimary || plan.KeyKind != KeyPrimary || len(plan.KeyColumns) != 1 {
		return nil
	}
	i := slices.Index(names, plan.KeyColumns[0])
	if i < 0 || slices.Contains(names[i+1:], names[i]) {
		return nil
	}
	cell := normalizeCell(names[i], types[i], int64(0))
	raw, _, err := encodeRowKey(encodedRow{Cells: []encodedCell{cell}}, plan.KeyColumns, KeyPrimary, 0)
	const marker = `"v":"0"`
	pos := bytes.LastIndex(raw, []byte(marker))
	if err != nil || pos < 0 || len(raw)+19 > 4096 {
		return nil
	}
	pos += len(marker) - 2
	return &sqliteIntegerKey{integerLayout{raw[:pos], raw[pos+1:]}, i}
}

func (k *sqliteIntegerKey) identity(row encodedRow, values []any, plan TablePlan, occurrences map[[sha256.Size]byte]int) (blob, hash, key, digest []byte, err error) {
	if k != nil {
		if n, ok := values[k.column].(int64); ok {
			blob, hash, err = encodeRow(row)
			key = k.encode(n)
			h := sha256.Sum256(key)
			return blob, hash, key, h[:], err
		}
	}
	return encodeIdentity(row, plan.KeyColumns, plan.KeyKind, occurrences)
}

var errUnordered = errors.New("baseline does not match the ordered integer layout")

// The catalog is keyed by digest. Above the compact index budget let SQLite
// sort bounded identities and fingerprints, spilling to temporary storage as
// needed. Fetch the full image only for a change. The cast is a sorting hint;
// every identity, digest and both streams' order are checked independently.
type orderedBaseline struct {
	integerLayout
	rows                   *sql.Rows
	remove                 *sql.Stmt
	id, table              string
	hash, key, fingerprint []byte
	before, current        int64
	read, expected         int64
	started, valid         bool
}

func openOrderedBaseline(ctx context.Context, tx *sql.Tx, id, table string, expected int64, layout integerLayout) (*orderedBaseline, error) {
	remove, err := tx.PrepareContext(ctx, copyDeletedSQL)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT
		CASE WHEN typeof(key_hash)='blob' AND length(key_hash)=32 THEN key_hash END,
		CASE WHEN typeof(key_blob)='blob' AND length(key_blob)<=4096 THEN key_blob END,
		CASE WHEN length(row_hash)=32 THEN row_hash END
		FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=?
		ORDER BY CAST(substr(key_blob,?,21) AS INTEGER)`, id, table, len(layout.prefix)+1)
	if err != nil {
		remove.Close()
		return nil, err
	}
	return &orderedBaseline{integerLayout: layout, rows: rows, remove: remove, id: id, table: table, expected: expected}, nil
}

func (b *orderedBaseline) close() {
	b.rows.Close()
	b.remove.Close()
}

func (b *orderedBaseline) next(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.valid = b.rows.Next()
	if !b.valid {
		if err := b.rows.Err(); err != nil {
			return err
		}
		if b.read != b.expected {
			return errUnordered
		}
		return nil
	}
	if err := b.rows.Scan(&b.hash, &b.key, &b.fingerprint); err != nil {
		return err
	}
	n, ok := b.number(b.key)
	if !ok || b.read >= b.expected || (b.read > 0 && n <= b.before) ||
		len(b.fingerprint) != sha256.Size || len(b.hash) != sha256.Size || sha256.Sum256(b.key) != [sha256.Size]byte(b.hash) {
		return errUnordered
	}
	b.before = n
	b.read++
	return nil
}

func (b *orderedBaseline) match(ctx context.Context, key []byte) ([]byte, error) {
	n, ok := b.number(key)
	if !ok || b.started && n <= b.current {
		return nil, errUnordered
	}
	if !b.started {
		if err := b.next(ctx); err != nil {
			return nil, err
		}
	}
	b.current, b.started = n, true
	for b.valid && b.before < n {
		if err := b.deleteOne(ctx); err != nil {
			return nil, err
		}
	}
	if b.valid && b.before == n {
		// Scan into []byte owns its copy, so advancing cannot invalidate it.
		fingerprint := b.fingerprint
		return fingerprint, b.next(ctx)
	}
	return nil, sql.ErrNoRows
}

func (b *orderedBaseline) deleteOne(ctx context.Context) error {
	if _, err := b.remove.ExecContext(ctx, b.id, b.table, b.hash, b.key); err != nil {
		return err
	}
	return b.next(ctx)
}
