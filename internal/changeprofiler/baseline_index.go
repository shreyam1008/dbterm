package changeprofiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"sort"
)

// Keep the common, mostly unchanged scan sequential. Only identities and
// fingerprints are resident, one table at a time. Large tables, wide keys
// (including full-row identities), and hash collisions use the SQL path.
const (
	maxIndexedRows     = 128 << 10
	maxIndexedKeyBytes = 8 << 20
)

type baselineEntry struct {
	keyHash [sha256.Size]byte
	rowHash [sha256.Size]byte
	key     []byte
	seen    bool
}

type baselineIndex struct {
	entries []baselineEntry
	matched int
}

func loadBaselineIndex(ctx context.Context, tx *sql.Tx, id, table string, count int64) (*baselineIndex, error) {
	if count < 0 || count > maxIndexedRows {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT key_hash, CASE WHEN length(key_blob)<=4096 THEN key_blob END, row_hash
		FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=? ORDER BY key_hash,key_blob`, id, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &baselineIndex{entries: make([]baselineEntry, 0, count)}
	budget := maxIndexedKeyBytes
	var keyHash, key, rowHash sql.RawBytes
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := rows.Scan(&keyHash, &key, &rowHash); err != nil {
			return nil, err
		}
		budget -= len(key)
		if budget < 0 || len(idx.entries) >= cap(idx.entries) || len(key) == 0 ||
			len(keyHash) != sha256.Size || len(rowHash) != sha256.Size {
			return nil, nil
		}
		hash := [sha256.Size]byte(keyHash)
		if n := len(idx.entries); n != 0 && idx.entries[n-1].keyHash == hash {
			return nil, nil
		}
		idx.entries = append(idx.entries, baselineEntry{keyHash: hash, rowHash: [sha256.Size]byte(rowHash), key: bytes.Clone(key)})
	}
	return idx, rows.Err()
}

func (idx *baselineIndex) match(hash, key []byte) ([]byte, error) {
	// SQLite has already ordered the hashes. Binary search avoids a second
	// resident copy of all keys in a Go hash table.
	i := sort.Search(len(idx.entries), func(i int) bool {
		return bytes.Compare(idx.entries[i].keyHash[:], hash) >= 0
	})
	if i == len(idx.entries) || !bytes.Equal(idx.entries[i].keyHash[:], hash) || !bytes.Equal(idx.entries[i].key, key) {
		return nil, sql.ErrNoRows
	}
	row := &idx.entries[i]
	if !row.seen {
		row.seen = true
		idx.matched++
	}
	return row.rowHash[:], nil
}

// For sparse deletes, copy just the missing entries in index order. When
// most rows disappeared, populate the smaller seen set instead and let the
// same anti-join as the streaming path copy the deleted rows in bulk.
func (idx *baselineIndex) recordDeletes(ctx context.Context, tx *sql.Tx, seen *sql.Stmt, id, table string) (bulk bool, err error) {
	if idx.matched == len(idx.entries) {
		return false, nil
	}
	if idx.matched == 0 {
		return false, recordAllDeleted(ctx, tx, id, table)
	}
	bulk = idx.matched < len(idx.entries)-idx.matched
	stmt := seen
	if !bulk {
		stmt, err = tx.PrepareContext(ctx, `INSERT INTO profiler_diff_rows
			(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json)
			SELECT anchor_id,table_name,key_hash,key_blob,'deleted',row_blob,NULL,'[]'
			FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=? AND key_hash=? AND key_blob=?`)
		if err != nil {
			return false, err
		}
		defer stmt.Close()
	}
	for i := range idx.entries {
		row := &idx.entries[i]
		if row.seen == bulk {
			if _, err := stmt.ExecContext(ctx, id, table, row.keyHash[:], row.key); err != nil {
				return false, err
			}
		}
	}
	return bulk, ctx.Err()
}
