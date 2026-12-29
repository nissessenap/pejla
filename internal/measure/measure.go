// Package measure makes a report for the languages where pejla counts itself. What it does is the same for all of them.
package measure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// Language is what differs between them.
type Language struct {
	// Parser is the name of the module that reads the code. Its version decides what we can read.
	Parser string
	// Version is only for a parser where that of the module says nothing to people.
	Version string
	Limits  []limits.Limit
	Copies  copies.Language
	// Read gives an error if any part of the code can't be read, as what is counted would then be wrong.
	Read func(file files.File) (*File, error)
	// Continues says if a line that starts with the token, and has the same indentation as the start of a definition, can be a part of
	// it. The last line with code before it is lineBefore.
	Continues func(token copies.Piece, lineBefore int) bool
	// Generated is left out if the language has no text that says so.
	Generated func(code []byte) bool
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
	measured, err := l.measureAll(ctx, all)
	if err != nil {
		return nil, nil, err
	}
	for i, m := range measured {
		switch name := all[i].Name; {
		case m.err != nil:
			broken[name] = fmt.Errorf("%s: %w", name, m.err)
		case m.generated:
			report.Skipped = append(report.Skipped, format.Skipped{File: name, Reason: format.Generated})
		default:
			report.Functions = append(report.Functions, m.functions...)
			report.Problems = append(report.Problems, m.problems...)
		}
	}
	return report, broken, nil
}

func (l Language) version() ([]format.Linter, error) {
	if l.Version != "" {
		return []format.Linter{{Name: l.Parser, Version: l.Version}}, nil
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if path.Base(dep.Path) == l.Parser {
				return []format.Linter{{Name: l.Parser, Version: strings.TrimPrefix(dep.Version, "v")}}, nil
			}
		}
	}
	return nil, errors.New("pejla was built without the version of " + l.Parser)
}

// result is what one file gave.
type result struct {
	functions []format.Function
	problems  []format.Problem
	generated bool
	err       error
}

// measureAll takes several files at the same time, as they don't depend on each other and most of the time goes to reading them.
func (l Language) measureAll(ctx context.Context, all []files.File) ([]result, error) {
	measured := make([]result, len(all))
	work, ctx := errgroup.WithContext(ctx)
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i, f := range all {
		work.Go(func() error {
			if ctx.Err() == nil {
				measured[i] = l.measureFile(f)
			}
			return ctx.Err()
		})
	}
	return measured, work.Wait()
}

func (l Language) measureFile(file files.File) (m result) {
	if l.Generated != nil && l.Generated(file.Code) {
		return result{generated: true}
	}
	m.functions, m.problems, m.err = l.count(file)
	return m
}

func (l Language) count(file files.File) ([]format.Function, []format.Problem, error) {
	if hasOldNewline.Match(file.Code) {
		return nil, nil, errors.New("a carriage return without a newline after it, so its lines can't be compared with those in git")
	}
	read, err := l.Read(file)
	if err != nil {
		return nil, nil, err
	}
	accepted, err := l.acceptedIn(file)
	if err != nil {
		return nil, nil, err
	}

	var functions []format.Function
	problems := l.tooLong(file, accepted)
	for _, f := range read.Functions {
		f.File, f.DocLine = file.Name, read.docLine(f.DocLine)
		functions = append(functions, f.Function)
		for _, limit := range l.Limits {
			if f.Values[limit.Rule] < limit.Value { // none for the length of the file
				continue
			}
			problems = append(problems, format.Problem{
				Rule: limit.Rule, Value: f.Values[limit.Rule], Limit: limit.Value, Linter: "pejla",
				Places: []format.Place{{
					File: file.Name, Function: &f.Name,
					FirstLine: f.FirstLine, Column: f.Column, LastLine: f.LastLine, Line: f.Lines[limit.Rule],
					Accepted: acceptedBy(accepted, limit.Rule, f.FirstLine),
				}},
			})
		}
	}
	return functions, problems, nil
}

// tooLong gives the problem with the length of the file, if it has one. All lines count, as in Go.
func (l Language) tooLong(file files.File, accepted []acceptedLines) []format.Problem {
	i := slices.IndexFunc(l.Limits, func(limit limits.Limit) bool { return limit.Rule == format.FileLength })
	lines := bytes.Count(file.Code, []byte("\n"))
	if !bytes.HasSuffix(file.Code, []byte("\n")) {
		lines++
	}
	if i < 0 || lines < l.Limits[i].Value {
		return nil
	}
	place := format.Place{File: file.Name, FirstLine: 1, Column: 1, LastLine: lines}
	for _, a := range accepted {
		if a.aboveAll && slices.Contains(a.Rules, format.FileLength) {
			place.Accepted = &format.Accepted{Reason: a.Reason}
		}
	}
	return []format.Problem{{Rule: format.FileLength, Value: lines, Limit: l.Limits[i].Value, Linter: "pejla", Places: []format.Place{place}}}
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
