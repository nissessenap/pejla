#!/bin/bash
# Compares the versions here with those that each language's own project maintains today, and prints the differences.
# Nothing is printed when they are the same. The exit code is only for errors. Needs curl and jq.
set -euo pipefail
cd "$(dirname "$0")"

maintained() { # <language>
	case $1 in
	# Decided: not Scala 2.12, which only gets minimal maintenance.
	scala) from_endoflife scala | grep -vx 2.12 ;;
	# Decided: only the latest TypeScript. endoflife.date doesn't have it.
	typescript) curl -fsS --retry 3 https://registry.npmjs.org/typescript/latest | jq -er '.version | split(".")[:2] | join(".")' ;;
	*) from_endoflife "$1" ;; # an error if it doesn't know the language. Then add where to look here
	esac
}

from_endoflife() {
	curl -fsS --retry 3 "https://endoflife.date/api/v1/products/$1/" | jq -er '.result.releases[] | select(.isMaintained) | .name'
}

for folder in */; do
	language=${folder%/}
	theirs=$(maintained "$language" | sort)
	ours=$(find "$language" -maxdepth 1 -type f -printf '%f\n' | sed 's/\.[^.]*$//' | sort -u) # a version can have files with several suffixes
	comm -13 <(echo "$ours") <(echo "$theirs") | sed "s/.*/- $language & is maintained, but pejla has no test for it./"
	comm -23 <(echo "$ours") <(echo "$theirs") | sed "s/.*/- $language & is no longer maintained, but pejla still has a test for it./"
done
