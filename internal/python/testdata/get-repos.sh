#!/bin/sh
# Downloads the public repos that pejla is compared with Python and ruff on, to the folder that is given. Then run
#   PEJLA_PYTHON_REPOS=<folder> go test -run SameAs ./internal/python
set -eu
while read -r repo commit; do
	mkdir -p "$1/$repo"
	curl -fsSL "https://codeload.github.com/$repo/tar.gz/$commit" | tar -xz --strip-components 1 -C "$1/$repo" --wildcards '*.py'
done <<EOF
django/django 5f877541b4050cec98ed613259ddf1eb9a298765
pandas-dev/pandas 784e1bab7bf51a49de967e02395e9bd6352886be
psf/requests c184a0aa7339f34552864ca8adcd1b9b5191e9ea
pydantic/pydantic 9b7d695f1a77d838387f71b3051546bc5a7b918e
python/cpython 3c3c05ec04b647b404a16fc93ec6ab8bd2e1e2d3
EOF
