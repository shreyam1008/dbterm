package ui

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

func TestBinaryResultPreviewUsesHexWithoutLosingRawBytes(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT X'0001020a1bff41' AS payload UNION ALL SELECT X'ffffffffffffff'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	table := newResultTable()
	if _, err := populateTable(table, rows); err != nil {
		t.Fatal(err)
	}
	cell := table.GetCell(1, 0)
	if want := "BLOB 7 B: 0x0001020a1bff41"; cell.Text != want {
		t.Fatalf("binary preview = %q, want %q", cell.Text, want)
	}
	reference := cell.GetReference().(resultCellReference)
	wantBytes := []byte{0, 1, 2, '\n', '\x1b', 255, 'A'}
	if got, ok := reference.rawValue.([]byte); !ok || !bytes.Equal(got, wantBytes) || reference.value != string(wantBytes) {
		t.Fatal("binary preview lost or aliased the complete raw value")
	}
	if reference.isNull {
		t.Fatal("binary preview was marked NULL")
	}
}

func TestEmptyBinaryResultPreviewIsDistinctFromNullAndEmptyText(t *testing.T) {
	binary, _ := newResultCellReference([]byte{}, "BYTEA").preview()
	null, _ := newResultCellReference(nil, "BYTEA").preview()
	text, _ := newResultCellReference([]byte{}, "TEXT").preview()
	if binary != "BLOB 0 B (empty)" || null != "NULL (SQL)" || text != "" {
		t.Fatalf("empty previews = binary %q, NULL %q, text %q", binary, null, text)
	}
}

func TestSingleLineResultPreviewKeepsLosslessReference(t *testing.T) {
	const value = "line\r\nnext\t\x00\x1b\u2028"
	const visible = `line\r\nnext\t\x00\x1b\u2028`
	cell := newResultCellReference(value, "TEXT")
	if preview, _ := cell.preview(); preview != visible {
		t.Fatalf("preview = %q, want %q", preview, visible)
	}
	if cell.value != value || cell.rawValue != value {
		t.Fatal("rendering changed the full value used by copy and export")
	}
	if preview, _ := newResultCellReference("NULL", "TEXT").preview(); preview != "NULL" {
		t.Fatalf("literal NULL preview = %q", preview)
	}
}

func TestLargeBinaryResultPreviewIsBounded(t *testing.T) {
	value := bytes.Repeat([]byte{255}, 1024*1024)
	reference := newResultCellReference(value, "BYTEA")
	preview, _ := reference.preview()
	want := "BLOB 1048576 B: 0x" + strings.Repeat("ff", maxBinaryPreviewLen) + "..."
	if preview != want || len(preview) > maxCellPreviewRunes {
		t.Fatalf("large binary preview = %q, want bounded %q", preview, want)
	}
	if len(reference.value) != len(value) {
		t.Fatal("large binary preview lost the full value")
	}
}

func TestNumericResultPreviewKeepsTheFullValue(t *testing.T) {
	for _, test := range []struct {
		value float64
		want  string
	}{
		{1000000, "1000000"},
		{12345.6789, "12345.6789"},
		{-0.0000001234567, "-1.234567e-07"},
	} {
		ref := newResultCellReference(test.value, "")
		preview, _ := ref.preview()
		if ref.value != test.want || preview != test.want {
			t.Errorf("%v: full value %q and preview %q, want %q", test.value, ref.value, preview, test.want)
		}
	}
}

func TestResultTextPreviewPreservesGraphemeBoundaries(t *testing.T) {
	longCluster := "a" + strings.Repeat("\u0301", 400)
	tests := []struct {
		name      string
		value     string
		limit     int
		want      string
		truncated bool
	}{
		{name: "empty", limit: 5},
		{name: "exact limit", value: "क्षक्षक्षक्षक्ष", limit: 5, want: "क्षक्षक्षक्षक्ष"},
		{name: "ASCII prefix", value: "abcdefक्ष", limit: 5, want: "ab...", truncated: true},
		{name: "CRLF", value: "\r\nabcd", limit: 5, want: "\r\nabcd"},
		{name: "combining at cutoff", value: "abe\u0301cd", limit: 3, want: "abe\u0301", truncated: true},
		{name: "Indic conjunct", value: "क्षक्षक्षक्षक्षक्ष", limit: 5, want: "क्षक्ष...", truncated: true},
		{name: "emoji ZWJ", value: strings.Repeat("👩‍💻", 7), limit: 6, want: "👩‍💻👩‍💻👩‍💻...", truncated: true},
		{name: "regional indicators", value: strings.Repeat("🇮🇳", 7), limit: 6, want: "🇮🇳🇮🇳🇮🇳...", truncated: true},
		{name: "cluster crosses prefix", value: longCluster + "BCDE", limit: 1, want: longCluster, truncated: true},
		{name: "one large cluster", value: longCluster, limit: 1, want: longCluster},
		{name: "zero limit", value: "hello", want: "", truncated: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, truncated := resultTextPreview(tt.value, tt.limit)
			if got != tt.want || truncated != tt.truncated {
				t.Fatalf("preview = (%q, %v), want (%q, %v)", got, truncated, tt.want, tt.truncated)
			}
		})
	}
}

