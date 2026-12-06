module github.com/shreyam1008/dbterm

go 1.26.0

toolchain go1.27.4

// tcell/tview need Indic-aware grapheme segmentation for terminal cell layout.
replace github.com/rivo/uniseg => ./internal/uniseg

require (
	filippo.io/age v1.4.0
	github.com/SCKelemen/unicode/v6 v6.2.0
	github.com/gdamore/tcell/v2 v2.13.10
	github.com/go-sql-driver/mysql v1.11.0
	github.com/klauspost/compress v1.20.5
	github.com/lib/pq v1.12.3
	github.com/modelcontextprotocol/go-sdk v1.9.0
	github.com/peterheb/cfd1 v0.3.14
	github.com/pkg/sftp v1.13.13
	github.com/rivo/tview v0.42.0
	github.com/rivo/uniseg v0.4.7
	github.com/tursodatabase/libsql-client-go v0.0.0-20260528064733-9d5d30a29a60
	golang.org/x/crypto v0.60.0
	golang.org/x/sys v0.50.0
	modernc.org/sqlite v1.64.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	filippo.io/hpke v0.4.0 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.0 // indirect
	github.com/coder/websocket v1.8.12 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.3.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/exp v0.0.0-20260212183809-81e46e3db34a // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)
