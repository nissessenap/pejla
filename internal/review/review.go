// Package review lists the problems in what a change touched, or in a whole repo.
package review

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/golang"
)

// All measures every Go file on disk in the repo that dir is in.
func All(ctx context.Context, dir string) (*format.Report, error) {
	root, names, err := git.Files(ctx, dir, ".go")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("found no Go files, and pejla checks nothing else yet")
	}
	report, err := measure(root, names)
	if err != nil {
		return nil, err
	}
	if len(report.Skipped) == len(names) {
		return nil, errors.New("all Go files are generated or excluded, so nothing was checked")
	}
	found, err := findCopies(root, names)
	if err != nil {
		return nil, err
	}
	report.Problems = append(report.Problems, found.problems...)
	return report, nil
}

// Run compares the repo that dir is in with the commit where HEAD left base. The report has the functions
// that the change touched and their problems, problems outside functions in the files it touched, and copied code if it
// touched one of the places.
func Run(ctx context.Context, dir, base string) (*format.Report, error) {
	root, changes, err := git.Changes(ctx, dir, base, ".go")
	if err != nil {
		return nil, err
	}
	report, err := measure(root, slices.Sorted(maps.Keys(changes)))
	if err != nil {
		return nil, err
	}

	touched := map[place]bool{}
	for _, f := range report.Functions {
		// The doc comment counts, as it belongs to the function.
		touched[placeOf(f)] = changes[f.File].Touches(f.DocLine, f.LastLine)
	}
	open := untouchedProblems(report, touched)
	old, err := oldVersions(ctx, root, changes, slices.Sorted(maps.Keys(open)))
	if err != nil {
		return nil, err
	}
	touchNoLongerAccepted(open, old, signatures(report), touched)
	report.Functions = slices.DeleteFunc(report.Functions, func(f format.Function) bool { return !touched[placeOf(f)] })
	report.Problems = slices.DeleteFunc(report.Problems, func(p format.Problem) bool {
		return !slices.ContainsFunc(p.Places, func(p format.Place) bool {
			return p.Function == "" || touched[placeAt(p)]
		})
	})
	if len(report.Skipped) == len(changes) { // nothing that can be a copy was touched
		return report, nil
	}
	problems, err := touchedCopies(ctx, dir, root, changes)
	if err != nil {
		return nil, err
	}
	report.Problems = append(report.Problems, problems...)
	return report, nil
}

// measure reads the files from disk. Any file that can't be read, parsed or measured is an error.
func measure(root string, names []string) (*format.Report, error) {
	read, skipped, err := readFiles(root, names)
	if err != nil {
		return nil, err
	}
	report, broken, err := golang.Measure(read)
	if err != nil {
		return nil, err
	}
	if len(broken) > 0 {
		var all []string
		for _, name := range slices.Sorted(maps.Keys(broken)) {
			all = append(all, broken[name].Error())
		}
		return nil, errors.New(strings.Join(all, "; "))
	}
	report.Skipped = append(report.Skipped, skipped...)
	slices.SortFunc(report.Skipped, func(a, b format.Skipped) int { return strings.Compare(a.File, b.File) })
	return report, nil
}

// place is what ties a problem to its function.
type place struct {
	file         string
	line, column int
}

func placeOf(f format.Function) place { return place{f.File, f.FirstLine, f.Column} }
func placeAt(p format.Place) place    { return place{p.File, p.FirstLine, p.Column} }

// problem is the same before and after a change. Two functions in a file can be alike, such as init. Then both are
// listed if one was accepted.
type problem struct{ file, function, rule string }

// signatures gives what each function is known by, also in an older version. Scala can have several with one name.
func signatures(report *format.Report) map[place]string {
	all := map[place]string{}
	for _, f := range report.Functions {
		all[placeOf(f)] = fmt.Sprintf("%s%q", f.Name, f.Parameters)
	}
	return all
}

// touchNoLongerAccepted adds functions with a problem that was accepted before the change and isn't now, though no
// line in them changed. The comment that did it can be anywhere: above package, or a //revive:disable further up.
func touchNoLongerAccepted(open map[string][]format.Problem, old []files.File, now map[place]string, touched map[place]bool) {
	accepted, unknown := acceptedIn(old)
	for file, problems := range open {
		for _, p := range problems {
			at := placeAt(p.Places[0])
			if unknown[file] || accepted[problem{file, now[at], p.Rule}] {
				touched[at] = true
			}
		}
	}
}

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

// oldVersions gives the files as they were, if something in them could have hidden a problem.
func oldVersions(ctx context.Context, root string, changes map[string]git.Change, names []string) ([]files.File, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var objects []string
	for _, name := range names {
		objects = append(objects, changes[name].Old)
	}
	codes, err := git.Read(ctx, root, objects)
	if err != nil {
		return nil, err
	}
	var old []files.File
	for i, name := range names {
		if golang.CanHide(codes[i]) {
			old = append(old, files.File{Name: name, Code: codes[i]})
		}
	}
	return old, nil
}

// acceptedIn measures all the old versions at once, as a linter can take seconds to start. For files in unknown it
// can't tell, as they were broken or generated. That is no error, as it only makes the review show too much.
func acceptedIn(old []files.File) (accepted map[problem]bool, unknown map[string]bool) {
	accepted, unknown = map[problem]bool{}, map[string]bool{}
	report, broken, err := golang.Measure(old)
	if err != nil {
		for _, f := range old {
			unknown[f.Name] = true
		}
		return accepted, unknown
	}
	for file := range broken {
		unknown[file] = true
	}
	for _, s := range report.Skipped {
		unknown[s.File] = true
	}
	functions := signatures(report)
	for _, p := range report.Problems {
		if is, _ := p.Accepted(); is {
			at := p.Places[0]
			accepted[problem{at.File, functions[placeAt(at)], p.Rule}] = true
		}
	}
	return accepted, unknown
}
