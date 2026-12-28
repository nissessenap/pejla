// Package measure makes a report for the languages where pejla counts itself. What it does is the same for all of them.
package measure

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// Language is what differs between them.
type Language struct {
	// Parser is the name of the module that reads the code. Its version decides what we can read.
	Parser string
	Limits []limits.Limit
	Copies copies.Language
	// Read gives an error if any part of the code can't be read, as what is counted would then be wrong.
	Read func(code []byte) (*File, error)
	// Continues says if a line that starts with the token, and has the same indentation as the start of a definition, can be a part of
	// it. The last line with code before it is lineBefore.
	Continues func(token copies.Piece, lineBefore int) bool
}

// File is what is in one.
type File struct {
	Functions      []Function
	Comments, Code map[int]bool // which lines have any. A line can have both
}

// Function has no File yet. DocLine is where it starts together with annotations and the like, but without the comments above it.
type Function struct {
	format.Function
	Lines map[string]int // for some of the rules, the line to look at
}

// Measure gives all functions and problems in the files. A file that can't be parsed or measured
// is not in the report, but in broken, with the reason.
func (l Language) Measure(ctx context.Context, all []files.File) (report *format.Report, broken map[string]error, err error) {
	report = &format.Report{
		Format:  format.Version,
		Linters: []format.Linter{}, Functions: []format.Function{}, Problems: []format.Problem{}, Skipped: []format.Skipped{},
	}
	broken = map[string]error{}
	if len(all) == 0 {
		return report, broken, nil
	}
	if report.Linters, err = l.version(); err != nil {
		return nil, nil, err
	}
	for _, f := range all {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		functions, problems, err := l.measureFile(f)
		if err != nil {
			broken[f.Name] = fmt.Errorf("%s: %w", f.Name, err)
			continue
		}
		report.Functions = append(report.Functions, functions...)
		report.Problems = append(report.Problems, problems...)
	}
	return report, broken, nil
}

func (l Language) version() ([]format.Linter, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if path.Base(dep.Path) == l.Parser {
				return []format.Linter{{Name: l.Parser, Version: strings.TrimPrefix(dep.Version, "v")}}, nil
			}
		}
	}
	return nil, errors.New("pejla was built without the version of " + l.Parser)
}

func (l Language) measureFile(file files.File) ([]format.Function, []format.Problem, error) {
	if hasOldNewline.Match(file.Code) {
		return nil, nil, errors.New("a carriage return without a newline after it, so its lines can't be compared with those in git")
	}
	read, err := l.Read(file.Code)
	if err != nil {
		return nil, nil, err
	}
	accepted, err := l.acceptedIn(file.Code)
	if err != nil {
		return nil, nil, err
	}

	var functions []format.Function
	var problems []format.Problem
	for _, f := range read.Functions {
		f.File, f.DocLine = file.Name, read.docLine(f.DocLine)
		functions = append(functions, f.Function)
		for _, limit := range l.Limits {
			if f.Values[limit.Rule] < limit.Value {
				continue
			}
			problems = append(problems, format.Problem{
				Rule: limit.Rule, Value: f.Values[limit.Rule], Limit: limit.Value, Linter: "pejla",
				Places: []format.Place{{
					File: file.Name, Function: f.Name,
					FirstLine: f.FirstLine, Column: f.Column, LastLine: f.LastLine, Line: f.Lines[limit.Rule],
					Accepted: acceptedBy(accepted, limit.Rule, f.FirstLine),
				}},
			})
		}
	}
	return functions, problems, nil
}

// hasOldNewline finds what is a new line to the language but not to git, so that a change would be in another function.
var hasOldNewline = regexp.MustCompile(`\r(?:[^\n]|$)`)

// docLine gives the first of the comments right above a line. They belong to the function there.
func (f *File) docLine(line int) int {
	for f.Comments[line-1] && !f.Code[line-1] {
		line--
	}
	return line
}
