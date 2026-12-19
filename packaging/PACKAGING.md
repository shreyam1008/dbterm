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

## Package-channel status (checked 19 December 2026)

| Ecosystem | Status |
| --- | --- |
| GitHub Releases | Published |
| APT | Published |
| Go module / pkg.go.dev | Published |
| Homebrew | Published in [`shreyam1008/homebrew-tap`](https://github.com/shreyam1008/homebrew-tap); the tap formula records the current channel version |
| Scoop | Published in [`shreyam1008/scoop-bucket`](https://github.com/shreyam1008/scoop-bucket); the bucket manifest records the current channel version |
| WinGet | [`Shreyam1008.dbterm` v0.14.0](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm/0.14.0) merged in [PR #505442](https://github.com/microsoft/winget-pkgs/pull/505442) on 16 December. |
| Microsoft Store | The [US Store listing](https://apps.microsoft.com/detail/9P0RG2ZJ47M8) serves v0.11.1.0. The [v0.15.0.0 x64 MSIX](https://github.com/shreyam1008/dbterm/actions/runs/50511129792) is a build candidate; upload awaits listing access and installed-package acceptance. |
| AUR | Local packaging recipe only; AUR RPC returned no published `dbterm-bin` package |
| Snap Store | Sunkoshi's classic Snap is a GitHub release artifact. No public Snap Store channel. |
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
snap install --dangerous --classic ./dbterm_0.15.0_amd64.snap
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

Homebrew builds the tagged source. The other recipes below use release binaries.
Before submitting anywhere, make sure the release tag exists with these artifacts:

```
dbterm-linux-amd64
dbterm-linux-arm64
dbterm-darwin-amd64
dbterm-darwin-arm64
dbterm-windows-amd64.exe
dbterm-windows-arm64.exe
```

Run `make release-core` to build these six binaries into `dist/`.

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
curl -fsSL https://github.com/shreyam1008/dbterm/archive/refs/tags/v0.15.0.tar.gz | sha256sum
# Paste result into dbterm.rb sha256 field

git add Formula/dbterm.rb
git commit -m "Update dbterm to v0.15.0"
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
curl -fsSL https://github.com/shreyam1008/dbterm/releases/download/v0.15.0/dbterm-linux-amd64 | sha256sum
curl -fsSL https://github.com/shreyam1008/dbterm/releases/download/v0.15.0/dbterm-linux-arm64 | sha256sum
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

# 5. Test the installed package. Compare its hash with the corresponding
#    release binary; makepkg's default stripping can change the staged file.
makepkg -si
pacman -Qkk dbterm-bin
sha256sum /usr/bin/dbterm
/usr/bin/dbterm --version

# 6. Generate .SRCINFO and push
makepkg --printsrcinfo > .SRCINFO
git add PKGBUILD .SRCINFO
git commit -m "Package dbterm v0.15.0"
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
git commit -m "Update dbterm to v0.15.0"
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

- Both Windows executables must be on GitHub Releases at permanent URLs.
- Get sha256:

```powershell
certutil -hashfile dbterm-windows-amd64.exe SHA256
certutil -hashfile dbterm-windows-arm64.exe SHA256
```

### Steps

1. Check the [upstream directory](https://github.com/microsoft/winget-pkgs/tree/master/manifests/s/Shreyam1008/dbterm) and open PRs for the intended version before using the fork.
2. Copy the most recent upstream manifest directory to `manifests/s/Shreyam1008/dbterm/<version>/` under the same identifier. The in-repository v0.6.4 example is historical.
3. Update the three YAML files, including the release notes URL and both installer URLs.
4. Match both SHA-256 values to the downloaded executables and release checksums.
5. Validate and test on Windows, substituting the release version:

```powershell
winget validate --manifest manifests/s/Shreyam1008/dbterm/0.15.0/
winget install --manifest manifests/s/Shreyam1008/dbterm/0.15.0/
```

6. Submit PR to winget-pkgs

### After approval, users install with

```powershell
winget install --id Shreyam1008.dbterm --exact --source winget
```

---

## Release checklist

- [x] `go test ./...` passes
- [x] `make release-core` builds all six platform binaries
- [x] GitHub Release tag created with all binaries attached
- [x] Homebrew formula sha256 updated
- [x] Arch x86_64 install and removal verified; both package payloads match the release
- [ ] Test the aarch64 package on native hardware and publish `dbterm-bin` to AUR
- [x] Scoop manifest hash updated
- [ ] Publish the WinGet update after validation and installation on Windows
- [x] `cmd/dbterm/releases.txt` updated with new version as first entry
