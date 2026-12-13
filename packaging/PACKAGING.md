# dbterm — Packaging Guide

Publisher: Shreyam Adhikari (shreyam1008@gmail.com)

The release manifest in `cmd/dbterm/releases.txt` is the version source for the
GitHub release, Debian packages, APT publication, and the classic Snap candidate.
Adding a new first line automatically carries that version into the release
workflow and Snap candidate metadata. Standalone package repositories track
their own versions and verified hashes.

---

## Files in this directory

| Path | Purpose |
| --- | --- |
| `homebrew/dbterm.rb` | Homebrew tap formula |
| `aur/PKGBUILD` | AUR `dbterm-bin` package |
| `scoop/dbterm.json` | Scoop bucket manifest |
| `winget/manifests/s/Shreyam1008/dbterm/0.6.4/` | Historical WinGet submission examples |

---

## Package-channel status (checked 6 December 2026)

| Ecosystem | Status |
| --- | --- |
| GitHub Releases | Published |
| APT | Published |
| Go module / pkg.go.dev | Published |
| Homebrew | Published in [`shreyam1008/homebrew-tap`](https://github.com/shreyam1008/homebrew-tap); the tap formula records the current channel version |
| Scoop | Published in [`shreyam1008/scoop-bucket`](https://github.com/shreyam1008/scoop-bucket); the bucket manifest records the current channel version |
| WinGet | [`Shreyam1008.dbterm`](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm) is public at v0.13.0 via [PR #498309](https://github.com/microsoft/winget-pkgs/pull/498309). Update the existing portable package after validating both Windows assets. |
| Microsoft Store | The [US Store listing](https://apps.microsoft.com/detail/9P0RG2ZJ47M8) serves v0.11.1.0. The [v0.13.0.0 x64 MSIX](https://github.com/shreyam1008/dbterm/actions/runs/47616843896) is a build candidate; upload awaits listing access and installed-package acceptance. |
| AUR | Local packaging recipe only; AUR RPC returned no published `dbterm-bin` package |
| Snap Store | Tamor's classic Snap is a GitHub release artifact. No public Snap Store channel. |
| Flatpak | Held for now; dbterm is a terminal-first client with local database drivers and no hosted GUI service |

## Snap candidate

`snap/snapcraft.yaml` builds `dbterm` from the release manifest and attaches
`dbterm_<version>_amd64.snap` to each new GitHub release. Classic confinement is
intentional: dbterm needs the user's local database files, optional database
clients, backup destinations, and local STDIO MCP process. The package does not
claim a hosted API or a remote agent endpoint.

Build and inspect a candidate locally on Ubuntu:

```sh
snapcraft --destructive-mode
snap install --dangerous ./dbterm_0.11.2_amd64.snap
dbterm --version
```

After installation and removal have been tested, run the manual
`Publish verified Snap artifact` workflow. It verifies the GitHub checksum and
uploads the exact artifact to the `candidate` channel using the
`SNAPCRAFT_STORE_CREDENTIALS` secret. Promote to `stable` only after the
maintainer has reviewed the confined terminal and backup behavior.

Flatpak remains a later option. A useful strict-sandbox build would need a
separately designed portal/host-helper boundary for database sockets, backup
paths, and the local MCP STDIO process; publishing a thin wrapper would be
misleading.

---

## Step 0: Prepare release binaries on GitHub

Every packaging system below downloads binaries from GitHub Releases.
Before submitting anywhere, make sure the release tag exists with these artifacts:

```
dbterm-linux-amd64
dbterm-linux-arm64
dbterm-darwin-amd64
dbterm-darwin-arm64
dbterm-windows-amd64.exe
dbterm-windows-arm64.exe
```

Run: `make release` to build all of these into `dist/`.

---

## 1. Homebrew tap (do this first — zero review, instant)

### Create the tap repo

```bash
# On GitHub: create repo named "homebrew-tap"
# Full name: github.com/shreyam1008/homebrew-tap
```

### Add the formula

```bash
git clone https://github.com/shreyam1008/homebrew-tap
cd homebrew-tap
mkdir -p Formula
cp /vsk/PM/dbterm/packaging/homebrew/dbterm.rb Formula/dbterm.rb

# Fill in the real sha256 of the source tarball:
curl -sL https://github.com/shreyam1008/dbterm/archive/refs/tags/v0.8.0.tar.gz | sha256sum
# Paste result into dbterm.rb sha256 field

git add Formula/dbterm.rb
git commit -m "Add dbterm v0.8.0"
git push
```

### Users install with

```bash
brew tap shreyam1008/tap
brew install shreyam1008/tap/dbterm
```

---

## 2. AUR

### Get the binary sha256 values

```bash
curl -sL https://github.com/shreyam1008/dbterm/releases/download/v0.8.0/dbterm-linux-amd64 | sha256sum
curl -sL https://github.com/shreyam1008/dbterm/releases/download/v0.8.0/dbterm-linux-arm64 | sha256sum
```

### Publish

```bash
# 1. Create AUR account at https://aur.archlinux.org
# 2. Add SSH key in AUR account settings
# 3. Clone the empty AUR repo
git clone ssh://aur@aur.archlinux.org/dbterm-bin.git
cd dbterm-bin

# 4. Copy and update PKGBUILD
cp /vsk/PM/dbterm/packaging/aur/{PKGBUILD,.SRCINFO} .

# 5. Test
makepkg -si

# 6. Generate .SRCINFO and push
makepkg --printsrcinfo > .SRCINFO
git add PKGBUILD .SRCINFO
git commit -m "Initial release v0.8.0"
git push
```

---

## 3. Scoop (Windows, developer users)

Use one shared Scoop bucket repo for all your apps: `shreyam1008/scoop-bucket`.

That repo contains one JSON manifest per app:

```text
scoop-bucket/
  bucket/
    dbterm.json
    markpad.json
    gobarrygo.json
```

Users add the bucket once, then install any app from it.

### Create the bucket repo

```bash
# On GitHub: create repo named "scoop-bucket"
# Full name: github.com/shreyam1008/scoop-bucket
```

### Get the binary sha256 values

```powershell
# Windows:
certutil -hashfile dbterm-windows-amd64.exe SHA256
certutil -hashfile dbterm-windows-arm64.exe SHA256
```

```bash
# Linux/macOS:
sha256sum dbterm-windows-amd64.exe
sha256sum dbterm-windows-arm64.exe
```

### Add the manifest

```bash
git clone https://github.com/shreyam1008/scoop-bucket
cd scoop-bucket
mkdir -p bucket
cp /vsk/PM/dbterm/packaging/scoop/dbterm.json bucket/dbterm.json
git add bucket/dbterm.json
git commit -m "Add dbterm v0.8.0"
git push
```

### Users install with

```powershell
scoop bucket add shreyam1008 https://github.com/shreyam1008/scoop-bucket
scoop install dbterm
```

---

## 4. WinGet

### Prerequisites

- The `dbterm-windows-amd64.exe` must be on GitHub Releases at a permanent URL.
- Get sha256:

```powershell
certutil -hashfile dbterm-windows-amd64.exe SHA256
```

### Steps

1. Fork https://github.com/microsoft/winget-pkgs
2. Create the path: `manifests/s/Shreyam1008/dbterm/0.6.4/`
3. Add the three YAML files from `packaging/winget/manifests/s/Shreyam1008/dbterm/0.6.4/`
4. Confirm the installer hashes match the release checksums
5. Validate locally:

```powershell
winget validate manifests/s/Shreyam1008/dbterm/0.6.4/
```

6. Submit PR to winget-pkgs

### After approval, users install with

```powershell
winget install Shreyam1008.dbterm
```

---

## Release checklist

- [x] `go test ./...` passes
- [ ] `make release` builds all platform binaries
- [x] GitHub Release tag created with all binaries attached
- [x] Homebrew formula sha256 updated
- [x] AUR PKGBUILD sha256 updated and .SRCINFO regenerated
- [x] Scoop manifest hash updated
- [x] WinGet installer sha256 updated
- [x] `cmd/dbterm/releases.txt` updated with new version as first entry
