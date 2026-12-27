#!/usr/bin/env bash
# Runs the rule on this project with Scalafix's own command line, as a user would. Needs cs (coursier) and jq.
set -euo pipefail
cd "$(dirname "$0")"
version=$(sed -n 's/^val scalafixVersion = "\(.*\)"$/\1/p' ../build.sbt)
out=$(mktemp -d)
trap 'rm -r "$out"' EXIT

status=0
PEJLA_LIST=$out/all cs launch "scalafix:$version" -- --rules file:../src/main/scala/Pejla.scala \
  --syntactic --scala-version 2.13 . > "$out/shown" || status=$?
cat "$out/shown"

# Without the folder, the severity and the lines of code.
grep -E '\[[A-Za-z.]+\]' "$out/shown" | sed -E 's/^.*(Sample\.scala:)/\1/; s/ (error|warning): / /' | LC_ALL=C sort | diff expected.txt -
# Every function, also those that are healthy or have accepted problems.
jq -c '.functions[]' "$out/all" | diff expected.jsonl -
# The two must have the same path, or every problem looks accepted.
grep -qF "$(jq -r .file "$out/all"):5:3: error: [Pejla.arguments]" "$out/shown"

# 64 is what Scalafix gives for problems.
if [ "$status" != 64 ]; then echo "Scalafix gave exit code $status, not 64" >&2; exit 1; fi
echo "The rule found what it should."
