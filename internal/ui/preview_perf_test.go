package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rivo/tview"
)

func TestDocumentPreviewBoundaries(t *testing.T) {
	for _, value := range []string{
		"Café · 東京\r\nrésumé",
		"界\u0301a#️⃣b\u0600cक्ष👩🏽‍💻🇮🇳",
		"\xffe\u0301a\r\nक्ष👩🏽‍💻",
		"e\u0301a\r\nक्ष\xff🇮🇳\ufffd",
	} {
		for limit := 1; limit <= 16; limit++ {
			got, truncated := resultTextPreview(value, limit)
			want := legacyResultTextPreview(value, limit)
			if got != want || truncated != (want != value) {
				t.Fatalf("preview(%q, %d) = (%q, %v), want %q", value, limit, got, truncated, want)
			}
		}
	}
}

func TestDocumentPreviewAcrossWindows(t *testing.T) {
	const group = "e\u0301क्ष👩🏽‍💻🇮🇳\r\n" // five graphemes
	value := strings.Repeat(group, 20)
	if got, truncated := resultTextPreview(value, 100); truncated || got != value {
		t.Fatalf("exact limit preview = (%q, %v)", got, truncated)
	}
	want := strings.Repeat(group, 19) + "e\u0301क्ष..."
	if got, truncated := resultTextPreview(value+"!", 100); !truncated || got != want {
		t.Fatalf("over limit preview = (%q, %v), want %q", got, truncated, want)
	}
}

func TestDocumentPreviewMalformedTail(t *testing.T) {
	// The compatibility iterator takes a single rune while any malformed
	// byte remains, even if the byte is well beyond the visible prefix.
	value := "e\u0301\r\n" + strings.Repeat("x", 4096) + "\xff"
	if got, truncated := resultTextPreview(value, 3); !truncated || got != "e\u0301\r" {
		t.Fatalf("preview = (%q, %v)", got, truncated)
	}
}

func TestDocumentPreviewEscapesWithoutChangingBytes(t *testing.T) {
	const heading = "Café · 東京\r\n"
	value := heading + strings.Repeat("x", 4096) + "\x00\xff"
	ref := newResultCellReference([]byte(value), "TEXT")
	const visible = `Café · 東京\r\n`
	want := visible + strings.Repeat("x", maxCellPreviewRunes-3-len([]rune(visible))) + "..."
	got, _ := ref.preview()
	if got != want {
		t.Fatalf("preview = %q, want %q", got, want)
	}
	cell := tview.NewTableCell(got).SetReference(ref)
	queryValue, _ := resultReferenceQueryValue(cell)
	queryValue.([]byte)[0] = '!'
	if ref.value != value || resultExportCellText(cell) != value {
		t.Fatal("preview or query parameter changed the full document used by copy/export")
	}
}

// Measure the grid's reference + preview work after Rows.Scan. The document
// matches scripts/large-result-fixture.py; drivers may return text as []byte.
func BenchmarkResultCellDocumentPreview(b *testing.B) {
	document := strings.Repeat("Gate 3 · Deliver at reception [red].\n", 800)
	for _, tc := range []struct {
		name string
		raw  any
		typ  string
	}{
		{"Short", "Brücke – Café", "TEXT"},
		{"ASCII_1MiB", strings.Repeat("x", 1<<20), "TEXT"},
		{"Document", document, "TEXT"},
		{"DocumentBytes", []byte(document), "TEXT"},
		{"MixedCRLF", strings.Repeat("Café · 東京 · e\u0301 · क्ष · 👩🏽‍💻\r\n", 512), "TEXT"},
		{"CJK_1MiB", strings.Repeat("界", 350000), "TEXT"},
		{"InvalidLead", "\xff" + strings.Repeat("界", 384), "TEXT"},
		{"InvalidTail", strings.Repeat("e\u0301界", 4096) + "\xff", "TEXT"},
		{"LongCluster", "e" + strings.Repeat("\u0301", 2048) + strings.Repeat("x", 256), "TEXT"},
		{"Blob_1MiB", bytes.Repeat([]byte{0, 255}, 1<<19), "BLOB"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				ref := newResultCellReference(tc.raw, tc.typ)
				resultTextPreviewBenchmarkSink, _ = ref.preview()
			}
		})
	}
}
