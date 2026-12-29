// Package format has the types for docs/format.md. Everything after the linters knows only these.
package format

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Version goes up with every change to the types here, also a new field or rule name.
const Version = 7

const (
	Complexity  = "complexity"
	Cognitive   = "cognitive"
	Nesting     = "nesting"
	Arguments   = "arguments"
	Length      = "length"
	Conditional = "conditional"
	FileLength  = "file-length"
	Copy        = "copy"
	Similar     = "similar"
)

// The reasons in Skipped.
const (
	Generated = "generated"
	Excluded  = "excluded"
	// Broken is for a file that can't be read, or only partly. Unlike the others it is an error, as it can hide problems.
	Broken = "broken"
)

// Document is what pejla report sends to the server. Version covers this too.
type Document struct {
	Commit string    `json:"commit"`
	Time   time.Time `json:"time"` // the commit's committer date
	Report *Report   `json:"report"`
	Churn  []Churn   `json:"churn"`
	People []People  `json:"people,omitempty"`
	// Together is the pairs of files that change together, and first those that do it most.
	Together []Together `json:"together,omitempty"`
}

// These say which pairs are sent, as a large repo has very many that hardly say anything.
const (
	LeastTogether = 3    // commits
	MostTogether  = 1000 // pairs
)

// Together is how many commits touched both files, in the same months as Churn.
type Together struct {
	Files   []string `json:"files"` // two, in the order of their names
	Commits int      `json:"commits"`
}

// Churn is how many commits touched a file, by month, such as 2026-12. Files and months without any are left out.
type Churn struct {
	File    string         `json:"file"`
	Commits map[string]int `json:"commits"`
}

// People is how many commits each person made to a file, by name, in the same months as Churn.
type People struct {
	File    string         `json:"file"`
	Commits map[string]int `json:"commits"`
}

type Report struct {
	Format  int      `json:"format"`
	Linters []Linter `json:"linters"`
	// Limits is what was used, also those that the repo hasn't changed, for each language that it has files in.
	Limits    []Limit    `json:"limits"`
	Functions []Function `json:"functions"`
	Problems  []Problem  `json:"problems"`
	Skipped   []Skipped  `json:"skipped"`
}

// NewReport is empty, but has all its lists, as one that is missing is an error.
func NewReport() *Report {
	return &Report{Format: Version, Linters: []Linter{}, Limits: []Limit{}, Functions: []Function{}, Problems: []Problem{}, Skipped: []Skipped{}}
}

type Linter struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Languages are the names in Limit.
var Languages = []string{Go, Python, Scala, TypeScript}

const (
	Go         = "Go"
	Python     = "Python"
	Scala      = "Scala"
	TypeScript = "TypeScript"
)

// Limit is the first value that is a problem. Default is pejla's own, which differs from Value if the repo has changed it.
type Limit struct {
	Rule string `json:"rule"`
	// Language is empty for a rule that compares places, as those have the same limit in every language.
	Language string `json:"language,omitempty"`
	Value    int    `json:"value"`
	Default  int    `json:"default"`
}

type Function struct {
	File       string         `json:"file"`
	Name       string         `json:"name"`
	Parameters []string       `json:"parameters"`
	FirstLine  int            `json:"first_line"`
	Column     int            `json:"column"`
	LastLine   int            `json:"last_line"`
	Values     map[string]int `json:"values"`
	// Commits is how many touched it, in the same months as Churn. Only pejla report counts them.
	Commits int `json:"commits,omitempty"`

	// DocLine is where the doc comment starts, or FirstLine without one. It is not part of the format.
	DocLine int `json:"-"`
}

type Problem struct {
	Rule   string  `json:"rule"`
	Value  int     `json:"value"`
	Limit  int     `json:"limit"`
	Linter string  `json:"linter"`
	Places []Place `json:"places"`
}

type Place struct {
	File string `json:"file"`
	// Function is nil when the place is not in one, and "" in one without a name.
	Function  *string   `json:"function,omitempty"`
	FirstLine int       `json:"first_line"`
	Column    int       `json:"column"`
	LastLine  int       `json:"last_line"`
	Line      int       `json:"line,omitempty"`
	Accepted  *Accepted `json:"accepted,omitempty"`

	// NearFirst and NearLast are for a copy or a similar function. For a function they start with its doc comment. For a copy they are its lines, together with shorter copies that have most of their
	// lines there and so aren't listed. They are not part of the format.
	NearFirst int `json:"-"`
	NearLast  int `json:"-"`
}

// ComparesPlaces is for the rules about code that is like other code, so that a problem always has several places.
func ComparesPlaces(rule string) bool { return rule == Copy || rule == Similar }

// FunctionName is what to call the function that the place is in, or "" if there is none. One without a name has its column, as
// several can start on the same line.
func (p Place) FunctionName() string {
	switch {
	case p.Function == nil:
		return ""
	case *p.Function == "":
		return fmt.Sprintf("(no name, column %d)", p.Column)
	}
	return *p.Function
}

type Accepted struct {
	Reason  string `json:"reason"`
	General bool   `json:"general"`
}

type Skipped struct {
	File   string `json:"file"`
	Reason string `json:"reason"`

	// Err says why a file is broken, for people. It can have code in it, so it is not part of the format.
	Err error `json:"-"`
}

// Accepted says if all places are, and if any of them has a comment that doesn't name what it accepts.
func (p Problem) Accepted() (accepted, general bool) {
	for _, place := range p.Places {
		if place.Accepted == nil {
			return false, false
		}
		general = general || place.Accepted.General
	}
	return true, general
}

// Complete gives an error if any file is broken, so that a report without all files never passes.
func (r *Report) Complete() error {
	var all []string
	for _, s := range r.Skipped {
		if s.Reason == Broken {
			all = append(all, fmt.Sprint(s.Err))
		}
	}
	if len(all) == 0 {
		return nil
	}
	return errors.New("could not check everything: " + strings.Join(all, "; "))
}
