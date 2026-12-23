# Parsing Go

Can tree-sitter give the same numbers for Go as established tools? Tested in December 2026 on cobra, caddy, cli,
hugo and prometheus: 31,343 functions, compared with gocyclo v0.6.0 and gocognit v1.3.0.

| | tree-sitter-go v0.25.0 | A maintained fork, v0.25.2 | Go's own parser, `go/ast` |
|---|---|---|---|
| Valid files rejected | 16, all in cli | 0 | 0 |
| Complexity equal | 100% on the other four | 100% | 100%; cognitive sometimes 1 lower, as recursion was left out |
| Time, five repos | - | 3.8 s | 0.3 s |
| Needs a C compiler | Yes | Yes | No |

- The official grammar lacks `new(expr)` (Go 1.26) and generic methods (Go 1.27). Its last commit is from September
  2025 ([#195](https://github.com/tree-sitter/tree-sitter-go/issues/195)).
- The fork still rejects some valid Go elsewhere, and accepts some code that Go rejects.
- Tools built on tree-sitter can have the same gaps, such as repowise and qlty.
- `go/ast` comes with Go, so it follows new syntax. It is a library and not a linter.
