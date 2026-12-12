package ui

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SCKelemen/unicode/v6/uax29"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

const (
	maxCellPreviewRunes = 100
	maxBinaryPreviewLen = 32
)

// populateTable fills the tview.Table with rows from a sql.Rows result set.
// Returns the number of data rows (excluding header).
func populateTable(results *tview.Table, rows *sql.Rows) (int, error) {
	rowCount, _, err := populateTableWithLimit(results, rows, -1)
	return rowCount, err
}

// populateTableWithLimit streams rows directly into the table.
// maxRows <= 0 means no explicit row cap.
func populateTableWithLimit(results *tview.Table, rows *sql.Rows, maxRows int) (int, bool, error) {
	columnNames, err := rows.Columns()
	if err != nil {
		return 0, false, fmt.Errorf("could not read columns: %w", err)
	}

	if len(columnNames) == 0 {
		results.Clear()
		results.SetCell(0, 0, &tview.TableCell{
			Text:  iconInfo + " No columns returned",
			Color: overlay0,
		})
		return 0, false, nil
	}

	results.Clear()
	databaseTypes := resultDatabaseTypes(rows, len(columnNames))

	hasMultipleColumns := len(columnNames) > 1
	compactFirstCol := hasMultipleColumns && isLikelyCompactColumn(columnNames[0])
	for i, name := range columnNames {
		expansion := 0
		if !hasMultipleColumns || i > 0 {
			expansion = 1
		}

		cell := tview.NewTableCell(tview.Escape(strings.ToUpper(name))).
			SetReference(name).
			SetTextColor(peach).
			SetSelectable(true).
			SetBackgroundColor(mantle).
			SetExpansion(expansion)

		if compactFirstCol && i == 0 {
			cell.SetMaxWidth(18)
		}
		results.SetCell(0, i, cell)
	}

	values := make([]any, len(columnNames))
	valuePtrs := make([]any, len(columnNames))
	for i := range values {
		valuePtrs[i] = &values[i]
	}

	truncated := false
	rowIndex := 0
	for rows.Next() {
		if maxRows > 0 && rowIndex >= maxRows {
			truncated = true
			break
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return 0, false, fmt.Errorf("row %d scan error: %w", rowIndex+1, err)
		}

		for c, val := range values {
			reference := newResultCellReference(val, databaseTypes[c])
			cellValue, cellColor := reference.preview()
			expansion := 0
			if !hasMultipleColumns || c > 0 {
				expansion = 1
			}

			cell := tview.NewTableCell(tview.Escape(cellValue)).
				SetTextColor(cellColor).
				SetReference(reference).
				SetExpansion(expansion)
			if compactFirstCol && c == 0 {
				cell.SetMaxWidth(18)
			}
			results.SetCell(rowIndex+1, c, cell)
		}
		rowIndex++
	}

	if !truncated {
		if err := rows.Err(); err != nil {
			return 0, false, fmt.Errorf("result iteration error: %w", err)
		}
	}

	// Empty result set
	if rowIndex == 0 {
		results.SetCell(1, 0, &tview.TableCell{
			Text:  iconInfo + " No rows returned",
			Color: overlay0,
		})
	}

	return rowIndex, truncated, nil
}

func resultDatabaseTypes(rows *sql.Rows, columnCount int) []string {
	databaseTypes := make([]string, columnCount)
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return databaseTypes
	}
	for index := 0; index < len(columnTypes) && index < len(databaseTypes); index++ {
		if columnTypes[index] != nil {
			databaseTypes[index] = columnTypes[index].DatabaseTypeName()
		}
	}
	return databaseTypes
}

// newResultCellReference takes ownership of its value. Rows.Scan into *any
// already gives the caller its own copy of []byte, even for drivers that
// reuse their network or row buffers.
func newResultCellReference(rawValue any, databaseType string) resultCellReference {
	return resultCellReference{
		value:        fullCellValueForDatabaseType(rawValue, databaseType),
		rawValue:     rawValue,
		isNull:       rawValue == nil,
		databaseType: databaseType,
	}
}

func cloneResultRawValue(value any) any {
	if bytes, ok := value.([]byte); ok {
		cloned := make([]byte, len(bytes))
		copy(cloned, bytes)
		return cloned
	}
	return value
}

