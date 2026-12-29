package score

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
)

func function(file string, rules ...string) format.Function {
	f := format.Function{File: file, Values: map[string]int{}}
	for _, r := range rules {
		f.Values[r] = 0
	}
	return f
}

func problem(rule string, value, limit int, files ...string) format.Problem {
	p := format.Problem{Rule: rule, Value: value, Limit: limit}
	for _, file := range files {
		p.Places = append(p.Places, format.Place{File: file})
	}
	return p
}

func accept(p format.Problem) format.Problem {
	for i := range p.Places {
		p.Places[i].Accepted = &format.Accepted{Reason: "x"}
	}
	return p
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestHealth(t *testing.T) {
	r := &format.Report{
		Functions: []format.Function{
			function("a.go", format.Complexity, format.Nesting, format.Cognitive), function("a.go"), function("b.go"), function("b.go"),
			function("a_test.go", format.Arguments),
		},
		Problems: []format.Problem{
			problem(format.Complexity, 18, 9, "a.go"),         // costs 1.25
			accept(problem(format.Complexity, 9, 9, "b.go")),  // costs 0.25, also when it's accepted
			problem(format.Length, 800, 80, "a_test.go"),      // a test
			problem(format.Copy, 15, 10, "a_test.go", "b.go"), // costs 0.75
			problem(format.Copy, 100, 10, "a_test.go", "b_test.go"),
		},
	}
	h := Of(r)
	if h.Functions != 4 {
		t.Errorf("%d functions", h.Functions)
	}
	// By hand, with 25 for each 1 that something costs: 1 + 9/(1 + 37.5/10), and 1 + 9/(1 + 56.25/20).
	for rule, want := range map[string]float64{format.Complexity: 2.8947368421052633, format.Copy: 1 + 9/2.875, format.Nesting: 10, format.FileLength: 10} {
		if got, ok := h.Category(rule); !ok || !near(got, want) {
			t.Errorf("%s: %v %v, want %v", rule, got, ok, want)
		}
	}
	for _, rule := range []string{format.Cognitive, format.Arguments, format.Length} {
		if got, ok := h.Category(rule); ok {
			t.Errorf("%s was not measured outside tests, but got %v", rule, got)
		}
	}
	if got, ok := h.Total(); !ok || !near(got, 3.360655737704918) {
		t.Errorf("total: %v %v", got, ok)
	}
	if got := h.Worst(); got != format.Complexity {
		t.Errorf("worst: %s", got)
	}
}

func TestNoScore(t *testing.T) {
	h := Of(&format.Report{Functions: []format.Function{function("a_test.go", format.Complexity)}, Problems: []format.Problem{problem(format.Conditional, 2, 2, "b.go")}})
	if got, ok := h.Total(); ok {
		t.Errorf("a repo without functions has the score %v", got)
	}
	if h := Of(&format.Report{Functions: []format.Function{function("a.scala", format.Complexity)}}); h.Worst() != "" {
		t.Errorf("no problems, but the worst is %s", h.Worst())
	} else if _, ok := h.Category(format.FileLength); ok {
		t.Error("file length is not measured in Scala")
	} else if got, _ := h.Total(); got != 10 {
		t.Errorf("no problems, but %v", got)
	}
	for _, name := range []string{"a.go", "a.py", "a.ts"} {
		h = Of(&format.Report{Functions: []format.Function{function(name, format.Complexity)}})
		if got, ok := h.Category(format.FileLength); !ok || got != 10 {
			t.Errorf("%s is not too long, but %v", name, got)
		}
	}
}

func TestIsTest(t *testing.T) {
	for file, want := range map[string]bool{
		"a.go": false, "a_test.go": true, "src/test/a.go": false, "src/test/scala/A.scala": true, "x/src/test/A.scala": true,
		"src/main/test/A.scala": false, "xsrc/test/A.scala": false, "A_test.scala": false,
		"test_a.py": true, "x/a_test.py": true, "conftest.py": true, "tests/a.py": true, "x/test/y/a.py": true, "a.py": false, "testing/a.py": false, "contest.py": false,
		"latest/a.py": false, "test_a/b.py": false,
	} {
		if got := IsTest(file); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
}

func TestToFix(t *testing.T) {
	document := &format.Document{
		Report: &format.Report{Problems: []format.Problem{
			problem(format.Length, 800, 80, "small.go"),  // costs 9.25 x 2, so more than busy.go
			problem(format.Length, 800, 80, "quiet.go"),  // costs 9.25, and nobody changes it
			problem(format.Complexity, 9, 9, "busy.go"),  // costs 0.25 x 40
			problem(format.Complexity, 18, 9, "some.go"), // costs 1.25 x 3
			problem(format.Complexity, 9, 9, "some.go"),  // and 0.25 x 3
			accept(problem(format.Nesting, 9, 4, "ok.go")),
			problem(format.Nesting, 9, 4, "a_test.go"),
			problem(format.Copy, 10, 10, "a_test.go", "quiet.go", "some.go"), // 0.25 more in some.go
		}},
		Churn: []format.Churn{
			{File: "busy.go", Commits: map[string]int{"2026-01": 30, "2026-12": 10, "2025-12": 1000}},
			{File: "small.go", Commits: map[string]int{"2026-02": 2}},
			{File: "some.go", Commits: map[string]int{"2026-05": 3}},
			{File: "quiet.go", Commits: map[string]int{"2025-12": 9}},
			{File: "a_test.go", Commits: map[string]int{"2026-05": 100}},
		},
	}
	got := ""
	for _, f := range ToFix(document, time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)) {
		got += fmt.Sprintf("%s %v %d %d\n", f.Name, f.Cost, f.Commits, len(f.Problems))
	}
	if want := "small.go 9.25 2 1\nbusy.go 0.25 40 1\nsome.go 1.75 3 3\nquiet.go 9.25 0 1\n"; got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

func TestSince(t *testing.T) {
	for now, want := range map[string]string{"2026-12-31T23:30:00-02:00": "2026-02", "2026-12-01T00:00:00Z": "2026-01", "2028-02-29T12:00:00Z": "2027-03"} {
		at, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := Since(at); got != want {
			t.Errorf("%s: %s, want %s", now, got, want)
		}
	}
}

func TestFiles(t *testing.T) {
	document := &format.Document{
		Report: &format.Report{
			Functions: []format.Function{{File: "a.go", LastLine: 90}, {File: "a.go", LastLine: 20}, {File: "b.go", LastLine: 95}, {File: "a_test.go", LastLine: 5}},
			Problems: []format.Problem{{Value: 9, Limit: 9, Places: []format.Place{{File: "b.go", LastLine: 80}, {File: "b.go", LastLine: 90}, {File: "table.go", LastLine: 700}}},
				{Value: 63, Limit: 36, Places: []format.Place{{File: "a.go", LastLine: 9, Accepted: &format.Accepted{Reason: "x"}}}}},
		},
		Churn: []format.Churn{{File: "table.go", Commits: map[string]int{"2026-12": 2, "2025-12": 50}}},
	}
	got := Files(document, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	with := func(cost float64) float64 { return 1 + 9/(1+cost/4) } // an accepted problem lowers the score too
	if want := []Measured{{"table.go", 700, 2, 1, with(0.25)}, {"b.go", 95, 0, 1, with(0.25)}, {"a.go", 90, 0, 0, with(1)}}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

// The numbers are from docs/reference/hotspots-and-score.md.
func TestOfFile(t *testing.T) {
	problems := func(n, value int) []format.Problem {
		return slices.Repeat([]format.Problem{{Value: value, Limit: 9}}, n)
	}
	for want, of := range map[string][]format.Problem{"10.0": nil, "9.5": problems(1, 9), "8.6": problems(2, 10), "7.9": problems(1, 18), "6.5": problems(10, 9)} {
		if got := fmt.Sprintf("%.1f", OfFile(of)); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
