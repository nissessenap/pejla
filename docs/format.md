# The format

**Planned.** Every linter's output is turned into this. The CLI, the server and the UI know only this format, and not the linters.

It has three parts: which linters ran, every function with its values, and the problems. This is what `pejla report` sends, together with
repo and commit. `pejla review` prints the problems in the functions a change touched.

```json
{
  "format": 1,
  "linters": [{"name": "revive", "version": "1.18.0"}, {"name": "jscpd", "version": "5.4.4"}],
  "functions": [
    {
      "file": "server.go", "name": "(*Server).Start", "first_line": 10, "column": 1, "last_line": 95,
      "values": {"complexity": 23, "cognitive": 31, "nesting": 4, "arguments": 2, "length": 86}
    }
  ],
  "problems": []
}
```

## Problems

**In a function.** `line` is where to look, when the linter says so:

```json
{
  "rule": "nesting", "value": 4, "limit": 4, "linter": "revive",
  "places": [{"file": "server.go", "function": "(*Server).Start", "first_line": 10, "last_line": 95, "line": 61}]
}
```

**Accepted,** with the reason from the comment, or an empty one if there is none:

```json
{
  "rule": "complexity", "value": 23, "limit": 9, "linter": "revive",
  "places": [{"file": "server.go", "function": "(*Server).Start", "first_line": 10, "last_line": 95}],
  "accepted": {"reason": "flat list of cases, easy to read"}
}
```

**In a file.** No function:

```json
{
  "rule": "file-length", "value": 1240, "limit": 1000, "linter": "revive",
  "places": [{"file": "server.go", "first_line": 1, "last_line": 1240}]
}
```

**Copied code.** Two or more places. The value is the number of lines:

```json
{
  "rule": "copy", "value": 19, "limit": 10, "linter": "jscpd",
  "places": [
    {"file": "a.go", "first_line": 3, "last_line": 21},
    {"file": "b.go", "first_line": 40, "last_line": 58}
  ]
}
```

## Rules

- **All functions are listed,** also healthy ones. Hotspots, the score and a later comparison with main need their values.
- **Accepted problems are always included.** The CLI and the UI choose if they are shown.
- **Rule names are ours:** `complexity`, `cognitive`, `nesting`, `arguments`, `length`, `file-length`, `copy`. New ones can be added.
- **A value at the limit is a problem.** So limits are written as the first bad value: arguments 5, not "at most 4".
- **Lines and columns start at 1,** and `last_line` is included. Paths are from the root of the repo, with `/`.
- **`column` tells functions on the same line apart.** `name` is empty for a function without one.
- **No code and no linter messages,** as a message can contain code. The reason for accepting is the only free text. **Decided:** it is sent to the server too,
  so that the UI can show why.
- **A value a linter didn't give is left out,** and never 0.
- **`format` goes up** when something is removed or changes meaning.

## Where it comes from

| | Values | First and last line | Accepted |
|---|---|---|---|
| Go | revive with limit 0. For nesting, one run for each level | Go's parser | Go's parser finds `//nolint` |
| Scala | Our own rule | Our own rule | Our own rule |
| Python | ruff with low limits, complexipy | complexipy | ruff `--ignore-noqa` and complexipy `--no-ignore`, compared with a normal run |
| TypeScript | eslint with limit 0 | `max-lines-per-function` counts every line, so the last line can be worked out | In the output, with the reason |

**How well it's tested,** on 2026-12-23:

- **Go: on real code.** A throwaway script put revive's output for five repos into the function part and the problem fields: 29,664 functions and 6,597 problems. It found six accepted ones, all
  in prometheus, three with a reason. Deep nesting in functions kept in package variables has no function to point to, so those get a place without `function`.
- **TypeScript: on a small file,** also with accepted problems.
- **Python and Scala: only compared with [saved output](reference/linter-output.md).** The Scala rule in our test had all the values, but not accepted problems.
- **Copied code: only compared with saved output** from jscpd and CPD.

## Accepted problems in Go

`//nolint` works as in golangci-lint:

- **Names:** `//nolint` and `//nolint:all` accept everything. `//nolint:gocyclo,funlen` accepts what those linters measure.
- **Place:** on the line above a function it covers the whole function, and above `package` the whole file. At the end of a line it covers that line.
- **Reason:** what comes after a second `//`.

Every golangci-lint linter that measures the same thing counts, whichever one pejla runs:

| Rule | Linters |
|---|---|
| `complexity` | gocyclo, cyclop, revive |
| `cognitive` | gocognit, revive |
| `nesting` | nestif, revive |
| `length` | funlen, revive |
| `arguments`, `file-length` | revive |
| `copy` | dupl |

Names of other linters, such as `errcheck`, are fine but accept nothing here.
