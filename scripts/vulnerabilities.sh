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
	# The summary becomes one line, without @ as that could notify someone on GitHub.
	(cd "$1" && GOTOOLCHAIN=$go go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -db "${GOVULNDB:-https://vuln.go.dev}" -format json ./...) | jq -rs '
		(map(.osv | select(.) | {(.id): .summary}) | add) as $summaries
		| [.[].finding | select(.trace[0].function)]
		| unique_by([.osv, .trace[0].module])[]
		| "- [\(.osv)](https://pkg.go.dev/vuln/\(.osv)) in \(.trace[0].module) \(.trace[0].version), \(
			if .fixed_version then "fixed in \(.fixed_version)" else "no fix yet" end): \($summaries[.osv] | gsub("\\s+"; " ") | gsub("@"; "(at)"))"'
}

if [ $# -eq 0 ]; then
	list .
	exit
fi

safe_git() { git -c core.fsmonitor= -c core.hooksPath=/dev/null "$@"; }
temp=$(mktemp -d)
trap 'safe_git worktree remove --force "$temp/before" 2>/dev/null || true; rm -rf "$temp"' EXIT

safe_git worktree add --quiet --detach --end-of-options "$temp/before" "$1"
list . > "$temp/now"
[ -s "$temp/now" ] || exit 0
# If the old code can't be built, everything counts as new. An error would stop the change that repairs it.
list "$temp/before" > "$temp/old" || : > "$temp/old"
sed -E 's/^(- \[[^ ]* in [^ ]* ).*/\1/' "$temp/old" > "$temp/known" # up to the module, as the version can differ
grep -vFf "$temp/known" "$temp/now" || [ $? -eq 1 ] # 1 is when nothing is new
