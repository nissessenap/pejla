// Package golang measures Go files with revive, which is built in. Go's own parser finds the functions, the
// comments and the long conditions.
package golang

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// limits are the first bad values: a value at the limit is a problem, to stay close to CodeScene, where they
// come from. See docs/reference/counting-rules.md.
// Cognitive complexity is measured but has no limit yet.
var limits = []struct {
	rule  string
	limit int
}{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 80},
	{format.Conditional, 2},
	{format.FileLength, 1000},
}

// Measure reads the files, given as paths from root with /, and gives all their functions and problems.
// Any file that can't be read, parsed or measured is an error.
func Measure(root *os.Root, files []string) (*format.Report, error) {
	sources, skipped, err := readAll(root, files)
	if err != nil {
		return nil, err
	}
	report, err := measureAll(sources)
	if err != nil {
		return nil, err
	}
	report.Skipped = append(report.Skipped, skipped...)
	return report, nil
}

// MeasureCode is Measure for a file that is not on disk, such as an older version.
func MeasureCode(file string, code []byte) (*format.Report, error) {
	s, err := parse(file, code)
	if err != nil {
		return nil, err
	}
	return measureAll([]*source{s})
}

func measureAll(sources []*source) (*format.Report, error) {
	report := &format.Report{
		Format:  format.Version,
		Linters: []format.Linter{}, Functions: []format.Function{}, Problems: []format.Problem{}, Skipped: []format.Skipped{},
	}
	if len(sources) == 0 {
		return report, nil
	}
	var err error

	report.Linters, err = linters()
	if err != nil {
		return nil, err
	}
	if err := measure(sources); err != nil {
		return nil, err
	}
	for _, s := range sources {
		functions, err := s.functions()
		if err != nil {
			return nil, err
		}
		report.Functions = append(report.Functions, functions...)
		report.Problems = append(report.Problems, s.problems()...)
	}
	return report, nil
}

func readAll(root *os.Root, files []string) (sources []*source, skipped []format.Skipped, err error) {
	for _, file := range files {
		s, reason, err := read(root, file)
		switch {
		case err != nil:
			return nil, nil, err
		case reason != "":
			skipped = append(skipped, format.Skipped{File: file, Reason: reason})
		default:
			sources = append(sources, s)
		}
	}
	return sources, skipped, nil
}

// read parses one file, or gives the reason to skip it.
func read(root *os.Root, file string) (*source, string, error) {
	if excluded(file) {
		return nil, format.Excluded, nil
	}
	info, err := root.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", fmt.Errorf("%s was changed but is not on disk. Is this a sparse checkout?", file)
	}
	if err != nil {
		return nil, "", err
	}
	switch info.Mode().Type() {
	case fs.ModeSymlink: // what it points at is measured under its own name, if it's in the repo
		return nil, format.Excluded, nil
	case 0:
		return readCode(root, file)
	}
	return nil, "", fmt.Errorf("%s is not a regular file", file)
}

func readCode(root *os.Root, file string) (*source, string, error) {
	code, err := root.ReadFile(file) // an os.Root doesn't follow links that leave it
	if err != nil {
		return nil, "", err
	}
	s, err := parse(file, code)
	if err != nil {
		return nil, "", err
	}
	if s.generated {
		return nil, format.Generated, nil
	}
	return s, "", nil
}

// excluded is for what the go command ignores too, and vendor.
func excluded(file string) bool {
	return slices.ContainsFunc(strings.Split(path.Clean(file), "/"), func(part string) bool {
		return slices.Contains([]string{"vendor", "testdata"}, part) || strings.ContainsAny(part[:min(1, len(part))], "._")
	})
}

var errNoValue = errors.New("revive gave no value")

// functions gives every function with its values. revive says nothing about a 0, so that is filled in here.
func (s *source) functions() ([]format.Function, error) {
	var functions []format.Function
	for _, sp := range s.spans {
		if sp.name == "" {
			continue
		}
		values := map[string]int{format.Nesting: sp.value(format.Nesting), format.Conditional: sp.value(format.Conditional)}
		if sp.declared {
			for _, rule := range []string{format.Complexity, format.Cognitive, format.Arguments, format.Length} {
				values[rule] = sp.value(rule)
			}
			// These two are never 0, or known from the parser, so silence there means that something is wrong.
			if values[format.Complexity] == 0 || values[format.Length] != sp.length {
				return nil, fmt.Errorf("%s:%d %s: %w", s.file, sp.firstLine, sp.name, errNoValue)
			}
		}
		functions = append(functions, format.Function{
			File: s.file, Name: sp.name, Parameters: sp.parameters,
			FirstLine: sp.firstLine, Column: sp.column, LastLine: sp.lastLine,
			Values: values, DocLine: sp.docLine,
		})
	}
	return functions, nil
}

func (s *source) problems() []format.Problem {
	var problems []format.Problem
	for _, sp := range append([]*span{s.whole}, s.spans...) {
		for _, l := range limits {
			value := sp.value(l.rule)
			if value < l.limit {
				continue
			}
			place := format.Place{
				File: s.file, Function: sp.name,
				FirstLine: sp.firstLine, Column: sp.column, LastLine: sp.lastLine,
				Accepted: s.accepted(sp.at(l.rule, l.limit)),
			}
			if l.rule == format.Nesting || l.rule == format.Conditional {
				place.Line = s.worst(sp, l.rule, l.limit).line
			}
			problems = append(problems, format.Problem{
				Rule: l.rule, Value: value, Limit: l.limit, Linter: linter(l.rule), Places: []format.Place{place},
			})
		}
	}
	return problems
}

// worst finds where to look for a nesting or conditional: the highest value that isn't accepted, or else of all.
func (s *source) worst(sp *span, rule string, limit int) hit {
	from := sp.at(rule, limit)
	open := slices.DeleteFunc(slices.Clone(from), func(h hit) bool { return s.accepted([]hit{h}) != nil })
	if len(open) > 0 {
		from = open
	}
	var worst hit
	for _, outer := range from {
		for _, h := range sp.all(rule) { // for nesting, the deepest is inside a block at the limit
			if h.value > worst.value && h.inside(outer) {
				worst = h
			}
		}
	}
	return worst
}

func (h hit) inside(outer hit) bool { return outer.offset <= h.offset && h.last <= outer.last }

func linter(rule string) string {
	if rule == format.Conditional {
		return "pejla"
	}
	return "revive"
}
