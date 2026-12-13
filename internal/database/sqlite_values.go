package database

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shreyam1008/dbterm/internal/config"
)

func sqliteName(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// RemoteSQLiteProjection builds a reusable wrapper for a generated SELECT.
// Resolve the original names (not their positions) so a cached page still
// fails on a rename. Short inner aliases keep D1's repeated expressions below
// the 100 KB SQL limit even for wide tables with long column names.
func RemoteSQLiteProjection(engine config.DBType, names []string) func(string) string {
	aliases := make([]string, len(names))
	columns := make([]string, len(names))
	for i, name := range names {
		alias := "c" + strconv.Itoa(i)
		aliases[i] = "s." + sqliteName(name) + " AS " + alias
		columns[i] = SQLiteValueSQL(engine, "s", alias) + " AS " + sqliteName(name)
	}
	prefix := "SELECT " + strings.Join(columns, ", ") + " FROM (SELECT " + strings.Join(aliases, ", ") + " FROM ("
	return func(query string) string { return prefix + query + ") AS s) AS s" }
}

// SQLiteValueSQL projects one value for generated reads only. Expressions
// remove the declaration that makes clients parse date/time strings.
// Qualify the input so a concurrent column rename cannot silently turn
// a double-quoted name into a string literal.
func SQLiteValueSQL(engine config.DBType, table, column string) string {
	ref := sqliteName(table) + "." + sqliteName(column)
	if engine == config.SQLite {
		return "+" + ref
	}
	// D1 decodes all JSON numbers as float64. Both HTTP transports can lose
	// infinities and reject or replace malformed text. Tag integers, leave
	// ordinary REALs numeric (SQLite's text conversion rounds them) and escape
	// all strings, including "i123". GLOB stops at NUL; check it separately.
	const scalar = `CASE typeof(%[1]s)
WHEN 'integer' THEN 'i'||%[1]s
WHEN 'real' THEN CASE %[1]s WHEN 1e999 THEN '+' WHEN -1e999 THEN '-' `
	const endReal = `ELSE %[1]s END
`
	const binaryText = `instr(%[1]s,char(0)) OR %[1]s GLOB ('*[^'||char(1)||'-~]*')`
	if engine == config.CloudflareD1 {
		// D1 serializes -0.0 as JSON 0. Its math extension distinguishes
		// atan2(±0, -1) = ±π before the sign is lost in transit.
		const zero = `WHEN 0 THEN iif(atan2(%[1]s,-1)<0,'z',0.0) `
		// Hex avoids expanding every byte into a JSON number in cfd1. At
		// one million bytes hex plus a tag exceeds D1's 2 MB value limit.
		// Return a tagged byte array instead, including for malformed TEXT.
		return fmt.Sprintf(scalar+zero+endReal+`WHEN 'text' THEN CASE
 WHEN NOT (`+binaryText+`) THEN 't'||%[1]s
 WHEN octet_length(%[1]s)<1000000 THEN 'x'||hex(%[1]s)
 ELSE CAST('t'||%[1]s AS BLOB) END
WHEN 'blob' THEN CASE WHEN length(%[1]s)<1000000 THEN 'b'||hex(%[1]s)
 ELSE CAST('b'||%[1]s AS BLOB) END END`, ref)
	}
	// A UTF-16 libSQL file: connection must let the local driver convert
	// text instead of treating its on-disk bytes as UTF-8.
	return fmt.Sprintf(scalar+endReal+`WHEN 'text' THEN CASE WHEN hex('a')='61' AND (`+binaryText+`)
 THEN 'x'||hex(%[1]s) ELSE 't'||%[1]s END
ELSE %[1]s END`, ref)
}

// AppendRemoteSQLiteParameter reconstructs typed relationship keys on the
// parameter side, keeping indexed columns bare. Unary + removes CAST affinity:
// numeric 1 must not match text '1' in an untyped column.
func AppendRemoteSQLiteParameter(args []any, engine config.DBType, value any) (string, []any) {
	switch v := value.(type) {
	case int64:
		if engine == config.CloudflareD1 {
			return "+CAST(? AS INTEGER)", append(args, strconv.FormatInt(v, 10))
		}
	case []byte:
		if engine == config.CloudflareD1 {
			return appendHexParameter(args, engine, v, false)
		}
	case string:
		if !utf8.ValidString(v) {
			return appendHexParameter(args, engine, []byte(v), true)
		}
	case float64:
		if math.IsInf(v, 1) {
			return "+CAST(? AS REAL)", append(args, "9e999")
		}
		if math.IsInf(v, -1) {
			return "+CAST(? AS REAL)", append(args, "-9e999")
		}
	}
	return "?", append(args, value)
}

func appendHexParameter(args []any, engine config.DBType, data []byte, text bool) (string, []any) {
	encoded := hex.EncodeToString(data)
	if engine == config.CloudflareD1 && len(encoded) > 2_000_000 {
		// Decode each half before concatenating so no bound string or
		// intermediate result exceeds the per-value limit.
		mid := hex.EncodedLen(len(data) / 2)
		args = append(args, encoded[:mid], encoded[mid:])
		if text {
			return "+CAST(unhex(?)||unhex(?) AS TEXT)", args
		}
		return "+CAST(unhex(?)||unhex(?) AS BLOB)", args
	}
	if text {
		return "+CAST(unhex(?) AS TEXT)", append(args, encoded)
	}
	return "unhex(?)", append(args, encoded)
}

// DecodeRemoteSQLiteValues reverses SQLiteValueSQL on generated D1 and
// Turso rows. Never apply this to editor SQL or unversioned checkpoints.
func DecodeRemoteSQLiteValues(engine config.DBType, values []any) error {
	for i, value := range values {
		switch v := value.(type) {
		case nil, float64:
			continue
		case []byte:
			if engine != config.CloudflareD1 {
				continue // Hrana returns untagged native BLOBs.
			}
			if len(v) > 0 {
				switch v[0] {
				case 'b':
					values[i] = v[1:]
					continue
				case 't':
					values[i] = string(v[1:])
					continue
				}
			}
		case string:
			switch {
			case v == "+":
				values[i] = math.Inf(1)
				continue
			case v == "-":
				values[i] = math.Inf(-1)
				continue
			case v == "z" && engine == config.CloudflareD1:
				values[i] = math.Copysign(0, -1)
				continue
			case strings.HasPrefix(v, "t"):
				values[i] = v[1:]
				continue
			case strings.HasPrefix(v, "x") || (engine == config.CloudflareD1 && strings.HasPrefix(v, "b")):
				if raw, err := hex.DecodeString(v[1:]); err == nil {
					if v[0] == 'x' {
						values[i] = string(raw)
					} else {
						values[i] = raw
					}
					continue
				}
			case strings.HasPrefix(v, "i"):
				if n, err := strconv.ParseInt(v[1:], 10, 64); err == nil {
					values[i] = n
					continue
				}
			}
		}
		return fmt.Errorf("invalid typed remote SQLite value in column %d", i+1)
	}
	return nil
}
