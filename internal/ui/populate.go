package ui

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/SCKelemen/unicode/v6/uax29"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
)

const (
	maxCellPreviewRunes = 100
	maxBinaryPreviewLen = 32
)

func resultRowBackground(row int) tcell.Color {
	if row%2 == 0 {
		return mantle
	}
	return bg
}

// populateTable fills the tview.Table with rows from a sql.Rows result set.
// Returns the number of data rows (excluding header).
func populateTable(results *tview.Table, rows *sql.Rows) (int, error) {
	rowCount, _, err := populateTableWithLimit(results, rows, -1, "", tableProjection{})
	return rowCount, err
}

// populateTableWithLimit streams rows directly into the table.
// maxRows <= 0 means no explicit row cap.
func populateTableWithLimit(results *tview.Table, rows *sql.Rows, maxRows int, engine config.DBType, projection tableProjection) (int, bool, error) {
	columnNames, err := rows.Columns()
	if err != nil {
		return 0, false, fmt.Errorf("could not read columns: %w", err)
	}

	if len(columnNames) == 0 {
		results.Clear()
		results.SetCell(0, 0, &tview.TableCell{
			Text:  iconInfo + " No columns returned",
			Color: subtext0,
		})
		return 0, false, nil
	}

	results.Clear()
	databaseTypes := projection.types
	if databaseTypes == nil {
		databaseTypes = resultDatabaseTypes(rows, len(columnNames))
	} else if len(databaseTypes) != len(columnNames) {
		return 0, false, fmt.Errorf("table columns changed while loading results; try again")
	}

	hasMultipleColumns := len(columnNames) > 1
	compactFirstCol := hasMultipleColumns && isLikelyCompactColumn(columnNames[0])
	for i, name := range columnNames {
		expansion := 0
		if !hasMultipleColumns || i > 0 {
			expansion = 1
		}

		cell := tview.NewTableCell(tview.Escape(visibleResultText(strings.ToUpper(name), false))).
			SetReference(name).
			SetTextColor(teal).
			SetSelectable(true).
			SetBackgroundColor(surface0).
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
	// Many pages repeat status descriptions or long notes down a column.
	// Reuse just the last escaped preview, never the cell or its raw value.
	type textPreview struct{ value, display string }
	var previous []textPreview
	for rows.Next() {
		if maxRows > 0 && rowIndex >= maxRows {
			truncated = true
			break
		}

		if err := projection.scan(rows, valuePtrs, values); err != nil {
			return 0, false, fmt.Errorf("row %d scan error: %w", rowIndex+1, err)
		}

		for c, val := range values {
			typ := databaseTypes[c]
			if _, bytes := val.([]byte); bytes && engine.IsSQLiteFamily() {
				// SQLite stores BLOBs even in columns declared as TEXT.
				typ = "BLOB"
			}
			reference := newResultCellReference(val, typ)
			var cellValue string
			var cellColor tcell.Color
			s, isText := val.(string)
			// A comparison should not have to traverse a multi-MiB document.
			cache := isText && len(s) > maxCellPreviewRunes && len(s) <= 32<<10
			if cache && previous != nil && previous[c].value == s {
				cellValue, cellColor = previous[c].display, text
			} else {
				cellValue, cellColor = reference.preview()
				if strings.Contains(cellValue, "[") {
					cellValue = tview.Escape(cellValue)
				}
				if cache {
					if previous == nil {
						previous = make([]textPreview, len(values))
					}
					previous[c] = textPreview{s, cellValue}
				}
			}
			expansion := 0
			if !hasMultipleColumns || c > 0 {
				expansion = 1
			}

			cell := tview.NewTableCell(cellValue).
				SetTextColor(cellColor).
				SetBackgroundColor(resultRowBackground(rowIndex + 1)).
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
	var value string
	if b, ok := rawValue.([]byte); ok {
		// The grid owns these bytes and treats them as immutable. Share the
		// payload with the lossless string; callers needing writable bytes
		// must use cloneResultRawValue. Other formatting paths borrow inputs.
		value = unsafe.String(unsafe.SliceData(b), len(b))
	} else {
		value = fullCellValueForDatabaseType(rawValue, databaseType)
	}
	return resultCellReference{
		value:        value,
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
	return database.BytesAreText(databaseType)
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
		return "NULL (SQL)", subtext0
	}

	switch v := ref.rawValue.(type) {
	case []byte:
		if databaseByteValueIsText(ref.databaseType) {
			return resultValuePreview(ref.value, maxCellPreviewRunes), text
		}
		if len(v) == 0 {
			return "BLOB 0 B (empty)", teal
		}
		var buf [maxCellPreviewRunes]byte
		preview := append(buf[:0], "BLOB "...)
		preview = strconv.AppendInt(preview, int64(len(v)), 10)
		preview = append(preview, " B: 0x"...)
		preview = hex.AppendEncode(preview, v[:min(len(v), maxBinaryPreviewLen)])
		if len(v) > maxBinaryPreviewLen {
			preview = append(preview, "..."...)
		}
		return string(preview), teal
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

// resultTextPreview counts grapheme clusters, reserving three for the ellipsis
// only when the value actually exceeds the limit.
func resultTextPreview(value string, maxRunes int) (string, bool) {
	if maxRunes <= 0 || value == "" {
		return "", value != ""
	}
	if len(value) <= maxRunes {
		// A grapheme needs at least one byte, including malformed UTF-8.
		return value, false
	}

	keep := maxRunes
	if maxRunes > 3 {
		keep -= 3
	}
	cut := keep
	if !asciiPreviewPrefix(value[:maxRunes+1]) {
		cut = unicodePreviewCut(value, maxRunes, keep)
		if cut == len(value) {
			return value, false
		}
	}
	if maxRunes <= 3 {
		return value[:cut], true
	}
	return value[:cut] + "...", true
}

func asciiPreviewPrefix(prefix string) bool {
	for index := 0; index < len(prefix); index++ {
		if prefix[index] >= utf8.RuneSelf || prefix[index] == '\r' {
			return false
		}
	}
	return true
}

func unicodePreviewCut(value string, limit, keep int) int {
	// Check one rune beyond the limit: even an ASCII base can be followed
	// by a combining mark. Latin through U+02FF and unified Han ideographs
	// break individually among themselves, except for CRLF.
	var end, cut, start, count int
	simple := true
	for n := 1; n <= limit+1; n++ {
		if end == len(value) {
			return end
		}
		r, size := utf8.DecodeRuneInString(value[end:])
		end += size
		if n == keep {
			cut = end
		}
		switch {
		case r == utf8.RuneError && size == 1:
			// uniseg consumes one rune at a time through the last bad byte,
			// then resumes grapheme segmentation on the valid suffix.
			start, count, simple = end, n, true
		case r == '\r' || (r >= 0x300 && (r < 0x4e00 || r > 0x9fff)):
			simple = false
		}
	}
	if simple || !utf8.ValidString(value[end:]) {
		return cut
	}

	// Only consume interior breaks. The last cluster may continue into the
	// next window, but its presence proves truncation at exactly limit breaks.
	for {
		breaks := previewGraphemeBreaks(value[start:])
		complete := len(breaks) - 2
		if count < keep && count+complete >= keep {
			cut = start + breaks[keep-count]
		}
		if count+complete >= limit {
			return cut
		}
		if start+breaks[len(breaks)-1] == len(value) {
			return len(value)
		}
		start += breaks[complete]
		count += complete
	}
}

// Keep the segmenter's per-break byte offset scans short. Only grow the
// window when the first cluster fills it, even if a later cluster is huge.
func previewGraphemeBreaks(value string) []int {
	end := min(len(value), 64)
	for end < len(value) && !utf8.RuneStart(value[end]) {
		end++
	}
	breaks := uax29.FindGraphemeBreaks(value[:end])
	if len(breaks) == 2 && end < len(value) {
		// Look through nonspacing marks and include one rune of lookahead.
		// The segmenter still decides whether there is a break.
		for end < len(value) {
			r, size := utf8.DecodeRuneInString(value[end:])
			end += size
			if !unicode.Is(unicode.Mn, r) {
				break
			}
		}
		breaks = uax29.FindGraphemeBreaks(value[:end])
	}
	for len(breaks) == 2 && end < len(value) {
		// For oversized sequences such as emoji joined by ZWJs, use the
		// same UAX #29 rules with precomputed byte offsets.
		end += min(end, len(value)-end)
		for end < len(value) && !utf8.RuneStart(value[end]) {
			end++
		}
		breaks = uax29.FindGraphemeBreaksWithRules(value[:end])
	}
	return breaks
}

func isLikelyCompactColumn(columnName string) bool {
	name := strings.ToLower(strings.TrimSpace(columnName))
	return name == "id" || strings.HasSuffix(name, "_id")
}
