package database

import (
	"strconv"
	"strings"
)

// BytesAreText distinguishes driver-returned text (including DECIMAL) from
// binary fields. SQLite storage classes take precedence over declared types.
func BytesAreText(databaseType string) bool {
	switch strings.ToUpper(strings.TrimSpace(databaseType)) {
	case "", "BYTEA", "BLOB", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB", "BINARY", "VARBINARY", "BIT", "GEOMETRY", "VECTOR":
		return false
	default:
		return true
	}
}

// UniqueColumnNames preserves driver labels where possible, reserving all
// original labels so a generated JSON key cannot hide a later SQL alias.
func UniqueColumnNames(columns []string) []string {
	counts := make(map[string]int, len(columns))
	for _, name := range columns {
		counts[name] = 0
	}
	if len(counts) == len(columns) {
		return columns
	}
	unique := make([]string, len(columns))
	for i, name := range columns {
		next := counts[name]
		if next == 0 {
			unique[i], counts[name] = name, 2
			continue
		}
		for ; ; next++ {
			candidate := name + "_" + strconv.Itoa(next)
			if _, reserved := counts[candidate]; !reserved {
				unique[i], counts[name] = candidate, next+1
				break
			}
		}
	}
	return unique
}
