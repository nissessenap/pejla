#!/bin/sh
# Downloads the public repos that pejla is compared with Scalafix on, to the folder that is given. The folders called tests
# are left out, as the one in scala3 has code that is wrong on purpose. So are those called test in spark, to save time. Then run
#   PEJLA_REPOS=<folder> go test -run SameAsScalafix ./internal/scala
set -eu
while read -r repo commit; do
	mkdir -p "$1/$repo"
	curl -fsSL "https://codeload.github.com/$repo/tar.gz/$commit" | tar -xz --strip-components 1 -C "$1/$repo" --exclude '*/tests/*' --exclude 'spark-*/src/test/*' --wildcards '*.scala'
done <<EOF
softwaremill/bootzooka ab5af7503c8b95f6c9c8540944bc4d0eb81afb97
gitbucket/gitbucket 3413a51a9f64649aebc2e06a26bd1e8ed7dc7e9f
typelevel/cats f5b36d257b2e863b144a755ac11332ba394bc1d2
lichess-org/lila 04c1b027cd1e7bd9b38f0c098d0cc099fa07648a
apache/spark 2981f97b3447ed6b5ffefdeb02b92361d7057dad
scala/scala3 a1da1d44b94b4d89dc531ae40f57a27ff43c6f03
EOF
