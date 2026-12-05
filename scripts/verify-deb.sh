#!/usr/bin/env bash

set -euo pipefail

version="${1:?usage: verify-deb.sh <version> <commit> [dist_dir]}"
commit="${2:?expected build commit is required}"
dist="${3:-dist}"
name="${BIN_NAME:-dbterm}"
staging="$(mktemp -d "$dist/.verify-deb.XXXXXX")"
trap 'rm -rf -- "$staging"' EXIT

fail() {
  printf 'Package verification failed: %s\n' "$*" >&2
  exit 1
}

for arch in amd64 arm64; do
  package="$dist/${name}_${version}_${arch}.deb"
  [[ "$(dpkg-deb -f "$package" Package)" == "$name" ]] || fail "$package has the wrong package name"
  [[ "$(dpkg-deb -f "$package" Version)" == "$version" ]] || fail "$package has the wrong version"
  [[ "$(dpkg-deb -f "$package" Architecture)" == "$arch" ]] || fail "$package has the wrong architecture"

  dpkg-deb -x "$package" "$staging/$arch"
  binary="$staging/$arch/usr/bin/$name"
  [[ -x "$binary" ]] || fail "$package did not install an executable"
  cmp -s "$binary" "$dist/$name-linux-$arch" || fail "$package contains a different binary from the release download"

  if [[ "$(uname -s)" == Linux && "$(dpkg --print-architecture)" == "$arch" ]]; then
    info="$("$binary" --version)"
    first_line="${info%%$'\n'*}"
    [[ "$first_line" == "dbterm v$version" || "$first_line" == "dbterm v$version "* ]] ||
      fail "$package reports unexpected version: $first_line"
    grep -Fxq "Build $commit" <<< "$info" || fail "$package does not report build $commit"
    printf '%s\n' "$info"
  fi
  printf 'Verified %s\n' "$package"
done
