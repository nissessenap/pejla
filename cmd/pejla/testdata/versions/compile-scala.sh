#!/bin/bash
# Checks the code for Scala with the real compilers. The first line of each file says which version it's valid in, and in
# which it isn't. The versions are exact, as a later 3.9 can get what is new in 3.10. Needs Java and Coursier (cs).
set -euo pipefail
cd "$(dirname "$0")/scala"

# compile gives 0 if the code is valid, 1 if it isn't, and 2 if the compiler can't be used.
compile() { # <version> <file> <folder for the result>
	local module=org.scala-lang:scala3-compiler_3 main=dotty.tools.dotc.Main classpath
	if [[ $1 == 2.* ]]; then module=org.scala-lang:scala-compiler main=scala.tools.nsc.Main; fi
	mkdir "$3"
	classpath=$(cs fetch --classpath "$module:$1") || return 2
	java -cp "$classpath" "$main" -usejavacp -d "$3" "$2" >"$3/log" 2>&1 && return 0
	grep -Eq '^[0-9a-z]+ errors?( found)?$' "$3/log" && return 1
	cat "$3/log"
	return 2
}

check() { # <file> <folder>
	local first valid invalid status=0
	first=$(head -1 "$1")
	if ! [[ $first =~ ^//\ Valid\ in\ Scala\ ([0-9.]+[0-9])(,\ but\ not\ in\ ([0-9.]+[0-9]))?\.$ ]]; then
		echo "$1: the first line doesn't say which version it's for"
		return 1
	fi
	valid=${BASH_REMATCH[1]} invalid=${BASH_REMATCH[3]}
	compile "$valid" "$1" "$2/valid" || status=$?
	if [[ $status != 0 ]]; then
		echo "$1: not valid in Scala $valid, or the compiler doesn't work"
		cat "$2/valid/log"
		return 1
	fi
	if [[ -n $invalid ]]; then
		compile "$invalid" "$1" "$2/invalid" || status=$?
		if [[ $status != 1 ]]; then
			echo "$1: has nothing that is new since Scala $invalid, or the compiler doesn't work"
			return 1
		fi
	fi
	echo "$1: ok"
}

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
pids=() failed=0
for file in *.scala unreadable/*.scala; do
	mkdir -p "$out/$file"
	check "$file" "$out/$file" &
	pids+=($!)
done
for pid in "${pids[@]}"; do
	wait "$pid" || failed=1
done
exit $failed
