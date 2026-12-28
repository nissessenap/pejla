#!/bin/bash
# Checks the code for Python with Python itself. The first line of each file says which version it's valid in, and in which it
# isn't. Needs uv, which gets the versions.
set -euo pipefail
cd "$(dirname "$0")/python"

# compile gives 0 if the code is valid, 1 if it isn't, and 2 or more if Python can't be used.
compile() { # <version> <file>
	uv run --quiet --no-project --managed-python --python "$1" python -I - "$2" <<-'END'
		import sys
		try:
		    compile(open(sys.argv[1], encoding="utf-8").read(), sys.argv[1], "exec")
		except SyntaxError as e:
		    print(e, file=sys.stderr)
		    sys.exit(1)
		except Exception as e:
		    print(e, file=sys.stderr)
		    sys.exit(2)
	END
}

check() { # <file>
	local first valid invalid status=0
	first=$(head -1 "$1")
	if ! [[ $first =~ ^\#\ Valid\ in\ Python\ (3\.[0-9]+)(,\ but\ not\ in\ (3\.[0-9]+))?\.$ ]]; then
		echo "$1: the first line doesn't say which version it's for"
		return 1
	fi
	valid=${BASH_REMATCH[1]} invalid=${BASH_REMATCH[3]}
	if ! compile "$valid" "$1"; then
		echo "$1: not valid in Python $valid, or Python doesn't work"
		return 1
	fi
	if [[ -n $invalid ]]; then
		compile "$invalid" "$1" 2>/dev/null || status=$?
		if [[ $status != 1 ]]; then
			echo "$1: has nothing that is new since Python $invalid, or Python doesn't work"
			return 1
		fi
	fi
	echo "$1: ok"
}

failed=0
for file in *.py unreadable/*.py; do
	check "$file" || failed=1
done
exit $failed
