#!/bin/sh
# Downloads the public repos that pejla is compared with ESLint on, to the folder that is given. The last three are old, to see that code
# for older versions of TypeScript still works: 1.8 in vscode, 2.0 in angular and 3.0 in grafana. Then run
#   npm ci --prefix internal/typescript/testdata/eslint
#   PEJLA_REPOS=<folder> go test -run SameAsESLint ./internal/typescript
set -eu
while read -r folder repo commit; do
	mkdir -p "$1/$folder"
	curl -fsSL "https://codeload.github.com/$repo/tar.gz/$commit" | tar -xz --strip-components 1 -C "$1/$folder" --wildcards --wildcards-match-slash '*.*ts*'
done <<EOF
vue vuejs/core 79fb253e7fc416c8d38f2473cec57aa9527a74df
excalidraw excalidraw/excalidraw 65d0ecd9010eb5aaba3e504ca7c5bf851e36489e
trpc trpc/trpc 31f6bb68c80cbb301e30aca005009c4acb59b5e6
nest nestjs/nest cc01faea7adbe6a549707b5d77a9016e97b8fc64
angular angular/angular 70ea353a47673476d46724308220a7db1747e77d
old-vscode microsoft/vscode c1d66b6e47c9da4c768ce7f216da14e7e4ac06ff
old-angular angular/angular ffe5c49c3ebb51d534a339e0d85a0aa7967923dc
old-grafana grafana/grafana 73d2dbaa3e495ff2693ac403ba14b90b277c7aa6
EOF
