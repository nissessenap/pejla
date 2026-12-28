// Package scala measures Scala files with Scalafix, which the user has installed, and our own rule for it.
package scala

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// dialects are what Scalafix can read the code as. Most Scala 2 code is also valid Scala 3, and means the same there.
// The other way around, code without braces can be read as something else without an error. So Scala 3 is first, and
// Scala 2 is for the files that it can't read. See docs/reference/wrapping-linters.md.
var dialects = []string{"3", "2.13"}

// hasOldNewline finds what is a new line to Scalafix but not to git, so that a change would be in another function.
var hasOldNewline = regexp.MustCompile(`\r(?:[^\n]|$)`)

// Measure gives all functions and problems in the files. A file that can't be parsed or measured
// is not in the report, but in broken, with the reason.
func Measure(ctx context.Context, all []files.File) (report *format.Report, broken map[string]error, err error) {
	report = &format.Report{
		Format:  format.Version,
		Linters: []format.Linter{}, Functions: []format.Function{}, Problems: []format.Problem{}, Skipped: []format.Skipped{},
	}
	if len(all) == 0 {
		return report, nil, nil
	}
	scalafix, err := find(ctx)
	if err != nil {
		return nil, nil, err
	}
	report.Linters = []format.Linter{{Name: "scalafix", Version: scalafix.version}}

	readable := slices.DeleteFunc(slices.Clone(all), func(f files.File) bool { return hasOldNewline.Match(f.Code) })
	results, broken, err := scalafix.runAll(ctx, readable)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range all {
		if hasOldNewline.Match(f.Code) {
			broken[f.Name] = fmt.Errorf("%s: a carriage return without a newline after it, so its lines can't be compared with those in git", f.Name)
		}
		if broken[f.Name] != nil {
			continue
		}
		if err := results[f.Name].addTo(report, f.Name); err != nil {
			broken[f.Name] = fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return report, broken, nil
}

// runAll tries each dialect for the files that the ones before it can't read.
func (s *scalafix) runAll(ctx context.Context, all []files.File) (map[string]*result, map[string]error, error) {
	results, broken := map[string]*result{}, map[string]error{}
	for _, dialect := range dialects {
		if len(all) == 0 {
			break
		}
		found, err := s.run(ctx, dialect, all)
		if err != nil {
			return nil, nil, err
		}
		maps.Copy(results, found)
		var left []files.File
		for _, f := range all {
			reason := found[f.Name].broken
			if reason == "" {
				delete(broken, f.Name)
				continue
			}
			left = append(left, f)
			if before := broken[f.Name]; before != nil {
				broken[f.Name] = fmt.Errorf("%w, and as Scala %s: %s", before, dialect, reason)
			} else {
				broken[f.Name] = fmt.Errorf("%s: can't be read as Scala %s: %s", f.Name, dialect, reason)
			}
		}
		all = left
	}
	return results, broken, nil
}

// addTo adds the functions in one file and their problems, or nothing if there is an error.
func (r *result) addTo(report *format.Report, name string) error {
	var functions []format.Function
	var problems []format.Problem
	for _, f := range r.Functions {
		if f.Values[format.Complexity] == 0 { // it is never 0, so something is wrong
			return fmt.Errorf("the Scala rule gave no values for %s", f.Name)
		}
		functions = append(functions, format.Function{
			File: name, Name: f.Name, Parameters: f.Parameters,
			FirstLine: f.FirstLine, Column: f.Column, LastLine: f.LastLine,
			Values: f.Values, DocLine: f.DocLine,
		})
		for _, l := range limits.Scala {
			if f.Values[l.Rule] < l.Value {
				continue
			}
			place, err := r.place(f, l.Rule)
			if err != nil {
				return err
			}
			place.File = name
			problems = append(problems, format.Problem{
				Rule: l.Rule, Value: f.Values[l.Rule], Limit: l.Value, Linter: "scalafix", Places: []format.Place{place},
			})
		}
	}
	report.Functions = append(report.Functions, functions...)
	report.Problems = append(report.Problems, problems...)
	return nil
}

// place says where the problem is, and if someone accepted it.
func (r *result) place(f function, rule string) (format.Place, error) {
	place := format.Place{Function: f.Name, FirstLine: f.FirstLine, Column: f.Column, LastLine: f.LastLine, Line: f.Lines[rule]}
	if r.shown[shown{f.FirstLine, f.Column, rule}] {
		return place, nil
	}
	place.Accepted = r.accepted(f, rule)
	if place.Accepted == nil {
		return place, fmt.Errorf("line %d: Scalafix didn't report %s %d, and no comment accepts it", f.FirstLine, rule, f.Values[rule])
	}
	return place, nil
}

// CanHide is a fast check for comments and annotations that can accept a problem.
func CanHide(code []byte) bool {
	return slices.ContainsFunc([]string{"scalafix:", "SuppressWarnings", accept.Word}, func(s string) bool { return bytes.Contains(code, []byte(s)) })
}
