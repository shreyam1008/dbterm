# dbterm distribution and promotion log

## Gandaki package availability — 1 January 2027

[Compare versions](https://dbterm.shreyam1008.com.np/#package-versions) before
installing. Signed APT, Homebrew and Scoop serve v0.17.0. The US x64 Store
catalog offers 0.11.1.0 and the WinGet community repository lists 0.14.0.

The [Windows Server 2025 run](https://github.com/shreyam1008/dbterm/actions/runs/53133676386)
used WinGet 1.30.320 with the published 0.14.0 and candidate 0.17.0 manifests.
Both validated. On x64 the upgrade, fresh installation and removal passed.
The installed `dbterm.exe` matched the GitHub release hash after each install.
The arm64 installer hash matched the release; native arm64 testing and community
publication remain pending.

## Gandaki release — 29 December 2026

[v0.17.0 Gandaki](https://github.com/shreyam1008/dbterm/releases/tag/v0.17.0)
shipped from `ffde2ee` via [PR #36](https://github.com/shreyam1008/dbterm/pull/36).
[Main CI](https://github.com/shreyam1008/dbterm/actions/runs/52482199835)
and [release](https://github.com/shreyam1008/dbterm/actions/runs/52482199770)
passed. The Git tag, Go proxy `@latest` and `go mod download` resolved to
the merge commit. The [versioned Go page](https://pkg.go.dev/github.com/shreyam1008/dbterm@v0.17.0)
served the new README after indexing.

All ten assets matched GitHub's SHA-256 digests. The nine payloads matched
`checksums.txt`. Six local Go 1.27.5 builds reproduced the Linux, macOS and
Windows amd64 and arm64 executables byte for byte. Both Debian packages
contained the matching Linux binaries. The source archive matched all 620
tracked files. The classic Snap contained the tagged README and license.
Its executable matched a separate rebuild using the Snap recipe, which
omits the commit ID.
The Snap remains a GitHub download.

The installer selected Gandaki. The downloaded Linux binary completed the
[SQLite walkthrough](first-workflow.md) in VTE, including stepping between
changes, verifying manifests, removing journal objects and reopening the
saved comparison. The encrypted zstd recovery drill preserved duplicates
and foreign keys. A wrong identity returned no rows. A replacement restore
required clean mode, confirmation and the exact disposable destination.

On the [million-invoice backup fixture](reviews/terminal-explorer.md#december-29-from-two-sqlite-files-to-a-changed-field),
the v0.16.0 and v0.17.0 Linux downloads returned the same 1,000 ordered changes.
An independent SQLite join confirmed every balance. Medians across three
alternating runs on CPU 3 were 893 ms in Trishuli and 883 ms in Gandaki.
Input hashes were unchanged. Interrupting the comparison emitted no partial
rows and closing the output pipe early left no staging files. The larger
Gandaki speedups are for [live checkpoint scans](reviews/performance-history.md).

Both [APT signatures](apt-signing.md), all four indexes and both packages
verified. An isolated APT client downloaded v0.17.0 for amd64 and arm64.
Using local copies of the signed repositories, a separate amd64 test
installed v0.16.0, upgraded to v0.17.0 and purged the package. Both installed
executables matched the release bytes and returned `42` from SQLite.
The [website deployment](cloudflare-hosting.md#gandaki-hosting-check--29-december-2026)
preserved the signed repository.

[Homebrew #12](https://github.com/shreyam1008/homebrew-tap/pull/12) passed
[installation tests on macOS and Linux](https://github.com/shreyam1008/homebrew-tap/actions/runs/52483206815).
The [published formula](https://github.com/shreyam1008/homebrew-tap/blob/19b7267/Formula/dbterm.rb)
matches the local recipe and pins the tagged source archive's SHA-256.
The [post-merge workflow](https://github.com/shreyam1008/homebrew-tap/actions/runs/52484615958)
tests the tap on both platforms.

[Scoop #21](https://github.com/shreyam1008/scoop-bucket/pull/21) passed
Windows checks [before](https://github.com/shreyam1008/scoop-bucket/actions/runs/52483209040)
and [after merge](https://github.com/shreyam1008/scoop-bucket/actions/runs/52483435310).
Both executable hashes in the published manifest match the release downloads.

On isolated Arch Linux, `makepkg` reproduced `.SRCINFO` and both packages
preserved the executable and license. The x86_64 installation passed
`pacman -Qkk`, returned `42` from SQLite and uninstalled cleanly. The aarch64
package was cross-built and inspected only. AUR RPC returned no `dbterm-bin` entry.

The [WinGet directory](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm)
still listed v0.14.0. The three local v0.17.0 candidates passed Microsoft's
1.28.0 schemas and both hashes matched. Native validation and installation
were pending at release time. The [US Store](microsoft-store.md) served v0.11.1.0. The
[x64 MSIX build](https://github.com/shreyam1008/dbterm/actions/runs/52482996002)
produced `0.17.0.0`, SHA-256
`24194837067f7e91e147a29bd907faaf8cfc81e31c7c6861a0613c847bd03e06`.
The receipt, identity, alias and embedded executable matched. Upload was
skipped pending Partner Center access and installed-package acceptance.

[Portfolio #85](https://github.com/shreyam1008/buggy/pull/85) added the
performance history to the project page and both public text indexes.
Chrome verified all five project links and the channel versions at 390
and 1440 px on the [deployed revision](https://github.com/shreyam1008/buggy/runs/162366751308).
AlternativeTo, SaaSHub and the Awesome TUI database category still linked
to both the website and repository.

## Trishuli release — 29 December 2026

[v0.16.0 Trishuli](https://github.com/shreyam1008/dbterm/releases/tag/v0.16.0)
shipped from `b560160` via [PR #33](https://github.com/shreyam1008/dbterm/pull/33).
[Main CI](https://github.com/shreyam1008/dbterm/actions/runs/52468242374)
and [release](https://github.com/shreyam1008/dbterm/actions/runs/52468242507)
passed. The tag, Go proxy `@latest` and `go mod download` resolved to
the merge commit. [pkg.go.dev](https://pkg.go.dev/github.com/shreyam1008/dbterm@v0.16.0)
served the Trishuli README after a short indexing delay.

All ten assets matched GitHub's SHA-256 digests. The nine payloads matched
`checksums.txt`. All six Go 1.27.5 executables matched independent builds
byte for byte, and both Debian packages contained the matching Linux binaries.
The tagged archive matched all 614 tracked files. The GitHub classic Snap
contained the tagged license, README and an executable identical to a rebuild
using its recipe. The recipe sets the release version without a commit, so
the Snap reports `Build dev`. Snap Store publication remains deferred.

The Linux installer selected v0.16.0 from `latest`. In a real VTE terminal,
the download completed the [practice workflow](first-workflow.md), verified
the backup manifest, removed the journal objects and reopened the saved
comparison. The CLI rejected a write, multiple statements and an oversized
cell, and preserved typed values and duplicate counts. On two local SQLite
backups of a million invoices with integer primary keys, both releases
returned the same 1,000 ordered changes. Median time fell from 41.56 s to
0.79 s. [Measurements](reviews/terminal-explorer.md#measurements) include the
small-table results, fallback thresholds and rerun against DBX.

Both [APT signatures](apt-signing.md) verified. All four signed package
indexes and both Debian downloads matched. An isolated APT client using
`signed-by` selected and downloaded v0.16.0 on both amd64 and arm64. The
amd64 install was simulated. The [site deployment](cloudflare-hosting.md#hosting-check--29-december-2026)
preserved the complete APT tree.

[Homebrew #11](https://github.com/shreyam1008/homebrew-tap/pull/11) passed
macOS and Linux installation checks
[before](https://github.com/shreyam1008/homebrew-tap/actions/runs/52469605304)
and [after merge](https://github.com/shreyam1008/homebrew-tap/actions/runs/52470091464).
The public formula's hash matches the tagged source archive.
[Scoop #20](https://github.com/shreyam1008/scoop-bucket/pull/20) passed
Windows checks [before](https://github.com/shreyam1008/scoop-bucket/actions/runs/52469670996)
and [after merge](https://github.com/shreyam1008/scoop-bucket/actions/runs/52470025699).
Both hashes in the public bucket match the Windows downloads.

On isolated Arch Linux x86_64, `makepkg` 7.1.0 reproduced `.SRCINFO`.
Both packages preserved the release executable and license. On x86_64,
`pacman -Qkk` found zero altered files. The installed CLI reported `b560160`,
returned `42` from SQLite and uninstalled cleanly. The aarch64 package was
cross-packaged and inspected only. AUR RPC returned no `dbterm-bin` entry.

The [WinGet directory](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm)
still listed v0.14.0. The three local v0.16.0 manifest candidates passed
Microsoft's 1.28.0 schemas and both Windows hashes matched. Native validation
and installation remain pending. The [US Store](microsoft-store.md) served
v0.11.1.0. The [x64 package build](https://github.com/shreyam1008/dbterm/actions/runs/52469415454)
produced `0.16.0.0`, SHA-256
`1613a79ef4ad4302429ca07c76ec34e7b109f10cce6dd136efe9ccb74dcac856`.
The receipt, identity, execution alias and embedded executable matched. The
upload job was skipped. Listing access and installed-package acceptance remain pending.

[Portfolio #84](https://github.com/shreyam1008/buggy/pull/84) adds direct
links to the report guide, shell examples, SQLite playground and measurements
from the dbterm project. The [directory checks](#directory-and-catalogue-submissions)
confirmed the revised SaaSHub description and the working Awesome TUI category.

## Sunkoshi release — 19 December 2026

[v0.15.0 Sunkoshi](https://github.com/shreyam1008/dbterm/releases/tag/v0.15.0)
shipped from `f7c96f9` via [PR #30](https://github.com/shreyam1008/dbterm/pull/30).
[Main CI](https://github.com/shreyam1008/dbterm/actions/runs/50510663367)
and [publication](https://github.com/shreyam1008/dbterm/actions/runs/50510663364)
passed. The tag, Go proxy version and `@latest` resolved to the same commit.
[pkg.go.dev](https://pkg.go.dev/github.com/shreyam1008/dbterm@v0.15.0)
served the new README and query command.

All six Go 1.27.5 executables matched local rebuilds byte for byte. The nine
downloads matched `checksums.txt` and all ten assets matched GitHub's digests.
Both Debian packages contained the matching Linux binaries. The classic Snap
on GitHub contained the tagged README and license. Its executable matched
a local rebuild using the Snap recipe, which sets the version but omits
the commit: `--version` reports Sunkoshi and `Build dev`.

The isolated Linux amd64 installer selected Sunkoshi from `latest`. The
downloaded CLI read a saved profile and a SQLite file, accepted stdin,
distinguished NULL from empty text, preserved `9007199254740993`, `नेपाल`
and binary data, and rejected a delete, a second statement and an oversized
cell without emitting partial JSON. The backup comparison reported one
insert, one update and two deletes, including one copy of a duplicate row.
Both input hashes were unchanged and staging was empty. The
[DBX comparison](reviews/terminal-explorer.md#measurements) reports the
downloaded executable's timings and links the pre-release measurements.

[Windows CI](https://github.com/shreyam1008/dbterm/actions/runs/50512575534/job/155859912477)
exposed a timing assumption in the CLI test. A trivial `SELECT 1` can
finish before the clock advances, even with `--timeout 1ns`. The
[revised Windows run](https://github.com/shreyam1008/dbterm/actions/runs/50513351242/job/155862323250)
used a query that emits a first row immediately, then reads up to a million
recursive values in batches. Both `1ns` and `10ms` produced a deadline error
with empty stdout. A deadline can expire during connection or streaming.
It requests cancellation, without guaranteeing an exact return time.

Both public APT signatures verified against the [pinned fingerprint](apt-signing.md).
The four amd64 and arm64 indexes matched the signed metadata, and the served
packages matched the release. The [site deployment](cloudflare-hosting.md#hosting-check--19-december-2026)
preserved the repository.

[Homebrew #10](https://github.com/shreyam1008/homebrew-tap/pull/10)
passed installation tests on macOS and Linux
[before](https://github.com/shreyam1008/homebrew-tap/actions/runs/50511234597)
and [after merge](https://github.com/shreyam1008/homebrew-tap/actions/runs/50512126198).
The public formula matches the tagged archive's SHA-256.
[Scoop #19](https://github.com/shreyam1008/scoop-bucket/pull/19)
merged after Windows checks. The [merged bucket](https://github.com/shreyam1008/scoop-bucket/actions/runs/50511544285)
passed installation, version, update and removal checks. Both Windows hashes
match the downloads.

In an isolated Arch Linux x86_64 environment, `makepkg` 7.1.0 stripped
the prebuilt executable a second time. The staged file matched the release
but the packaged file was 132 bytes smaller. With `!strip` and `!debug`,
`makepkg --printsrcinfo` matched `.SRCINFO` and both packages preserved
the release executable and license byte for byte. On x86_64, `pacman`
installed the package, reported zero altered files and removed it cleanly.
The installed `dbterm` reported `f7c96f9` and returned `42` from a SQLite
query. The aarch64 package was cross-packaged and inspected only. AUR
publication is pending.

The public [WinGet directory](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm)
and [catalog](https://cdn.winget.microsoft.com/cache/source2.msix) listed
v0.14.0. The catalog's manifest hash and both Windows asset digests matched
that release. The US Microsoft Store catalog served `0.11.1.0`.
The [x64 MSIX build](https://github.com/shreyam1008/dbterm/actions/runs/50511129792)
produced `0.15.0.0` with SHA-256
`043e0653b0a231c000bcea64d79c767d484ce7378f63626b07fc9126da59ebcb`.
The receipt, identity, `dbterm.exe` alias and embedded executable matched.
Upload was skipped; installed-package acceptance and listing access are pending.

[Portfolio #80](https://github.com/shreyam1008/buggy/pull/80) updated
[Projects](https://shreyam1008.com.np/projects/) and both text indexes
with the release number and backup measurements. [IndexNow](https://github.com/shreyam1008/buggy/actions/runs/50511948633)
returned HTTP 200 for 69 changed URLs. This confirms receipt only.
[Portfolio #81](https://github.com/shreyam1008/buggy/pull/81) put the
query guide, playground and benchmark links in the generator after the
build overwrote the source copies. The live [Markdown index](https://shreyam1008.com.np/llms.txt)
and [plain text index](https://shreyam1008.com.np/ai.txt) matched the
build byte for byte, with each link present once. Chrome showed the correct
channel versions at 390 and 1440 px. The [second notification](https://github.com/shreyam1008/buggy/actions/runs/50513106208)
received HTTP 200 for 68 changed URLs.

## Arun release — 13 December 2026

[Workbench #23](https://github.com/shreyam1008/dbterm/pull/23) and
[explorer #24](https://github.com/shreyam1008/dbterm/pull/24) landed in order.
[v0.14.0 Arun](https://github.com/shreyam1008/dbterm/releases/tag/v0.14.0)
includes the compact read-only grid, SQL tabs, direct SQLite
backup comparison and recovery checks. DuckDB remains an optional Linux build.
Package channels are tracked independently in [product.json](../product.json).

[Release PR #25](https://github.com/shreyam1008/dbterm/pull/25) shipped from
`f4219e7`. [Main CI](https://github.com/shreyam1008/dbterm/actions/runs/49131258687)
and [publication](https://github.com/shreyam1008/dbterm/actions/runs/49131258655)
passed. The tag and Go proxy `@latest` both resolved to the merge commit.
The [Go package page](https://pkg.go.dev/github.com/shreyam1008/dbterm@v0.14.0)
also served the Arun README.
The six executables, two Debian packages and classic Snap matched `checksums.txt`
and the GitHub asset digests. Both Debian payloads matched the Linux binaries.
An isolated Linux amd64 install from `latest` reported `dbterm v0.14.0 "Arun"`.
On two SQLite images the released CLI found all four planted changes, including
removal of one duplicate keyless row. The report preserved `9007199254740993`
and `नेपाल`. Both file hashes stayed intact and the staging directory emptied.

The public APT `InRelease` and detached `Release.gpg` verified against the
[pinned fingerprint](apt-signing.md). Both plain and compressed indexes for
amd64 and arm64 matched the signed metadata. The package digests in the indexes
and the files published on `gh-pages` matched the release. The
[website deployment](cloudflare-hosting.md#hosting-check--13-december-2026)
preserved the entire `apt/` tree.

[Homebrew #7](https://github.com/shreyam1008/homebrew-tap/pull/7) and
[Scoop #15](https://github.com/shreyam1008/scoop-bucket/pull/15) merged after
installation checks on macOS, Linux and Windows. The formula records the SHA-256
of the tagged source archive. Both Scoop hashes match the Windows executables.
The merged [tap](https://github.com/shreyam1008/homebrew-tap/actions/runs/49132140631)
and [bucket](https://github.com/shreyam1008/scoop-bucket/actions/runs/49132071385)
passed their install tests. The local Arch recipe staged matching executables
and license files for both architectures; no AUR publication was attempted.

[WinGet #505442](https://github.com/microsoft/winget-pkgs/pull/505442)
updates the existing `Shreyam1008.dbterm` package. The three YAML files
passed the 1.28.0 schemas and the two hashes matched the downloads.
Microsoft merged the update on 16 December. All three v0.14.0 manifests
were present in [the public repository](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm/0.14.0)
on 19 December.

The [x64 MSIX candidate](https://github.com/shreyam1008/dbterm/actions/runs/49131709548)
has version `0.14.0.0`, SHA-256
`7f023ab2b24f1db722ed243d7ea941b91d0a9a8241acd90019c6c5ebe14b301e`.
The receipt, package identity, `dbterm.exe` alias and embedded executable matched.
The US catalog still listed `0.11.1.0`. Installed-package acceptance and
Partner Center listing access are pending. Snap remains a download on GitHub.

The [profile card](https://github.com/shreyam1008/shreyam1008/pull/2) and
[portfolio update](https://github.com/shreyam1008/buggy/pull/47) merged.
The public article and Projects page both returned HTTP 200 with self-canonicals
and links to the feature tour, site and source. The portfolio's
[IndexNow run](https://github.com/shreyam1008/buggy/actions/runs/49129879773)
received HTTP 200 for 69 changed URLs. That is submission evidence, not indexing.
[Portfolio #71](https://github.com/shreyam1008/buggy/pull/71) then published
the Arun version and SQLite comparison description to Projects, `ai.txt` and
`llms.txt`. Its [notification](https://github.com/shreyam1008/buggy/actions/runs/49132396851)
also returned HTTP 200.

## Tamor distribution — 6 December 2026

[v0.13.0 Tamor](https://github.com/shreyam1008/dbterm/releases/tag/v0.13.0)
was the current GitHub release. The signed APT indexes and served packages for
amd64 and arm64 matched the release checksums. The Go proxy, product website,
[Homebrew tap](https://github.com/shreyam1008/homebrew-tap/blob/main/Formula/dbterm.rb)
and [Scoop bucket](https://github.com/shreyam1008/scoop-bucket/blob/main/bucket/dbterm.json)
all resolved to v0.13.0.

WinGet published v0.13.0 as `Shreyam1008.dbterm`. The v0.12.0
([#498284](https://github.com/microsoft/winget-pkgs/pull/498284)) and v0.13.0
([#498309](https://github.com/microsoft/winget-pkgs/pull/498309)) manifests
both passed Microsoft's installation validation and merged separately. Both
versions are in the [public WinGet index](https://cdn.winget.microsoft.com/cache/source2.msix).
Tamor's hashed catalog manifest matches the released x64 and arm64 binaries.
The live site's `product.json` still reported WinGet v0.11.2 at this check.
The repository's metadata was updated to v0.13.0 for WinGet, Homebrew and Scoop.

The [v0.13.0.0 x64 MSIX candidate](https://github.com/shreyam1008/dbterm/actions/runs/47616843896)
matches the released Windows binary and package identity. Upload was skipped:
the current Partner Center sign-in could not open the Apps and Games workspace
for the listing. The public US Store serves v0.11.1.0. The classic Snap is
available on GitHub as a release artifact; the Snap Store has no public channel.

## Channel check — 6 December 2026

GitHub and signed APT advertised v0.11.2 at the start of the workbench release.
The owned Homebrew and Scoop repositories pointed to v0.10.0. The US Microsoft
Store catalog listed the x64 package at 0.11.1.0. WinGet's v0.11.2 package had
already published via [PR 445489](https://github.com/microsoft/winget-pkgs/pull/445489),
which used manifest schema 1.28.0 after Microsoft flagged the older schema.
[PR 418259](https://github.com/microsoft/winget-pkgs/pull/418259) is the earlier
stale submission. AUR RPC returned no published `dbterm-bin` package.

Google Search Console's October 404 notice identified only the Cloudflare
email-obfuscation path `/cdn-cgi/l/email-protection`. The other crawled but
unindexed URLs were machine-readable documents or APT metadata, outside the
HTML sitemap. The crawler policy excludes `/cdn-cgi/`. Search Console reported
the sitemap successful with eight discovered pages. The homepage and `/guide/`
were indexed, and Google accepted recrawl requests for both.

The [WinGet v0.12.0 submission](https://github.com/microsoft/winget-pkgs/pull/498284)
uses schema 1.28.0 and verified Windows asset hashes. The
[v0.12.0.0 MSIX](https://github.com/shreyam1008/dbterm/actions/runs/47611756111)
is a validated x64 build candidate; installed-package acceptance and an account
with access to the product in Partner Center are required to submit. The public
US Store remains at v0.11.1.0. Signed APT and GitHub cover Linux distribution;
Snap Store publication is deferred, and the classic build remains a GitHub release artifact.

## Personal Ubuntu publication checkpoint — 12 September 2026

Exact Snap name `dbterm` is registered to `shreyam1008`. PR #17 merged after CI passed. The metadata-only corrected `dbterm_0.11.1_amd64-store1.snap` and its SHA-256/provenance receipts are attached to v0.11.1. Upload now awaits manual classic review; invalid app plugs no longer block review. No candidate/stable channel is public.

The owner approved the Canonical requests, but separate forum authentication has not completed; do not claim a submitted topic. [Windows continuation](https://github.com/shreyam1008/buggy/blob/master/docs/projects/flagship-windows-handoff-2026-09-12.md). The Snap workflow selects the corrected asset for this exact release and verifies its receipt.


Owner: Shreyam Adhikari (`@shreyam1008`)
Canonical product URL: <https://dbterm.shreyam1008.com.np/>
Repository: <https://github.com/shreyam1008/dbterm>
Last package check: 6 December 2026. Website and directory check: 13 December 2026.

This is the execution record for dbterm's public distribution, directory submissions, community posts, authorship links, package listings, and agent-discovery surfaces. Update this file after every submission or status change. Do not mark a platform **live** until a public URL can be opened without the submitting account.

## Status key

### Microsoft Store assessment — 11 September 2026

The owner has requested Microsoft Store expansion after ProtoPeek and TailScout.
The terminal interface is not itself a blocker: a desktop MSIX can declare a
console entry point and `dbterm.exe` execution alias. No dbterm Store reservation,
package, or submission is claimed yet.

Before packaging, test terminal launch, configuration/secret paths, external
PostgreSQL/MySQL tools, backup destinations, native scheduler/service helpers and
upgrade/uninstall behavior under package identity. Do not include credentials or
real customer databases in screenshots or package content. Preserve the existing
Windows release and MIT notices; derive MAJOR.MINOR.PATCH.0 from an exact stable
release tag. A Store package must not try to replace its WindowsApps executable.

Store artifact generation can follow a published stable GitHub release. Automatic
Store submission additionally requires Partner Center Entra API access and the
initial listing setup. See [console execution aliases](https://learn.microsoft.com/en-us/uwp/schemas/appxpackage/uapmanifestschema/element-uap5-appexecutionalias)
and [Store CLI](https://learn.microsoft.com/en-us/windows/apps/publish/msstore-dev-cli/overview).

### Existing channel status definitions

- **Live** — publicly accessible and verified.
- **Pending** — submitted, but waiting for moderation or maintainer review.
- **Submitted, public URL unavailable** — the submission action was recorded, but no public listing can currently be verified.
- **Prepared** — files are ready locally, but nothing has been submitted or published.
- **Not done** — no submission was found.
- **Removed** — the platform or moderators removed the public item.

## Primary product and authorship surfaces

| Surface | Status | Public link | What was done |
| --- | --- | --- | --- |
| Product website | **Live** | <https://dbterm.shreyam1008.com.np/> | Public HTTP redirects to HTTPS. Cloudflare serves the custom domain; see the [deployment and certificate check](cloudflare-hosting.md#hosting-check--13-december-2026). |
| Legacy GitHub Pages URL | **Redirect observed** | <https://shreyam1008.github.io/dbterm/> | The `/features/` redirect reached the right path via an HTTP hop. Use direct canonical HTTPS links everywhere. |
| GitHub repository | **Live** | <https://github.com/shreyam1008/dbterm> | Updated repository homepage, description, topics, README identity, install paths, and release metadata. |
| GitHub profile | **Pinned; card live** | [Author profile](https://github.com/shreyam1008) | [Profile PR #2](https://github.com/shreyam1008/shreyam1008/pull/2) merged. Verified the signed-out profile links to the product site, screenshot tour, source and latest release. |
| Current release | **Live** | <https://github.com/shreyam1008/dbterm/releases/latest> | Release notes, cross-platform binaries, Debian packages, and checksums. |
| Personal case study | **Live** | <https://shreyam1008.com.np/log/building-dbterm/> | Published a personal, screenshot-led case study connecting dbterm to Shreyam Adhikari. The old `/projects/dbterm` route redirects here. |
| Hashnode article | **Live** | <https://shreyam1008.hashnode.dev/why-i-built-dbterm-a-small-database-workbench> | The article declares the personal case study as its canonical URL. Both product and repository links use `nofollow ugc`. |
| Personal identity | **Live** | <https://shreyam1008.com.np/> | Consistent identity used across the product: Shreyam Adhikari, `@shreyam1008`, `shreyam1008.com.np`, and `dbterm.shreyam1008.com.np`. |

## Package and durable discovery surfaces

| Ecosystem | Status | Public link | Current evidence / next action |
| --- | --- | --- | --- |
| GitHub Releases | **Live** | <https://github.com/shreyam1008/dbterm/releases/latest> | Hosts checksummed release assets. |
| Debian packages | **Live** | <https://github.com/shreyam1008/dbterm/releases/latest> | `.deb` assets for amd64 and arm64. |
| APT repository | **Live; signed** | <https://dbterm.shreyam1008.com.np/apt/dists/stable/InRelease> | Signed amd64 and arm64 indexes. See [signing recovery and installation](apt-signing.md). |
| Go module / pkg.go.dev | **Live** | <https://pkg.go.dev/github.com/shreyam1008/dbterm> | Public Go package page and README badge are live. |
| Homebrew | **Live** | <https://github.com/shreyam1008/homebrew-tap/blob/main/Formula/dbterm.rb> | The formula records the published version. |
| Scoop | **Live** | <https://github.com/shreyam1008/scoop-bucket/blob/main/bucket/dbterm.json> | The manifest records the published version and Windows asset hashes. |
| WinGet | **Live** | <https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm> | Install with `winget install --id Shreyam1008.dbterm --exact --source winget`. |
| Microsoft Store | **Listing live** | <https://apps.microsoft.com/detail/9P0RG2ZJ47M8> | MSIX candidates and Store publication are tracked separately. |
| AUR | **Prepared** | — | Local `dbterm-bin` recipe; requires an AUR account to publish. |

## Directory and catalogue submissions

| Platform | Status | Link | Record |
| --- | --- | --- | --- |
| Awesome TUI | **Listed** | <https://awesometui.com/database> | On December 29 the category linked to the product and repository. The [catalog](https://github.com/alvinunreal/awesometui/blob/main/data/projects.json) listed v0.15.0 and `has_detail_page: false`. The former `/dbterm` URL returned 404. Keep the category link and the existing entry. |
| Awesome TUIs | **Listed; refresh submitted** | [Upstream README](https://github.com/rothgar/awesome-tuis#readme) | [Original entry](https://github.com/rothgar/awesome-tuis/pull/875) merged 13 September 2026. [#1096](https://github.com/rothgar/awesome-tuis/pull/1096) updates its description with MariaDB, change tracking and scheduled backups. Check the upstream README after merge. |
| Awesome Stars | **Browser-visible mirror; HTTP 404** | <https://subev.github.io/awesome-stars/awesome/rothgar/awesome-tuis/> | The browser renders the Awesome TUIs list and repository link, but a direct GET returns 404 without that link in the HTML. Count the upstream listing once. |
| Terminal Trove | **Submitted, public URL unavailable** | <https://terminaltrove.com/categories/database/> | On December 29 `/dbterm/` returned 404. Neither the category nor the [3,798-URL sitemap](https://terminaltrove.com/sitemap-0.xml) listed dbterm. Share the live tour in the original email thread. |
| AlternativeTo | **Live** | <https://alternativeto.net/software/dbterm/about/> | Three screenshots, website and repository links verified. [DBeaver is listed](https://alternativeto.net/software/dbterm/). Further edits and suggestions require an authenticated account. |
| Alternative.me | **Submitted, public URL unavailable** | [Existing submissions](https://alternative.me/account/submissions) | Separate from AlternativeTo. The September 8 submission was recorded as pending. On December 13 `/dbterm/` returned 404 and the account queue redirected to sign-in. Check the existing record before following up. |
| SaaSHub | **Live; edit published** | <https://www.saashub.com/dbterm> | The December 29 public page showed the [updated tagline and description](marketing-plan.md#saashub-listing-update--13-december-2026), including the read-only Results grid and checkpoint limits. Both product and repository links were present. |

See the [listing copy](marketing-plan.md#ready-to-use-launch-copy) for the released-feature wording.

### Link checks — 13 December 2026

- The [case study](https://shreyam1008.com.np/log/building-dbterm/) links directly to the product, repository and backup guide. The [projects page](https://shreyam1008.com.np/projects/) links to the product, repository and first workflow. The new direct feature-tour links were visible in both [portfolio PR previews](https://github.com/shreyam1008/buggy/pull/47) only. Recheck production after publication.
- Awesome TUI's HTML exposes both links without `nofollow`. AlternativeTo marks both `nofollow`. SaaSHub has one ordinary product link and also marks product and repository links `nofollow`. The old tagline was still public after the edit request. These are observations of [link attributes](https://developers.google.com/search/docs/crawling-indexing/qualify-outbound-links), not evidence of indexing or ranking credit.
- Check the HTTP status as well as the rendered page. Google [ignores content returned with a 4xx status](https://developers.google.com/search/docs/crawling-indexing/http-network-errors), which rules out counting the Awesome Stars URL as a crawlable listing at this check.

## Current Reddit launch posts

Reddit author used for these posts: [`u/Aggressive_Mention_1`](https://www.reddit.com/user/Aggressive_Mention_1/submitted/).

| Community | Status | Post | Notes |
| --- | --- | --- | --- |
| `r/tui` | **Live** | [I built dbterm: one TUI for database work and scheduled backups](https://www.reddit.com/r/tui/comments/1vplwhi/i_built_dbterm_one_tui_for_database_work_and/) | Short, human launch post with a real screenshot, source link, and AI-assistance disclosure. |
| `r/golang` | **Pending moderator approval** | [dbterm: a cross-platform database TUI and backup agent in Go](https://www.reddit.com/r/golang/comments/1vplwyy/dbterm_a_crossplatform_database_tui_and_backup/) | Submitted with `show & tell` flair. Reddit currently reports that it is awaiting moderator approval. Do not repost while pending. |
| `r/selfhosted` | **Not done** | — | No dbterm submission appears in the author's public submission history. The older marketing checklist incorrectly marked this complete; that checklist has been corrected. |

## Older Reddit posts and cross-posts

These were made before the 16 August launch campaign. They remain useful history, but should not be repeated or treated as fresh launch posts.

| Community | Status | Post |
| --- | --- | --- |
| `r/CLI` | **Live** | [dbeaver on terminal.](https://www.reddit.com/r/CLI/comments/1s6jvox/dbeaver_on_terminal/) |
| `r/learnSQL` | **Live cross-post** | [dbeaver on terminal.](https://www.reddit.com/r/learnSQL/comments/1s6jzs8/dbeaver_on_terminal/) |
| `r/opensource` | **Live cross-post** | [dbeaver on terminal.](https://www.reddit.com/r/opensource/comments/1s6jvxk/dbeaver_on_terminal/) |
| `r/windsurf` | **Live cross-post** | [dbeaver on terminal.](https://www.reddit.com/r/windsurf/comments/1s6jy0l/dbeaver_on_terminal/) |
| `r/Database` | **Removed by moderators** | [dbeaver on terminal.](https://www.reddit.com/r/Database/comments/1s6jz2n/dbeaver_on_terminal/) |

## Search and agent-discovery surfaces

| Surface | Status | Public link | What it provides |
| --- | --- | --- | --- |
| `robots.txt` | **Live** | <https://dbterm.shreyam1008.com.np/robots.txt> | Search crawler rules and sitemap location. |
| Sitemap | **Live** | <https://dbterm.shreyam1008.com.np/sitemap.xml> | Canonical product pages for search discovery. |
| Product Markdown | **Live** | <https://dbterm.shreyam1008.com.np/product.md> | The canonical homepage with `Accept: text/markdown` returned identical bytes. The other seven HTML routes still returned HTML; use direct `.md` links. |
| `llms.txt` | **Live** | <https://dbterm.shreyam1008.com.np/llms.txt> | Short agent-readable product, docs, package, and scope index. |
| `llms-full.txt` | **Live** | <https://dbterm.shreyam1008.com.np/llms-full.txt> | Generated full repository-backed manual corpus. |
| Product JSON | **Live** | <https://dbterm.shreyam1008.com.np/product.json> | Structured product, documentation, and distribution metadata. |
| Agent guide | **Live** | <https://dbterm.shreyam1008.com.np/agents/> | Explains the local MCP server, safety boundary, and agent setup. |
| Agent Skill | **Live** | <https://dbterm.shreyam1008.com.np/.well-known/agent-skills/use-dbterm/SKILL.md> | Installable instructions for agents that use dbterm's local MCP server. |
| Skill index | **Live** | <https://dbterm.shreyam1008.com.np/.well-known/agent-skills/index.json> | Machine-readable Agent Skill discovery index. |
| Documentation Markdown endpoints | **Live** | <https://dbterm.shreyam1008.com.np/guide.md> | Direct Markdown endpoints for the user guide, backup handbook, MCP guide, Change Profiler guide, README, and security policy. |
| RFC 8288 discovery headers | **Live** | <https://dbterm.shreyam1008.com.np/> | The canonical homepage exposes its Markdown alternate, full corpus, agent index, and user guide in HTTP `Link` headers. |

## Search baseline and next check — 13 December 2026

- In a browser sample, “best terminal database explorer” surfaced Harlequin and missed dbterm. The branded query was sometimes corrected to XTerm. Google Images surfaced the portfolio case study and product page but also suggested “db term”. Search results vary by location, time and account. These observations are a baseline, not rank tracking.
- Before the tour, the homepage had zero `img` elements and Features had two. All eight pages shared `command-palette.png`. The [public build check](cloudflare-hosting.md#verify-a-deployment) now passes for eight pages, 36 terminal captures, the [social preview](../site/public/media/dbterm-terminal-database-explorer.png), structured images, sitemap, crawler policy, product data and Markdown. Compare Search Console's Web and Image reports separately over equivalent 28-day windows. A sitemap entry does not establish indexing.
- GitHub shows the updated description on the Go [database explorer](https://github.com/topics/database-explorer?l=go), [database browser](https://github.com/topics/database-browser?l=go) and [database backup](https://github.com/topics/database-backup?l=go) topic pages. The repository is pinned on the author's profile.
- Updated the [repository social preview](https://repository-images.githubusercontent.com/1155124822/fdc674f2-35b4-47f2-9f0a-f599396782d9) for Arun. The signed-out repository HTML's `og:image` and `twitter:image` referenced the same 1280×640 PNG. Its bytes match the published card (SHA-256 `1b938a2f43bc2c40ccf4418c68c54d5e4dfccf723e6ed523eb7ac93ae5169014`).
- [winstall](https://winstall.app/apps/Shreyam1008.dbterm) showed 0.11.2 while [official WinGet manifests](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm) included 0.13.0. Track this as mirror lag, not a reason to resubmit the package. For future [SaaSHub edits](https://www.saashub.com/product-changes/dbterm/new) and AlternativeTo, verify the linked release, supported engines and screenshots before updating existing records. SQLite image comparison ships in Arun; DuckDB requires an optional build.
- Keep the product description and release/preview distinction aligned with the [portfolio listing update](https://github.com/shreyam1008/buggy/pull/47). For the original Terminal Trove email thread: “Following up on my earlier dbterm submission. The terminal explorer supports PostgreSQL, MySQL/MariaDB, SQLite, Turso and D1, with relationship navigation, change checkpoints and scheduled backups. The feature tour is at https://dbterm.shreyam1008.com.np/features/ and the MIT source is at https://github.com/shreyam1008/dbterm. Is anything else needed for review?” Send once on the existing thread after checking the live tour.

## Not completed yet

- AUR account/SSH publication of `dbterm-bin`.
- Follow up on the original Terminal Trove submission.
- `r/golang` moderator approval.
- A carefully tailored `r/selfhosted` post; do not publish it merely to satisfy a count.
- Show HN, Product Hunt, DEV or newsletter outreach. Keep the existing Hashnode mention current.
- Bing Webmaster Tools verification/recrawl evidence in this repository.
- A current short GIF.

## Update procedure

When a status changes:

1. Open the public URL in a signed-out or otherwise unauthenticated view.
2. Update the status, exact link, version, and verification date here.
3. Preserve removed/rejected items as history instead of deleting them.
4. Check the final HTTP status, canonical, outbound destinations and `rel` attributes. Record browser-only mentions and mirrors separately from public listings. Do not count pending submissions.
5. Keep community posts distinct and useful; never mass repost, ask for votes, or automate replies.
