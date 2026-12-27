// Package review lists the problems in what a change touched, or in a whole repo.
package review

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/golang"
)

// All measures every Go file on disk in the repo that dir is in.
func All(ctx context.Context, dir string) (*format.Report, error) {
	rootDir, files, err := git.Files(ctx, dir, ".go")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("found no Go files, and pejla checks nothing else yet")
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	report, err := golang.Measure(root, files)
	if err == nil && len(report.Skipped) == len(files) {
		return nil, errors.New("all Go files are generated or excluded, so nothing was checked")
	}
	return report, err
}

// Run compares the repo that dir is in with the commit where HEAD left base. The report has the functions
// that the change touched and their problems, and problems outside functions in the files it touched.
func Run(ctx context.Context, dir, base string) (*format.Report, error) {
	rootDir, changes, err := git.Changes(ctx, dir, base, ".go")
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	report, err := golang.Measure(root, slices.Sorted(maps.Keys(changes)))
	if err != nil {
		return nil, err
	}

	touched := map[place]bool{}
	for _, f := range report.Functions {
		// The doc comment counts, as it belongs to the function.
		touched[placeOf(f)] = changes[f.File].Touches(f.DocLine, f.LastLine)
	}
	open := untouchedProblems(report, touched)
	old, err := oldVersions(ctx, rootDir, changes, slices.Sorted(maps.Keys(open)))
	if err != nil {
		return nil, err
	}
	touchNoLongerAccepted(open, old, touched)
	report.Functions = slices.DeleteFunc(report.Functions, func(f format.Function) bool { return !touched[placeOf(f)] })
	report.Problems = slices.DeleteFunc(report.Problems, func(p format.Problem) bool {
		return !slices.ContainsFunc(p.Places, func(p format.Place) bool {
			return p.Function == "" || touched[placeAt(p)]
		})
	})
	return report, nil
}

// place is what ties a problem to its function.
type place struct {
	file         string
	line, column int
}

func placeOf(f format.Function) place { return place{f.File, f.FirstLine, f.Column} }
func placeAt(p format.Place) place    { return place{p.File, p.FirstLine, p.Column} }

// untouchedProblems gives, for each file, the problems that aren't accepted in functions that didn't change.
func untouchedProblems(report *format.Report, touched map[place]bool) map[string][]format.Problem {
	open := map[string][]format.Problem{}
	for _, p := range report.Problems {
		at := p.Places[0]
		if at.Accepted != nil || touched[placeAt(at)] {
			continue
		}
		if at.Function != "" { // the others are always listed
			open[at.File] = append(open[at.File], p)
		}
	}
	return open
}

func oldVersions(ctx context.Context, root string, changes map[string]git.Change, files []string) (map[string][]byte, error) {
	if len(files) == 0 {
		return nil, nil
	}
	var objects []string
	for _, file := range files {
		objects = append(objects, changes[file].Old)
	}
	codes, err := git.Read(ctx, root, objects)
	if err != nil {
		return nil, err
	}
	old := map[string][]byte{}
	for i, file := range files {
		old[file] = codes[i]
	}
	return old, nil
}

// touchNoLongerAccepted adds functions with a problem that was accepted before the change and isn't now, though no
// line in them changed. The comment that did it can be anywhere: above package, or a //revive:disable further up.
func touchNoLongerAccepted(open map[string][]format.Problem, old map[string][]byte, touched map[place]bool) {
	for file, problems := range open {
		was, err := acceptedIn(file, old[file])
		for _, p := range problems {
			at := p.Places[0]
			if err != nil || was[problem{at.Function, p.Rule}] { // if the old version was broken, show too much
				touched[placeAt(at)] = true
			}
		}
	}
}

// problem is the same before and after a change. Two functions in a file can share a name, such as init. Then
// both are listed if one was accepted.
type problem struct{ function, rule string }

func acceptedIn(file string, code []byte) (map[problem]bool, error) {
	accepted := map[problem]bool{}
	if !golang.CanAccept(code) {
		return accepted, nil
	}
	report, err := golang.MeasureCode(file, code)
	if err != nil {
		return nil, err
	}
	for _, p := range report.Problems {
		if is, _ := p.Accepted(); is {
			accepted[problem{p.Places[0].Function, p.Rule}] = true
		}
	}
	return accepted, nil
}
