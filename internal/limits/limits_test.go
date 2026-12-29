package limits

import (
	"slices"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// Two levels on top of the defaults: each one only has what it changes.
func TestOver(t *testing.T) {
	defaults := []Limit{{format.Complexity, 9}, {format.Nesting, 4}, {format.Length, 80}}
	org, repo := Changed{format.Complexity: 12, format.Nesting: 5}, Changed{format.Nesting: 3, format.FileLength: 500}
	want := []Limit{{format.Complexity, 12}, {format.Nesting, 3}, {format.Length, 80}}
	if got := repo.Over(org.Over(defaults)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := Changed(nil).Over(defaults); !slices.Equal(got, defaults) || defaults[0].Value != 9 {
		t.Errorf("got %v from %v", got, defaults)
	}
}

func TestFrom(t *testing.T) {
	defaults := []Limit{{format.Complexity, 9}, {format.Nesting, 4}, {format.Length, 80}}
	changed := Changed{format.Length: 100, format.Nesting: 4, format.FileLength: 500} // one is the same, and one isn't measured
	want := []format.Limit{{Rule: format.Length, Language: "Go", Value: 100, Default: 80}}
	if got := changed.From(defaults, "Go"); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := Changed(nil).From(defaults, "Go"); len(got) != 0 {
		t.Errorf("nothing is changed, but got %v", got)
	}
}

func TestRules(t *testing.T) {
	want := []string{format.Complexity, format.Nesting, format.Arguments, format.Length, format.Conditional, format.FileLength, format.Copy, format.Similar}
	if got := Rules(); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
