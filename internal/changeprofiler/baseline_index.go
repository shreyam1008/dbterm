package changeprofiler

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"slices"
	"sort"
	"strconv"
)

// Keep the common, mostly unchanged scan sequential. Only identities and
// fingerprints are resident, one table at a time. Large tables, wide keys
// (including full-row identities), and hash collisions use the SQL path.
const (
	maxIndexedRows     = 128 << 10
	maxIndexedKeyBytes = 8 << 20
	maxCompactRows     = 1 << 20
)

type baselineEntry struct {
	keyHash [sha256.Size]byte
	rowHash [sha256.Size]byte
	key     []byte
	seen    bool
}

type baselineIndex struct {
	integerLayout
	entries []baselineEntry
	compact []integerEntry
	seen    []uint64
	next    int
	matched int
}

// Above the normal index limit, try a lossless representation of keys
// differing only in one signed decimal value. Store the surrounding bytes
// once. No hash truncation, pointer per row, or change to the saved format.
type integerEntry struct {
	key     int64
	rowHash [sha256.Size]byte
}

type integerLayout struct {
	prefix, suffix []byte
}

func (layout integerLayout) number(key []byte) (int64, bool) {
	digits, ok := bytes.CutPrefix(key, layout.prefix)
	if !ok {
		return 0, false
	}
	digits, ok = bytes.CutSuffix(digits, layout.suffix)
	if !ok || len(digits) == 0 || len(digits) > 20 {
		return 0, false
	}
	n, err := strconv.ParseInt(string(digits), 10, 64)
	var buf [20]byte
	return n, err == nil && bytes.Equal(digits, strconv.AppendInt(buf[:0], n, 10))
}

func (layout integerLayout) encode(n int64) []byte {
	key := make([]byte, 0, len(layout.prefix)+20+len(layout.suffix))
	key = strconv.AppendInt(append(key, layout.prefix...), n, 10)
	return append(key, layout.suffix...)
}

func (idx *baselineIndex) addInteger(hash, key, rowHash []byte) bool {
	if len(idx.compact) == 0 {
		const marker = `"v":"`
		start := bytes.LastIndex(key, []byte(marker))
		if start < 0 {
			return false
		}
		start += len(marker)
		end := bytes.IndexByte(key[start:], '"')
		if end < 0 {
			return false
		}
		idx.prefix, idx.suffix = bytes.Clone(key[:start]), bytes.Clone(key[start+end:])
	}
	n, ok := idx.number(key)
	if !ok || len(idx.compact) == cap(idx.compact) || sha256.Sum256(key) != [sha256.Size]byte(hash) {
		return false
	}
	idx.compact = append(idx.compact, integerEntry{key: n, rowHash: [sha256.Size]byte(rowHash)})
	return true
}

func loadBaselineIndex(ctx context.Context, tx *sql.Tx, id, table string, count int64, integerKey bool) (*baselineIndex, error) {
	if count < 0 || count > maxCompactRows {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT key_hash, CASE WHEN length(key_blob)<=4096 THEN key_blob END, row_hash
		FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=? ORDER BY key_hash,key_blob`, id, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readBaselineIndex(ctx, rows, count, integerKey || count > maxIndexedRows)
}

func readBaselineIndex(ctx context.Context, rows *sql.Rows, count int64, compact bool) (*baselineIndex, error) {
	idx := &baselineIndex{}
	if compact {
		// Check a small prefix before reserving up to 40 MiB. Most text
		// and composite identities fail within the first two entries.
		idx.compact = make([]integerEntry, 0, min(64, count))
	} else {
		idx.entries = make([]baselineEntry, 0, count)
	}
	budget := maxIndexedKeyBytes
	var keyHash, key, rowHash sql.RawBytes
	var previous [sha256.Size]byte
	var loaded int64
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := rows.Scan(&keyHash, &key, &rowHash); err != nil {
			return nil, err
		}
		if loaded >= count || len(key) == 0 ||
			len(keyHash) != sha256.Size || len(rowHash) != sha256.Size {
			return nil, nil
		}
		hash := [sha256.Size]byte(keyHash)
		if loaded != 0 && previous == hash {
			return nil, nil
		}
		loaded++
		previous = hash
		if idx.compact != nil {
			if len(idx.compact) == cap(idx.compact) {
				entries := make([]integerEntry, len(idx.compact), count)
				copy(entries, idx.compact)
				idx.compact = entries
			}
			if !idx.addInteger(keyHash, key, rowHash) {
				return nil, nil
			}
			continue
		}
		budget -= len(key)
		if budget < 0 {
			return nil, nil
		}
		idx.entries = append(idx.entries, baselineEntry{keyHash: hash, rowHash: [sha256.Size]byte(rowHash), key: bytes.Clone(key)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if loaded != count {
		return nil, nil
	}
	if idx.compact != nil {
		slices.SortFunc(idx.compact, func(a, b integerEntry) int { return cmp.Compare(a.key, b.key) })
		idx.seen = make([]uint64, (count+63)/64)
	}
	return idx, ctx.Err()
}

func (idx *baselineIndex) match(hash, key []byte) ([]byte, error) {
	if idx.compact != nil {
		n, ok := idx.number(key)
		if !ok {
			return nil, sql.ErrNoRows
		}
		i := idx.next
		if i == len(idx.compact) || idx.compact[i].key != n {
			i = sort.Search(len(idx.compact), func(i int) bool { return idx.compact[i].key >= n })
			if i == len(idx.compact) || idx.compact[i].key != n {
				return nil, sql.ErrNoRows
			}
		}
		idx.next = i + 1
		mask := uint64(1) << (i % 64)
		if idx.seen[i/64]&mask == 0 {
			idx.seen[i/64] |= mask
			idx.matched++
		}
		return idx.compact[i].rowHash[:], nil
	}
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

const copyDeletedSQL = `INSERT INTO profiler_diff_rows
	(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json)
	SELECT anchor_id,table_name,key_hash,key_blob,'deleted',row_blob,NULL,'[]'
	FROM profiler_baseline_rows WHERE anchor_id=? AND table_name=? AND key_hash=? AND key_blob=?`

// For sparse deletes, copy just the missing entries in index order. When
// most rows disappeared, populate the smaller seen set instead and let the
// same anti-join as the streaming path copy the deleted rows in bulk.
func (idx *baselineIndex) recordDeletes(ctx context.Context, tx *sql.Tx, seen *sql.Stmt, id, table string) (bulk bool, err error) {
	total := len(idx.entries) + len(idx.compact)
	if idx.matched == total {
		return false, nil
	}
	if idx.matched == 0 {
		return false, recordAllDeleted(ctx, tx, id, table)
	}
	bulk = idx.matched < total-idx.matched
	stmt := seen
	if !bulk {
		stmt, err = tx.PrepareContext(ctx, copyDeletedSQL)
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
	for i := range idx.compact {
		if (idx.seen[i/64]&(uint64(1)<<(i%64)) != 0) == bulk {
			key := idx.encode(idx.compact[i].key)
			hash := sha256.Sum256(key)
			if _, err := stmt.ExecContext(ctx, id, table, hash[:], key); err != nil {
				return false, err
			}
		}
	}
	return bulk, ctx.Err()
}
