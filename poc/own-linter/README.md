# Proof of concept: our own linter (2026-12-28)

Throwaway code, never for `main`. One set of counting rules in `engine.go`, and a small adapter for each language:
Go with Go's own parser, Scala and Python with tree-sitter. Needs a C compiler.

    go build -o lint . && ./lint <repo> .scala > values.json   # or .go or .py

The Python scripts compare with `pejla review --all --json` (revive and our Scalafix rule) and ruff. Their paths under `/tmp` are fixed.
