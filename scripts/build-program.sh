#!/usr/bin/env bash
# Builds the program that people download, packed with the licences of all code in it.
#
#   scripts/build-program.sh <version> <goos> <goarch> <folder>
#
# It needs a C compiler for that platform: gcc-aarch64-linux-gnu for Linux on ARM and gcc-mingw-w64-x86-64 for Windows, on
# Debian or Ubuntu. For a Mac it must run on a Mac, and Apple's compiler builds for both kinds.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1#v} # as in the tag, but without a v
export GOOS=$2 GOARCH=$3 CGO_ENABLED=1
out=$4

# The names are what `uname -s` and `uname -m` say, so that one command in the guide works everywhere.
static="-linkmode=external -extldflags=-static" # so that it needs no C library
case $GOOS/$GOARCH in
  linux/amd64)   name=Linux_x86_64   link=$static CC=x86_64-linux-gnu-gcc ;;
  linux/arm64)   name=Linux_aarch64  link=$static CC=aarch64-linux-gnu-gcc ;;
  windows/amd64) name=Windows_x86_64 link=$static CC=x86_64-w64-mingw32-gcc ;;
  darwin/amd64)  name=Darwin_x86_64  link='' CC="clang -arch x86_64" ;;
  darwin/arm64)  name=Darwin_arm64   link='' CC="clang -arch arm64" ;;
  *) echo "no program for $GOOS/$GOARCH" >&2; exit 1 ;;
esac
export CC
export MACOSX_DEPLOYMENT_TARGET=13.0 # the oldest that Go supports. Otherwise it is the version of the Mac that builds
export COPYFILE_DISABLE=1            # or tar on a Mac adds files of its own

mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

program=pejla
if [ "$GOOS" = windows ]; then program=pejla.exe; fi
# The tags are for Go's own code to look up addresses and users, as C's can't be put inside the program.
tags=''
if [ "$GOOS" = linux ]; then tags=netgo,osusergo; fi
go build -trimpath -tags="$tags" -o "$work/$program" \
  -ldflags="-s -w $link -X github.com/NissesSenap/pejla/internal/version.release=$version" ./cmd/pejla

cp LICENSE "$work"
licences() {
  echo "pejla contains Go's standard library and the modules below, with these licences."
  printf '\n===== Go =====\n\n'
  cat "$(go env GOROOT)/LICENSE"
  go list -deps -tags="$tags" -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/pejla | sort -u > "$work/modules"
  while read -r module dir; do
    case $dir in "$PWD"/*) continue ;; esac # a part of this repo, so it has pejla's licence
    # Also in folders, as the C code of tree-sitter has parts from others.
    (cd "$dir" && find . -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) ! -name '*.go' | sort) > "$work/files"
    [ -s "$work/files" ] || { echo "$module has no licence" >&2; return 1; }
    while read -r file; do
      printf '\n===== %s: %s =====\n\n' "$module" "${file#./}"
      cat "$dir/$file"
    done < "$work/files"
  done < "$work/modules"
}
licences > "$work/THIRD-PARTY-LICENSES"

archive=$out/pejla_$name
files=("$program" LICENSE THIRD-PARTY-LICENSES)
if [ "$GOOS" = windows ]; then
  rm -f "$archive.zip"
  (cd "$work" && zip -q "$archive.zip" "${files[@]}")
else
  tar -czf "$archive.tar.gz" -C "$work" "${files[@]}"
fi
