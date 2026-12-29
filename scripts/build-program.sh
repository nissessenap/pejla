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
clib='' # Ubuntu's package with the C library, when that is put inside the program
static="-linkmode=external -extldflags=-static" # so that it needs no C library
case $GOOS/$GOARCH in
  linux/amd64)   name=Linux_x86_64   link=$static CC=x86_64-linux-gnu-gcc clib=libc6-dev ;;
  linux/arm64)   name=Linux_aarch64  link=$static CC=aarch64-linux-gnu-gcc clib=libc6-dev-arm64-cross ;;
  windows/amd64) name=Windows_x86_64 link=$static CC=x86_64-w64-mingw32-gcc clib=mingw-w64-x86-64-dev ;;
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
  echo "pejla contains the code below, with these licences. How to build it from source is in"
  echo "https://github.com/NissesSenap/pejla, in scripts/build-program.sh."
  printf '\n===== Go =====\n\n'
  cat "$(go env GOROOT)/LICENSE"
  if [ -n "$clib" ]; then
    printf '\n===== The C library, from %s in Debian or Ubuntu =====\n\n' "$clib"
    cat "/usr/share/doc/$clib/copyright"
    if [ "$GOOS" = linux ]; then cat /usr/share/common-licenses/LGPL-2.1; fi
  fi
  printf '\n===== The font Sora =====\n\n'
  cat internal/server/pages/fonts/LICENSE
  go list -deps -tags="$tags" -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/pejla | sort -u > "$work/modules"
  while read -r module dir; do
    # Also in folders, as the C code of tree-sitter has parts from others.
    (cd "$dir" && find . -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) ! -name '*.go' | sort) > "$work/files"
    if [ ! -s "$work/files" ]; then
      case $dir in "$PWD"/*) continue ;; esac # a part of this repo, so it has pejla's licence
      echo "$module has no licence" >&2
      return 1
    fi
    while read -r file; do
      printf '\n===== %s: %s =====\n\n' "$module" "${file#./}"
      cat "$dir/$file"
    done < "$work/files"
  done < "$work/modules"
}
licences > "$work/THIRD-PARTY-LICENSES"

# The time of the commit on all files, and no other, so that building it again on the same kind of runner gives the same archive.
export TZ=UTC
time=$(git log -1 --format=%cd --date=format-local:%Y%m%d%H%M.%S)
(cd "$work" && touch -t "$time" "$program" LICENSE THIRD-PARTY-LICENSES)

archive=$out/pejla_$name
files=("$program" LICENSE THIRD-PARTY-LICENSES)
if [ "$GOOS" = windows ]; then
  rm -f "$archive.zip"
  (cd "$work" && zip -qX "$archive.zip" "${files[@]}")
else
  tar -cf - -C "$work" "${files[@]}" | gzip -n > "$archive.tar.gz"
fi
