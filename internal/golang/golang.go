// Package golang measures Go files with revive, which is built in. Go's own parser finds the functions, the
// comments and the long conditions.
package golang

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/version"
)

// Measure gives all functions and problems in the files. Generated ones are skipped. A file that can't be parsed or
// measured is not in the report, but in broken, with the reason. The repo has changed some of the limits.
func Measure(all []files.File, changed limits.Changed) (report *format.Report, broken map[string]error, err error) {
	report = format.NewReport()
	sources, generated, broken := parseAll(all)
	report.Skipped = append(report.Skipped, generated...)
	if len(sources) == 0 {
		return report, broken, nil
	}
	if report.Linters, err = version.Linter("revive"); err != nil {
		return nil, nil, err
	}
	complete, misfits, err := addRevive(sources)
	if err != nil {
		return nil, nil, err
	}
	maps.Copy(broken, misfits)
	for _, m := range complete {
		functions, err := m.functions()
		if err != nil {
			broken[m.file] = err
			continue
		}
		report.Functions = append(report.Functions, functions...)
		report.Problems = append(report.Problems, m.problems(changed.Over(limits.Go))...)
	}
	return report, broken, nil
}

// Functions gives those in a file, without their values. They are the same as in the report.
func Functions(file files.File) ([]format.Function, error) {
	s, err := parse(file.Name, file.Code)
	if err != nil {
		return nil, err
	}
	var functions []format.Function
	for _, sp := range s.spans {
		if sp.name != "" {
			functions = append(functions, s.function(sp))
		}
	}
	return functions, nil
}

func (s *source) function(sp *span) format.Function {
	return format.Function{
		File: s.file, Name: sp.name, Parameters: sp.parameters,
		FirstLine: sp.firstLine, Column: sp.column, LastLine: sp.lastLine, DocLine: sp.docLine,
	}
}

func parseAll(all []files.File) (sources []*source, generated []format.Skipped, broken map[string]error) {
	broken = map[string]error{}
	for _, file := range all {
		s, err := parse(file.Name, file.Code)
		switch {
		case err != nil:
			broken[file.Name] = err
		case s.generated:
			generated = append(generated, format.Skipped{File: file.Name, Reason: format.Generated})
		default:
			sources = append(sources, s)
		}
	}
	return sources, generated, broken
}

// Excluded is for what the go command ignores too, and vendor.
func Excluded(file string) bool {
	return slices.ContainsFunc(strings.Split(path.Clean(file), "/"), func(part string) bool {
		return slices.Contains([]string{"vendor", "testdata"}, part) || strings.ContainsAny(part[:min(1, len(part))], "._")
	})
}

var errNoValue = errors.New("revive gave no value")

// functions gives every function with its values. revive says nothing about a 0, so that is filled in here.
func (m *measured) functions() ([]format.Function, error) {
	var functions []format.Function
	for _, sp := range m.spans {
		if sp.name == "" {
			continue
		}
		values := map[string]int{format.Nesting: m.value(sp, format.Nesting), format.Conditional: m.value(sp, format.Conditional)}
		if sp.declared {
			for _, rule := range []string{format.Complexity, format.Cognitive, format.Arguments, format.Length} {
				values[rule] = m.value(sp, rule)
			}
			// These two are never 0, or known from the parser, so silence there means that something is wrong.
			if values[format.Complexity] == 0 || values[format.Length] != sp.length {
				return nil, fmt.Errorf("%s:%d %s: %w", m.file, sp.firstLine, sp.name, errNoValue)
			}
		}
		f := m.function(sp)
		f.Values = values
		functions = append(functions, f)
	}
	return functions, nil
}

func (m *measured) problems(chosen []limits.Limit) []format.Problem {
	var problems []format.Problem
	for _, sp := range append([]*span{m.whole}, m.spans...) {
		for _, l := range chosen {
			value := m.value(sp, l.Rule)
			if value < l.Value {
				continue
			}
			place := format.Place{
				File:      m.file,
				FirstLine: sp.firstLine, Column: sp.column, LastLine: sp.lastLine,
				Accepted: m.accepted(m.at(sp, l.Rule, l.Value)),
			}
			if sp.name != "" { // functions without a name are not listed
				place.Function = &sp.name
			}
			if l.Rule == format.Nesting || l.Rule == format.Conditional {
				place.Line = m.worst(sp, l.Rule, l.Value).line
			}
			problems = append(problems, format.Problem{
				Rule: l.Rule, Value: value, Limit: l.Value, Linter: linter(l.Rule), Places: []format.Place{place},
			})
		}
	}
	return problems
}

// worst finds where to look for a nesting or conditional: the highest value that isn't accepted, or else of all.
func (m *measured) worst(sp *span, rule string, limit int) hit {
	from := m.at(sp, rule, limit)
	open := slices.DeleteFunc(slices.Clone(from), func(h hit) bool { return m.accepted([]hit{h}) != nil })
	if len(open) > 0 {
		from = open
	}
	var worst hit
	for _, outer := range from {
		for _, h := range m.all(sp, rule) { // for nesting, the deepest is inside a block at the limit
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
