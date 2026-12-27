#!/usr/bin/env bash
# Runs the rule on this project with Scalafix's own command line, as a user would. Needs cs (coursier).
set -euo pipefail
export LC_ALL=C # for sort
cd "$(dirname "$0")"
version=$(sed -n 's/^val scalafixVersion = "\(.*\)"$/\1/p' ../build.sbt)
out=$(mktemp -d)
trap 'rm -r "$out"' EXIT

status=0
PEJLA_LIST=$out/all cs launch "scalafix:$version" -- --rules "file:$PWD/../src/main/scala/Pejla.scala" \
  --syntactic --scala-version 2.13 . > "$out/shown" || status=$?
cat "$out/shown"

# Without the folder, the severity and the lines of code. Those with + are accepted: only in the list, and not shown.
short() { grep -E '\[[A-Za-z.]+\]' "$1" | sed -E 's/^.*(Sample\.scala:)/\1/; s/ (error|warning): / /' | sort; }
short "$out/shown" > "$out/a"
short "$out/all" > "$out/b"
diff expected.txt <(diff --unchanged-line-format='  %L' --old-line-format='- %L' --new-line-format='+ %L' "$out/a" "$out/b")

# 64 is what Scalafix gives for problems.
if [ "$status" != 64 ]; then echo "Scalafix gave exit code $status, not 64" >&2; exit 1; fi
echo "The rule found what it should."
