package score

import (
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

func in(function string, p format.Problem) format.Problem {
	for i := range p.Places {
		p.Places[i].Function = &function
	}
	return p
}

func TestChanges(t *testing.T) {
	long := in("Run", problem(format.Length, 90, 80, "a.go"))
	longer := in("Run", problem(format.Length, 300, 80, "a.go"))
	longer.Places[0].FirstLine = 50
	renamed := in("Start", problem(format.Length, 90, 80, "a.go"))
	deep := in("Run", problem(format.Nesting, 5, 4, "a.go"))
	unnamed := in("", problem(format.Length, 90, 80, "a.ts"))
	inTest := in("TestRun", problem(format.Length, 90, 80, "a_test.go"))
	copied, turned := problem(format.Copy, 12, 10, "a.go", "b.go"), problem(format.Copy, 12, 10, "b.go", "a.go")
	for name, c := range map[string]struct {
		before, after []format.Problem
		added, gone   int
	}{
		"nothing":                  {},
		"worse, and moved":         {[]format.Problem{long}, []format.Problem{longer}, 0, 0},
		"accepted":                 {[]format.Problem{long}, []format.Problem{accept(in("Run", problem(format.Length, 90, 80, "a.go")))}, 0, 0},
		"another rule":             {[]format.Problem{long}, []format.Problem{long, deep}, 1, 0},
		"fixed":                    {[]format.Problem{long, deep}, []format.Problem{long}, 0, 1},
		"renamed":                  {[]format.Problem{long}, []format.Problem{renamed}, 1, 1},
		"one more without a name":  {[]format.Problem{unnamed}, []format.Problem{unnamed, unnamed, unnamed}, 2, 0},
		"in tests":                 {[]format.Problem{inTest}, []format.Problem{inTest, inTest}, 0, 0},
		"a copy in another order":  {[]format.Problem{copied}, []format.Problem{turned}, 0, 0},
		"a copy in one more place": {[]format.Problem{copied}, []format.Problem{problem(format.Copy, 12, 10, "a.go", "b.go", "c.go")}, 1, 1},
	} {
		if added, gone := Changes(c.before, c.after); added != c.added || gone != c.gone {
			t.Errorf("%s: %d added and %d gone, want %d and %d", name, added, gone, c.added, c.gone)
		}
	}
}
