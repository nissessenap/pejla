// Package scala measures Scala files.
package scala

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	grammar "github.com/tree-sitter/tree-sitter-scala/bindings/go"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/syntax"
)

var language = sitter.NewLanguage(grammar.Language())

// hasOldNewline finds what is a new line to Scala but not to git, so that a change would be in another function.
var hasOldNewline = regexp.MustCompile(`\r(?:[^\n]|$)`)

// Measure gives all functions and problems in the files. A file that can't be parsed or measured
// is not in the report, but in broken, with the reason.
func Measure(ctx context.Context, all []files.File) (report *format.Report, broken map[string]error, err error) {
	report = &format.Report{
		Format:  format.Version,
		Linters: []format.Linter{}, Functions: []format.Function{}, Problems: []format.Problem{}, Skipped: []format.Skipped{},
	}
	broken = map[string]error{}
	if len(all) == 0 {
		return report, broken, nil
	}
	if report.Linters, err = grammarVersion(); err != nil {
		return nil, nil, err
	}
	for _, f := range all {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		functions, problems, err := measureFile(f)
		if err != nil {
			broken[f.Name] = fmt.Errorf("%s: %w", f.Name, err)
			continue
		}
		report.Functions = append(report.Functions, functions...)
		report.Problems = append(report.Problems, problems...)
	}
	return report, broken, nil
}

// Grammar is what reads the code. Its version decides which Scala we can read.
const Grammar = "tree-sitter-scala"

func grammarVersion() ([]format.Linter, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if path.Base(dep.Path) == Grammar {
				return []format.Linter{{Name: Grammar, Version: strings.TrimPrefix(dep.Version, "v")}}, nil
			}
		}
	}
	return nil, errors.New("pejla was built without the version of " + Grammar)
}

func measureFile(file files.File) ([]format.Function, []format.Problem, error) {
	if hasOldNewline.Match(file.Code) {
		return nil, nil, errors.New("a carriage return without a newline after it, so its lines can't be compared with those in git")
	}
	prepared, err := prepare(file.Code)
	if err != nil {
		return nil, nil, err
	}
	root, err := syntax.Parse(language, file.Code, prepared)
	if err != nil {
		return nil, nil, fmt.Errorf("%w. If it compiles, it can be a known gap in docs/languages.md", err)
	}
	accepted, err := acceptedLinesIn(file.Code)
	if err != nil {
		return nil, nil, err
	}
	docLine := docLines(root)

	var functions []format.Function
	var problems []format.Problem
	for _, f := range functionsIn(root) {
		values, lines := f.measure()
		measured := format.Function{
			File: file.Name, Name: f.name(), Parameters: f.parameters(),
			FirstLine: f.start().FirstLine, Column: f.start().Column(), LastLine: f.lastLine(),
			Values: values, DocLine: docLine(f.FirstLine),
		}
		functions = append(functions, measured)
		for _, l := range limits.Scala {
			if values[l.Rule] < l.Value {
				continue
			}
			problems = append(problems, format.Problem{
				Rule: l.Rule, Value: values[l.Rule], Limit: l.Value, Linter: "pejla",
				Places: []format.Place{{
					File: file.Name, Function: measured.Name,
					FirstLine: measured.FirstLine, Column: measured.Column, LastLine: measured.LastLine, Line: lines[l.Rule],
					Accepted: acceptedBy(accepted, l.Rule, measured.FirstLine),
				}},
			})
		}
	}
	return functions, problems, nil
}

// docLines gives what finds the first of the comments right above a line. They belong to the function there.
func docLines(root *syntax.Node) func(line int) int {
	comments, code := map[int]bool{}, map[int]bool{}
	root.CodeLines(code)
	for _, c := range root.Comments {
		for line := c.FirstLine; line <= c.LastLine; line++ {
			comments[line] = true
		}
	}
	return func(line int) int {
		for comments[line-1] && !code[line-1] {
			line--
		}
		return line
	}
}

// acceptedBy gives the reason in the first comment that is for the rule and the definition that the line is in, or nil.
func acceptedBy(all []acceptedLines, rule string, line int) *format.Accepted {
	for _, a := range all {
		if a.first <= line && line <= a.last && slices.Contains(a.Rules, rule) {
			return &format.Accepted{Reason: a.Reason}
		}
	}
	return nil
}

// CanHide is a fast check for comments that can accept a problem.
func CanHide(code []byte) bool { return bytes.Contains(code, []byte(accept.Word)) }
