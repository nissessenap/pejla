#!/bin/bash
# Lists the known vulnerabilities in code that pejla calls, also in Go itself, one per line. Prints nothing if there are none.
# With a git ref, only those that the ref doesn't have. The exit code is only for errors. Needs jq.
#
#	scripts/vulnerabilities.sh [ref]
#
# GOVULNDB can name a copy of the database, such as file:///tmp/copy.
set -euo pipefail
cd "$(dirname "$0")/.."

list() { # <folder>
	local go
	go=$(cd "$1" && go mod edit -json | jq -er '.Toolchain // "go\(.Go)"') # the Go that CI and releases use, also if yours is newer
	# In JSON, govulncheck also has vulnerabilities that no code calls. They have no function, and are left out.
	(cd "$1" && GOTOOLCHAIN=$go go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -db "${GOVULNDB:-https://vuln.go.dev}" -format json ./...) | jq -rs '
		(map(.osv | select(.) | {(.id): .summary}) | add) as $summaries
		| [.[].finding | select(.trace[0].function)]
		| unique_by([.osv, .trace[0].module])[]
		| "- [\(.osv)](https://pkg.go.dev/vuln/\(.osv)) in \(.trace[0].module) \(.trace[0].version), \(
			if .fixed_version then "fixed in \(.fixed_version)" else "no fix yet" end): \($summaries[.osv])"'
}

if [ $# -eq 0 ]; then
	list .
	exit
fi

temp=$(mktemp -d)
trap 'git worktree remove --force "$temp/before" 2>/dev/null || true; rm -rf "$temp"' EXIT
git worktree add --quiet --detach "$temp/before" "$1"
list "$temp/before" > "$temp/old"
list . > "$temp/now"
grep -o '^- \[[^]]*\]' "$temp/old" > "$temp/ids" || true # grep fails when there are none
grep -vFf "$temp/ids" "$temp/now" || true