func TestResultTextPreviewPreservesMalformedUTF8Behavior(t *testing.T) {
	for _, value := range []string{"e\u0301\xffabcdef", "\xffe\u0301abcde", "ab\xff\xfeक्ष👩‍💻XYZ"} {
		for limit := 1; limit <= 7; limit++ {
			got, _ := resultTextPreview(value, limit)
			if want := legacyResultTextPreview(value, limit); got != want {
				t.Fatalf("preview(%q, %d) = %q, want legacy %q", value, limit, got, want)
			}
		}
	}
}

func TestLargeResultValueKeepsLosslessReference(t *testing.T) {
	value := strings.Repeat("界", 350000)
	preview, truncated := resultTextPreview(value, maxCellPreviewRunes)
	if !truncated || preview != strings.Repeat("界", maxCellPreviewRunes-3)+"..." {
		t.Fatalf("large value preview = %q, truncated = %v", preview, truncated)
	}
	reference := newResultCellReference(value, "TEXT")
	if reference.value != value || reference.rawValue != value {
		t.Fatal("large value lost its complete copy/export value")
	}
}

// Keep the previous implementation as a short-input behavior oracle, not a
// benchmark path: its repeated full-string segmentation is prohibitively slow
// even for a few kilobytes.
func legacyResultTextPreview(value string, limit int) string {
	if limit <= 0 || value == "" {
		return ""
	}
	if uniseg.GraphemeClusterCount(value) <= limit {
		return value
	}
	var clusters []string
	for len(value) > 0 {
		cluster, rest, _, _ := uniseg.FirstGraphemeClusterInString(value, -1)
		clusters = append(clusters, cluster)
		value = rest
	}
	if limit <= 3 {
		return strings.Join(clusters[:limit], "")
	}
	return strings.Join(clusters[:limit-3], "") + "..."
}

var resultTextPreviewBenchmarkSink string

func BenchmarkResultTextPreview(b *testing.B) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "120B", value: strings.Repeat("x", 120)},
		{name: "512B", value: strings.Repeat("x", 512)},
		{name: "1KiB", value: strings.Repeat("x", 1024)},
		{name: "1MiB", value: strings.Repeat("x", 1024*1024)},
		{name: "4MiB", value: strings.Repeat("x", 4*1024*1024)},
		{name: "1MiB_Unicode", value: strings.Repeat("界", 350000)},
	}
	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				resultTextPreviewBenchmarkSink, _ = resultTextPreview(tt.value, maxCellPreviewRunes)
			}
		})
	}
}

// Measure actual terminal drawing separately from query/preview preparation.
// The row count remains fixed while cell length changes, so regressions in
// visible-cell layout are not mistaken for database or pagination latency.
func BenchmarkResultTableDraw(b *testing.B) {
	for _, cellRunes := range []int{16, 100} {
		name := "short_cells"
		if cellRunes == 100 {
			name = "preview_limit_cells"
		}
		b.Run(name, func(b *testing.B) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				b.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(120, 36)
			table := tview.NewTable().SetBorders(true).SetSelectable(true, true).SetFixed(1, 0)
			table.SetRect(0, 0, 120, 36)
			for row := 0; row <= 100; row++ {
				for col := 0; col < 8; col++ {
					table.SetCell(row, col, tview.NewTableCell(strings.Repeat("x", cellRunes)).SetMaxWidth(30))
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				table.Draw(screen)
			}
		})
	}
}