func fullCellValue(val any) string {
	return fullCellValueForDatabaseType(val, "")
}

func fullCellValueForDatabaseType(val any, databaseType string) string {
	if val == nil {
		return "NULL"
	}
	if value, ok := val.(time.Time); ok {
		if formatted, recognized := formatDatabaseTime(value, databaseType); recognized {
			return formatted
		}
	}
	switch value := val.(type) {
	case []byte:
		return string(value)
	case string:
		return value
	case bool:
		return strconv.FormatBool(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		// SQLite-backed HTTP drivers can deliver INTEGERs as floats. Keep
		// exactly representable IDs readable without rounding other numbers.
		if math.Abs(value) < 1<<53 && math.Trunc(value) == value {
			return strconv.FormatFloat(value, 'f', -1, 64)
		}
		return strconv.FormatFloat(value, 'g', -1, 64)
	default:
		return fmt.Sprintf("%v", value)
	}
}

func formatDatabaseTime(value time.Time, databaseType string) (string, bool) {
	switch normalizedDatabaseType(databaseType) {
	case "DATE":
		return formatDatabaseDate(value), true
	case "TIME", "TIME WITHOUT TIME ZONE":
		return formatDatabaseTimeOfDay(value, false), true
	case "TIMETZ", "TIME WITH TIME ZONE":
		return formatDatabaseTimeOfDay(value, true), true
	case "TIMESTAMP", "TIMESTAMP WITHOUT TIME ZONE", "DATETIME":
		return formatDatabaseTimestamp(value, false), true
	case "TIMESTAMPTZ", "TIMESTAMP WITH TIME ZONE":
		return formatDatabaseTimestamp(value, true), true
	default:
		return "", false
	}
}

func normalizedDatabaseType(databaseType string) string {
	return strings.ToUpper(strings.TrimSpace(databaseType))
}

func databaseByteValueIsText(databaseType string) bool {
	databaseType = normalizedDatabaseType(databaseType)
	if databaseType == "" {
		return false
	}
	switch databaseType {
	case "BYTEA", "BLOB", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB", "BINARY", "VARBINARY", "BIT", "GEOMETRY", "VECTOR":
		return false
	default:
		return true
	}
}

func formatDatabaseDate(value time.Time) string {
	date, bc := formatDatabaseDatePart(value)
	if bc {
		return date + " BC"
	}
	return date
}

func formatDatabaseTimestamp(value time.Time, withTimezone bool) string {
	date, bc := formatDatabaseDatePart(value)
	formatted := date + " " + value.Format("15:04:05.999999999")
	if withTimezone {
		formatted += formatDatabaseTimezoneOffset(value)
	}
	if bc {
		formatted += " BC"
	}
	return formatted
}

func formatDatabaseDatePart(value time.Time) (string, bool) {
	year := value.Year()
	bc := year <= 0
	if bc {
		year = 1 - year
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, int(value.Month()), value.Day()), bc
}

func formatDatabaseTimeOfDay(value time.Time, withTimezone bool) string {
	// lib/pq represents PostgreSQL's special 24:00:00 value as midnight on
	// day two of its zero-date time.Time container.
	hour := value.Hour()
	if value.Year() == 0 && value.Month() == time.January && value.Day() == 2 && hour == 0 {
		hour = 24
	}
	formatted := fmt.Sprintf("%02d:%02d:%02d", hour, value.Minute(), value.Second())
	if nanoseconds := value.Nanosecond(); nanoseconds != 0 {
		fraction := strings.TrimRight(fmt.Sprintf("%09d", nanoseconds), "0")
		formatted += "." + fraction
	}
	if withTimezone {
		formatted += formatDatabaseTimezoneOffset(value)
	}
	return formatted
}

func formatDatabaseTimezoneOffset(value time.Time) string {
	_, offsetSeconds := value.Zone()
	sign := "+"
	if offsetSeconds < 0 {
		sign = "-"
		offsetSeconds = -offsetSeconds
	}
	hours := offsetSeconds / 3600
	minutes := (offsetSeconds % 3600) / 60
	seconds := offsetSeconds % 60
	formatted := fmt.Sprintf("%s%02d:%02d", sign, hours, minutes)
	if seconds != 0 {
		formatted += fmt.Sprintf(":%02d", seconds)
	}
	return formatted
}

// preview formats only the visible text and leaves the owned result untouched.
func (ref resultCellReference) preview() (string, tcell.Color) {
	if ref.isNull {
		return "NULL (SQL)", overlay0
	}

	switch v := ref.rawValue.(type) {
	case []byte:
		if databaseByteValueIsText(ref.databaseType) {
			return resultValuePreview(ref.value, maxCellPreviewRunes), text
		}
		if len(v) == 0 {
			return "BLOB 0 B (empty)", teal
		}
		preview := fmt.Sprintf("BLOB %d B: 0x%s", len(v), hex.EncodeToString(v[:min(len(v), maxBinaryPreviewLen)]))
		if len(v) > maxBinaryPreviewLen {
			preview += "..."
		}
		return preview, teal
	case bool:
		if v {
			return "true", green
		}
		return "false", red
	case int64, float64:
		return ref.value, teal
	default:
		return resultValuePreview(ref.value, maxCellPreviewRunes), text
	}
}

func truncateForDisplay(value string, maxRunes int) string {
	preview, _ := resultTextPreview(value, maxRunes)
	return preview
}

// resultTextPreview segments only enough of a valid string to decide whether
// its preview is truncated. The local uniseg compatibility iterator segments
// the entire remaining string on every step, so counting and collecting every
// cluster made a single large TEXT/JSON value stall the result grid.
func resultTextPreview(value string, maxRunes int) (string, bool) {
	if maxRunes <= 0 || value == "" {
		return "", value != ""
	}
	if len(value) <= maxRunes {
		// A grapheme needs at least one byte, including malformed UTF-8.
		return value, false
	}

	// A prefix of maxRunes+1 ASCII bytes proves truncation without reading
	// the rest of a large document. CRLF, combining marks and multibyte
	// prefixes still go through the grapheme segmenter.
	if asciiPreviewPrefix(value[:maxRunes+1]) {
		if maxRunes <= 3 {
			return value[:maxRunes], true
		}
		return value[:maxRunes-3] + "...", true
	}

	var boundaries []int
	if !utf8.ValidString(value) {
		// Preserve the compatibility iterator's malformed UTF-8 behavior, but
		// stop after the first cluster beyond the preview instead of scanning
		// and allocating a slice for every cluster in the value.
		boundaries = []int{0}
		remaining := value
		for len(remaining) > 0 && len(boundaries)-1 <= maxRunes {
			_, remaining, _, _ = uniseg.FirstGraphemeClusterInString(remaining, -1)
			boundaries = append(boundaries, len(value)-len(remaining))
		}
		if len(boundaries)-1 <= maxRunes {
			return value, false
		}
	} else {
		prefixBytes := min(len(value), max(256, min(maxRunes, 256)*utf8.UTFMax))
		for {
			end := prefixBytes
			for end < len(value) && !utf8.RuneStart(value[end]) {
				end--
			}
			boundaries = uax29.FindGraphemeBreaks(value[:end])
			if len(boundaries)-1 > maxRunes {
				break
			}
			if end == len(value) {
				return value, false
			}
			// The final boundary of an artificial prefix may fall inside a
			// combining or ZWJ sequence. Expand until the needed boundary is
			// inside the prefix, never use that artificial end as a cut point.
			prefixBytes = min(len(value), prefixBytes+min(prefixBytes, len(value)-prefixBytes))
		}
	}

	if maxRunes <= 3 {
		return value[:boundaries[maxRunes]], true
	}
	return value[:boundaries[maxRunes-3]] + "...", true
}

func asciiPreviewPrefix(prefix string) bool {
	for index := 0; index < len(prefix); index++ {
		if prefix[index] >= utf8.RuneSelf || prefix[index] == '\r' {
			return false
		}
	}
	return true
}

func isLikelyCompactColumn(columnName string) bool {
	name := strings.ToLower(strings.TrimSpace(columnName))
	return name == "id" || strings.HasSuffix(name, "_id")
}
