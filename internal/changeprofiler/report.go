package changeprofiler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// ReportRow holds a small preview and an exact position in one saved report.
// Large values, including highly compressible documents, are read on Enter.
type ReportRow struct {
	DiffRow
	Deferred bool
	hash     []byte
}

func (r ReportRow) Fingerprint() string {
	return fmt.Sprintf("row %x", r.hash[:min(6, len(r.hash))])
}

const previewBytes = 8192

var previewDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecodeAllCapLimit(true))
})

// Some small zstd frames omit the decoded size. Enforce the limit while
// decoding as well, so they still get useful inline previews.
func previewImage(blob []byte, scratch []byte) ([]byte, error) {
	if len(blob) == 0 || blob[0] != rowEncodingZstd {
		return blob, nil
	}
	var header zstd.Header
	if header.Decode(blob[1:]) == nil && header.HasFCS && header.FrameContentSize > previewBytes {
		return nil, nil
	}
	decoder, err := previewDecoder()
	if err != nil {
		return nil, err
	}
	raw, err := decoder.DecodeAll(blob[1:], scratch[:0])
	if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		return nil, nil
	}
	return raw, err
}

// ReportPage seeks from the preceding page boundary in profiler_diff_kind_idx.
// An oversized key is deliberately omitted from previews. In that case use
// the stable offset instead of assuming a hash alone identifies a row.
func (s *Store) ReportPage(ctx context.Context, anchor Anchor, table string, kind DiffKind, offset, limit int, edge *ReportRow, back bool) ([]ReportRow, error) {
	if limit <= 0 || limit > 200 || offset < 0 {
		return nil, fmt.Errorf("invalid report page")
	}
	query := `SELECT kind,key_hash,
		CASE WHEN length(key_blob)<=? THEN key_blob END,
		CASE WHEN length(before_blob)<=? THEN before_blob END,
		CASE WHEN length(after_blob)<=? THEN after_blob END,
		CASE WHEN length(changed_columns_json)<=? THEN changed_columns_json END
		FROM profiler_diff_rows WHERE anchor_id=? AND table_name=?
		AND EXISTS (SELECT 1 FROM profiler_anchors WHERE id=? AND last_scanned_at=?)`
	args := []any{previewBytes, previewBytes, previewBytes, previewBytes, anchor.ID, table, anchor.ID, formatTime(anchor.LastScannedAt)}
	if kind != "" {
		query += ` AND kind=?`
		args = append(args, kind)
	}
	seek := edge != nil && edge.Key != ""
	if seek {
		compare := ">"
		if back {
			compare = "<"
		}
		if kind == "" {
			query += ` AND (kind,key_hash,key_blob) ` + compare + ` (?,?,?)`
			args = append(args, edge.Kind, edge.hash, []byte(edge.Key))
		} else {
			query += ` AND (key_hash,key_blob) ` + compare + ` (?,?)`
			args = append(args, edge.hash, []byte(edge.Key))
		}
		offset = 0
	}
	if seek && back {
		query += ` ORDER BY kind DESC,key_hash DESC,key_blob DESC`
	} else {
		query += ` ORDER BY kind,key_hash,key_blob`
	}
	query += ` LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := make([]ReportRow, 0, limit)
	var left, right [previewBytes]byte
	for rows.Next() {
		var r ReportRow
		var key, before, after, columns []byte
		if err := rows.Scan(&r.Kind, &r.hash, &key, &before, &after, &columns); err != nil {
			return nil, err
		}
		r.Table, r.Key = table, string(key)
		if len(columns) > 0 {
			if err := json.Unmarshal(columns, &r.ChangedColumns); err != nil {
				return nil, err
			}
		}
		if before, err = previewImage(before, left[:]); err != nil {
			return nil, err
		}
		if after, err = previewImage(after, right[:]); err != nil {
			return nil, err
		}
		r.Deferred = len(key) == 0 || len(columns) == 0 || (r.Kind != DiffInserted && len(before) == 0) ||
			(r.Kind != DiffDeleted && len(after) == 0)
		if r.Deferred {
			// Keep a small primary key visible even for a multi-MiB row.
			if len(key) > 0 {
				var k struct {
					Row json.RawMessage `json:"r"`
				}
				if err := json.Unmarshal(key, &k); err != nil {
					return nil, err
				}
				values, err := decodeRow(k.Row)
				if err != nil {
					return nil, err
				}
				if r.Kind == DiffDeleted {
					r.Before = values
				} else {
					r.After = values
				}
			}
		} else {
			if r.Before, err = decodeRow(before); err != nil {
				return nil, err
			}
			if r.After, err = decodeRow(after); err != nil {
				return nil, err
			}
		}
		page = append(page, r)
	}
	if seek && back {
		slices.Reverse(page)
	}
	return page, rows.Err()
}

// ReportDetail fetches one deferred row, bound to the displayed scan. A
// different terminal may have replaced an active report since it was drawn.
func (s *Store) ReportDetail(ctx context.Context, anchor Anchor, preview ReportRow, filter DiffKind, offset int) (DiffRow, error) {
	if !preview.Deferred {
		return preview.DiffRow, nil
	}
	query := `SELECT kind,key_blob,before_blob,after_blob,changed_columns_json
		FROM profiler_diff_rows WHERE anchor_id=? AND table_name=?
		AND EXISTS (SELECT 1 FROM profiler_anchors WHERE id=? AND last_scanned_at=?)`
	args := []any{anchor.ID, preview.Table, anchor.ID, formatTime(anchor.LastScannedAt)}
	if preview.Key != "" {
		query += ` AND kind=? AND key_hash=? AND key_blob=?`
		args = append(args, preview.Kind, preview.hash, []byte(preview.Key))
	} else {
		if filter != "" {
			query += ` AND kind=?`
			args = append(args, filter)
		}
		query += ` ORDER BY kind,key_hash,key_blob LIMIT 1 OFFSET ?`
		args = append(args, offset)
	}
	row, err := scanDiffRow(s.db.QueryRowContext(ctx, query, args...), preview.Table)
	if err == sql.ErrNoRows {
		return DiffRow{}, fmt.Errorf("report changed; reopen it from Change Profiler")
	}
	return row, err
}
