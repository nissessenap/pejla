package main

import (
	"strings"
	"testing"
)

const pythonFile = "sample.py"

func pythonApp(t *testing.T) {
	t.Helper()
	code := sample(t, "sample.py")
	inRepo(t)
	write(t, pythonFile, code)
	git(t, "add", ".")
	git(t, "commit", "-qm", "sample app")
	git(t, "checkout", "-qb", "work")
}

func TestPythonAll(t *testing.T) {
	pythonApp(t)
	exit, stdout, stderr := execute(t, "review", "--all", "--accepted")
	if exit != exitOK {
		t.Fatalf("exit %d: %s", exit, stderr)
	}
	got, rest, _ := strings.Cut(stdout, "\n\n")
	_, got, _ = strings.Cut(got, pythonFile) // the Go problems are first
	want := `:7 Sample.many_arguments
  arguments 5, should be below 5
FILE:10 Sample.deep
  nesting 4, should be below 4, see line 14
FILE:20 complex
  complexity 9, should be below 9
FILE:42 long_condition
  conditional 3, should be below 3, see line 43
FILE:47 accepted
  arguments 5, should be below 5, accepted: "the callers need all of them"
  conditional 3, should be below 3, see line 48
FILE:51 accepted_for_ruff
  arguments 5, should be below 5`
	if want = strings.ReplaceAll(want, "FILE", pythonFile); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	checkOutput(t, rest, "Functions: 11.", "tree-sitter-python 0.")
	if strings.Contains(rest, "Not checked yet") {
		t.Error("the length of Python files is checked")
	}
}

// Only what the change touched, together with the other languages.
func TestPythonChange(t *testing.T) {
	pythonApp(t)
	reviewed(t, exitOK, "Functions touched: 0.")

	change(t, pythonFile, "return a + b + c + d + e\n\n    async", "return a + b + c + d - e\n\n    async")
	change(t, pythonFile, "json.dumps(a or b)", "json.dumps(b or a)")
	reviewed(t, exitProblems, pythonFile+":7 Sample.many_arguments\n  arguments 5, should be below 5\n\nProblems: 1. Functions touched: 2.\n")

	write(t, "a.go", changed)
	write(t, "A.scala", "object A { def f(a: Int, b: Int, c: Int, d: Int, e: Int) = 1 }\n")
	reviewed(t, exitProblems, "a.go:", pythonFile+":7 Sample.many_arguments", "A.scala:1 A.f", "Problems: 3.")
}

// A decorator and a comment above belong to the function.
func TestPythonAboveTheFunction(t *testing.T) {
	pythonApp(t)
	change(t, pythonFile, "def long_condition", "@cache\ndef long_condition")
	reviewed(t, exitProblems, "Problems: 1. Functions touched: 1.")
	change(t, pythonFile, "# pejla:accept arguments; the callers need all of them\n", "")
	reviewed(t, exitProblems, "Problems: 3. Functions touched: 2.")
}

// The limit is another one than in Go.
func TestPythonFileLength(t *testing.T) {
	pythonApp(t)
	write(t, "long.py", strings.Repeat("\n", 599))
	reviewed(t, exitOK, "Problems: 0.")
	write(t, "long.py", strings.Repeat("\n", 600))
	reviewed(t, exitProblems, "long.py", "file-length 600, should be below 600", "Problems: 1.")
	write(t, "long.py", "# pejla:accept file-length; a table\na = 1\n"+strings.Repeat("\n", 600))
	reviewed(t, exitOK, "Accepted problems not shown: 1.")
}

func TestPythonBrokenFile(t *testing.T) {
	pythonApp(t)
	change(t, pythonFile, "a + b + c + d + e\n\n    async", "a + b + c + d - e\n\n    async")
	for name, code := range map[string]string{
		"indentation": "def f(a):\n    if a:\n    return a\n",
		"Python 2":    "def f(a):\n    print 'a'\n",
		"string":      "a = '''\n",
	} {
		for _, args := range []string{"review --base main", "review --all"} {
			t.Run(name+args, func(t *testing.T) {
				write(t, "b.py", code)
				exit, stdout, stderr := execute(t, strings.Fields(args)...)
				if exit != exitError {
					t.Errorf("exit %d", exit)
				}
				checkOutput(t, stderr, "b.py:")
				checkOutput(t, stdout, pythonFile+":7 Sample.many_arguments\n  arguments 5", "because of an error: b.py\n")
			})
		}
	}
}

func TestPythonCopies(t *testing.T) {
	pythonApp(t)
	code := func(name, extra string) string {
		return "class " + name + ":\n" + extra + `    def total(self, prices, member):
        result = 0
        # each
        for price in prices:
            result += price
        if member:
            result -= result / 10
        limit = {"low": 100, "high": 1000, "none": 0, "all": 10000}
        fee = 49 if result < limit["low"] else 0
        print(f"total {result + fee}", limit["none"])
        self.save(result, fee, limit["high"], limit["all"])
        return result + fee
`
	}
	write(t, "a.py", code("A", ""))
	git(t, "add", ".")
	git(t, "commit", "-qm", "one")
	git(t, "branch", "-f", "main")

	write(t, "b.py", code("B", ""))
	reviewed(t, exitProblems, "b.py:2-13\na.py:2-13\n  copy 12, should be below 10\n\nProblems: 1.")

	const accept = "    # pejla:accept copy; twins\n"
	write(t, "a.py", code("A", accept))
	write(t, "b.py", code("B", accept))
	reviewed(t, exitOK, "Accepted problems not shown: 1.")
}
