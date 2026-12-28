#!/bin/bash
# Checks the code for TypeScript with the real compilers. The first line of each file says which version it's valid in, and in
# which it isn't. The files in unreadable are the other way around, as pejla only promises the latest version. Needs Node.
set -euo pipefail
cd "$(dirname "$0")/typescript"

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

# compile gives 0 if the code is valid, 1 if it isn't, and 2 if the compiler can't be used.
compile() { # <version> <file>
	local folder=$out/$1 options=(--noEmit --target esnext --module esnext --moduleResolution bundler)
	if [[ ! -d $folder ]]; then npm install --silent --ignore-scripts --prefix "$folder" "typescript@$1" >&2 || return 2; fi
	if [[ $1 != 5.* ]]; then options+=(--ignoreConfig); fi
	"$folder/node_modules/.bin/tsc" "${options[@]}" "$2" >"$out/log" && return 0
	grep -Fq "$(basename "$2")(" "$out/log" && return 1
	cat "$out/log"
	return 2
}

failed=0
for file in *.*ts unreadable/*.ts; do
	if ! [[ $(head -1 "$file") =~ ^//\ Valid\ in\ TypeScript\ ([0-9.]+[0-9]),\ but\ not\ in\ ([0-9.]+[0-9])\.$ ]]; then
		echo "$file: the first line doesn't say which version it's for"
		failed=1
		continue
	fi
	valid=${BASH_REMATCH[1]} invalid=${BASH_REMATCH[2]} status=0
	compile "$valid" "$file" || status=$?
	if [[ $status != 0 ]]; then
		echo "$file: not valid in TypeScript $valid, or the compiler doesn't work"
		cat "$out/log"
		failed=1
		continue
	fi
	compile "$invalid" "$file" || status=$?
	if [[ $status != 1 ]]; then
		echo "$file: valid in TypeScript $invalid too, or the compiler doesn't work"
		failed=1
		continue
	fi
	echo "$file: ok"
done
exit $failed
