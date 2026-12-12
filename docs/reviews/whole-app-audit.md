# Whole-app review — 6–7 December 2026

Devin’s Claude Fable 5.2 High and Gemini Neon High independently reviewed
`ef2e50ce782f9d6eff9b67de7ce4950d666cb86b`. Fable prioritized correctness,
persistence, native commands, and release checks; Neon covered the keyboard
workbench, Unicode rendering, accessibility, and documentation. Their first
completed reports contained eight and ten findings, respectively, with overlap.
Both were source reviews. Fable did not closely inspect every backup or
onboarding path, and neither report is evidence of native runtime coverage.

## Changes accepted

| Area and baseline findings | Decision and verification |
| --- | --- |
| Connection and keyboard workflows (Neon 1–3, 7–8) | Settings accepts Backspace and saves the health-check mode. Changing databases clears old Results, selection, fullscreen state, and profiler highlights. Alerts, Dashboard, fullscreen, and the Row Inspector restore visible focus. Shorter titles and flexible field widths help at narrow sizes. Fixed stale health statuses, status flashes, engine badges, and Query hints. VTE journeys passed at 80×24 and 120×34. |
| Manual SQL (Fable 3 and smaller findings) | Give the newest result request ownership of the grid. Distinguish cancel from timeout, render error text literally, and show results from `VALUES` and `TABLE`. An interrupted write's warning identifies the connection and waits for a foreground refresh to finish. PostgreSQL VTE exercised cancellation, the 30-second timeout, and dismissing the write warning after a refresh. |
| MCP read-only tools (Fable 1–2, Neon 5) | Lex by engine; require native read-only transactions, prepare PostgreSQL reads, and require explicit profile opt-in where the cloud driver lacks a read-only transaction. SQLite-family `explain_query` returns plans, and repeated column names retain separate values. STDIO queries and plans passed against SQLite, PostgreSQL, MySQL, and local libSQL. D1 uses mocked driver tests. |
| Saved profiles (Fable 4) | Serialize mutations, reload under the lock, and compare edits against the original profile by ID. On Linux, MCP could read profiles from a non-writable config directory and refused to save there. Ten independent MCP writers preserved every new profile. VTE verified failed-connect retries after cross-process deletion, both save buttons and Dashboard return after a newly saved profile failed to connect, and recovery from conflicting edits via `R`. |
| Import and backup (Fable 5) | Import refuses read-only profiles and shares native arguments and private saved credentials with Restore. Profiles can still use the native client's ambient credentials and TLS settings when those fields are unset. Real PostgreSQL authentication verified both ambient password sources, profile precedence, and TLS enforcement. PostgreSQL and MySQL imports continued after an error when requested and reported possible statement failures. SQLite, PostgreSQL, and MySQL backups passed create → inspect → restore with an exact Unicode value. |
| Update and packaging (Fable 6, 8) | Self-update and both installers require matching checksums before replacing an executable. The Bash terminal spinner shows verification errors. Tests covered missing manifests, missing entries, mismatches, and valid downloads. Bash also installed the public Tamor binary in an isolated directory. Release-action references were pinned and `actionlint` passed. |
| Browsing and accessibility (Neon 6, 10) | Quote literal table and column names separately from qualified relations. A SQLite regression covers dotted, space-padded names in browse, filter, server sort, metadata, and export. Results labels SQL NULL and escapes control characters in previews. VTE and an exact CSV verified that underlying values keep their newlines and tabs. |
| Change Profiler and onboarding (Neon 9 and smoke tests) | Report previews distinguish NULL from empty text. A reopened SQLite checkpoint records dbterm activity before its UI opens; VTE also ran Start → write → Stop → diff. The guide and Features page describe incremental journaling and trigger-free snapshot comparison. First-run SQLite setup and the generated review profiles were exercised. |
| Website (Lighthouse follow-up) | Fixed the five failures on the public-homepage baseline and four more on the candidate Features page. Lighthouse 13.4.1 reported accessibility and contrast scores of 100 on the built homepage (desktop/mobile), Features, and Backup. Site type, build, and discovery checks passed. |

## Redraw measurements (Neon 4)

Median of three tview/tcell simulation runs on Linux at 120×36 with a 100×8
table and 30-cell column caps:

| Fixture | Baseline | Candidate |
| --- | ---: | ---: |
| Repeated JSON | 97.2 ms/frame | 2.0 ms/frame |
| Repeated Indic, CJK, and emoji | 185.4 ms/frame | 2.3 ms/frame |
| Distinct mixed-Unicode values | 20.3 ms/frame | 2.9 ms/frame |

The compatibility layer caches exact short-string steps with fixed entry and
string limits and segments each valid string once for width and count. Tests
checked 3,222 Unicode corpus cases against the prior segmentation behavior,
plus malformed bytes and terminal ambiguous-width modes. The benchmarks measure
redraws of those grids; long strings and cache misses still do segmentation.
Tamor's million-row journaling results are tracked separately in the
[Change Profiler guide](../change-profiler.md).

## Code size

The native Import/Restore consolidation, shared advisory locks, and unreachable
rclone branch removal reduce duplicate production code. New handling for query
ownership, profile concurrency, and Unicode rendering offsets those savings.
Production Go moved from 68,966 to 69,076 physical lines; test Go grew from
33,430 to 33,985. This count includes the Unicode compatibility module and
excludes ignored artifacts.

## Follow-up and disposition

Fable identified the profile retry, installer, read-only config, import
compatibility, and superseded-write gaps addressed above. Neon’s focused
diff-only retry found a remaining whitespace trim in table cursor history;
the cursor and refresh lookups now use exact names. The first Fable baseline
attempt and first Neon follow-up timed out; the completed attempts reported
clean Git comparisons.

The later acceptance checks found a focus conflict between a write warning and
a foreground loader. The warning now waits for a normal workspace or Dashboard
draw. Both reviewers found no regression in the revised hunks; the loaders
publish their results and restore focus before a pending warning opens. Neon
found that a new profile could still duplicate itself after a failed connect.
Both models re-reviewed the shared save path. Fable's follow-up also prompted a
check that dismissing the form after a successful save updates the displayed
Dashboard list. The terminal checks reproduced both defects and verified the
retry and dismissal paths at 80×24 and 120×34 after the fixes.
Both models found no concrete regression in the final static check of the
Dashboard return.

- **Deferred:** Fable 7's hard result-byte ceiling needs to preserve paging and
  lossless copy/export. Also deferred: PostgreSQL schema names with literal
  dots, parenthesized queries and `RETURNING` result routing, opt-in spreadsheet
  formula protection, clean-restore confirmation redesign, hosted credential
  changes, and package-template automation. Each needs broader behavior changes
  or independent runtime coverage.
- **Declined:** size-only source splits, replacing Indic-aware segmentation with
  an incompatible implementation, and re-enabling generic rclone publication.
  Kept the documented daylight-saving scheduling behavior. Site security headers,
  native log-stream journals, and recovery rehearsal receipts are separate work.
- **Limits:** full Linux Go race/vet and `govulncheck` passed; Linux, macOS, and
  Windows built for amd64 and arm64. PowerShell’s checksum flow ran with mocked
  downloads on Linux. Native macOS/Windows service runtime, the installed MSIX,
  MariaDB journal behavior, hosted Turso/D1, and terminal screen readers remain
  unverified.

Public release and package-channel status is recorded in
[the distribution log](../distribution-log.md). The audit working tree is
separate from the published Tamor release.
