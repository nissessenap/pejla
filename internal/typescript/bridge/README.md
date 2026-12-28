# The bridge to TypeScript's own parser

pejla reads TypeScript with the parser in [microsoft/TypeScript](https://github.com/microsoft/TypeScript/tree/main/tsc), which is written in Go since TypeScript 7. It is a normal dependency, and nothing is copied.

**Why it's a module of its own:** Microsoft keeps the parser in a folder called `internal`. Go only lets a module import that if its name starts with `github.com/microsoft/TypeScript/tsc/`, so this one does. It only gives other names to what pejla uses. The `replace` in pejla's `go.mod` says that it is here.

**What that costs:**

- `go install github.com/NissesSenap/pejla/cmd/pejla@...` doesn't work, as Go refuses that for a module with a `replace`. `go build` in a clone does.
- The first build downloads 65 MB, which takes 430 MB on disk, as the module has all of TypeScript's tests too.

Microsoft [says](https://github.com/microsoft/typescript-go/discussions/481) that they are going to make a public API in Go. This folder can go away then.

## Update it

Only to a release. Take the commit of its tag, as Microsoft has no tags that Go can use here:

```sh
commit=$(git ls-remote https://github.com/microsoft/TypeScript refs/tags/v7.1.2 | cut -f1)
curl -fsSL "https://raw.githubusercontent.com/microsoft/TypeScript/$commit/NOTICE.txt" -o internal/typescript/bridge/NOTICE.txt
(cd internal/typescript/bridge && go get "github.com/microsoft/TypeScript/tsc@$commit" && go mod tidy)
go mod tidy
go test ./...
```

Dependabot doesn't update it, as there are no such tags. The [weekly job](../../../.github/workflows/language-versions.yml) tells when there is a new version such as 7.2, but not about 7.1.3. Microsoft can change the code in any version, as it isn't meant for others.

## Licence

Microsoft's code is Apache-2.0, the same as pejla. `NOTICE.txt` is theirs, about the code in it from others. It's here as it isn't in their module, and must follow with every program that we hand out.
