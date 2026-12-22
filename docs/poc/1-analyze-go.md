# PoC 1: `pejla analyze` for Go

**Question:** can tree-sitter give per-function numbers for Go that match the established tools?

## Build

`pejla analyze <path>`, JSON output, one entry per function: file, start and end line,
name, receiver, parameters, cyclomatic and cognitive complexity, max nesting,
argument count, length.

Not included: score, thresholds, duplication, git history, config file.

## Check against

- [gocyclo](https://github.com/fzipp/gocyclo) v0.6.0: `gocyclo .`
- [gocognit](https://github.com/uudashr/gocognit) v1.3.0: `gocognit -over -1 .`
  (without the flag it hides functions with complexity 0)

With these flags both tools list the same number of functions on cobra (595) and caddy (3,903).
Same file selection as gocyclo: skip `vendor`, `testdata`, and directories starting with `.` or `_`.

| Repo | Commit | Functions (gocyclo) |
|---|---|---|
| spf13/cobra (QUICK) | `7e347144575b042e329f09a3d14110197f6d293a` | 595 |
| caddyserver/caddy | `5e8b49ad6fd12e6509f48b92b66b8c1416917f09` | 3,903 |
| cli/cli | `6fa5b58fbc9b54cb7fd57e63ad6315864467598b` | 7,061 |
| gohugoio/hugo | `798256f292c0dee04dabb1c6e4aec33802dfdaed` | 8,875 |
| prometheus/prometheus | `032e10b20723050d460ef9c273c4321e5af207b5` | 10,909 |

## Pass

- Same set of functions as gocyclo: none missing, none extra.
- Cyclomatic: at least 99% equal per repo.
- Cognitive: at least 99% equal per repo.
- Every mismatch is listed with a cause. "Unknown" is a fail. Recursion is a known cause:
  gocognit itself may under-count it without `-exact-recursion`.
- Nesting, arguments and length: handwritten test files pass. The two tools don't report these.
- No crashes. A file with a syntax error gives an error naming the file and a non-zero exit.
- All five repos analyzed in under 60 s in total.

## Kill

Below 95% on cyclomatic after the causes are understood, or tree-sitter reports errors on
valid Go files. Then compare with `go/ast` for Go before going on.

## You judge

Nothing.

## ADR

Analyzer approach and Go counting rules.
