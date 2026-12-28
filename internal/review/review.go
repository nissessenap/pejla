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
)

// All measures every Go and Scala file on disk in the repo that dir is in. Files that are broken don't stop it, but are in
// Skipped, so the caller must look there before it says that all is well.
func All(ctx context.Context, dir string) (*format.Report, error) {
	root, names, err := git.Files(ctx, dir, suffixes()...)
	if err != nil {
		return nil, err
	}
	read, skipped, err := readFiles(root, names)
	if err != nil {
		return nil, err
	}
	return whole(ctx, read, skipped)
}

// whole measures all files in a repo. It is an error if there is nothing to measure, as that would look healthy.
func whole(ctx context.Context, read []files.File, skipped []format.Skipped) (*format.Report, error) {
	all := len(read) + len(skipped)
	if all == 0 {
		return nil, errors.New("found no Go or Scala files, and pejla checks nothing else yet")
	}
	report, err := measure(ctx, read, skipped)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(report.Skipped, isBroken) && len(report.Skipped) == all {
		return nil, errors.New("all files are generated or excluded, so nothing was checked")
	}
	addCopies(report, read)
	return report, nil
}

// Run compares the repo that dir is in with the commit where HEAD left base. The report has the functions
// that the change touched and their problems, problems outside functions in the files it touched, and copied code if it
// touched one of the places. Broken files are as in All.
func Run(ctx context.Context, dir, base string) (*format.Report, error) {
	root, changes, err := git.Changes(ctx, dir, base, suffixes()...)
	if err != nil {
		return nil, err
	}
	read, skipped, err := readFiles(root, slices.Sorted(maps.Keys(changes)))
	if err != nil {
		return nil, err
	}
	report, err := measure(ctx, read, skipped)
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
	was, err := measureOld(ctx, old)
	if err != nil {
		return nil, err
	}
	was.touchNoLongerAccepted(open, signatures(report), touched)
	keep(report, touched)
	if err := addTouchedCopies(ctx, report, dir, changes); err != nil {
		return nil, err
	}
	return report, nil
}

// keep leaves out the functions that were not touched, and their problems.
func keep(report *format.Report, touched map[place]bool) {
	report.Functions = slices.DeleteFunc(report.Functions, func(f format.Function) bool { return !touched[placeOf(f)] })
	report.Problems = slices.DeleteFunc(report.Problems, func(p format.Problem) bool {
		return !slices.ContainsFunc(p.Places, func(p format.Place) bool {
			return p.Function == "" || touched[placeAt(p)]
		})
	})
}

// measure gives a report where a file that can't be parsed or measured is listed as broken. skipped are those that were not read.
func measure(ctx context.Context, read []files.File, skipped []format.Skipped) (*format.Report, error) {
	report, broken, err := measureFiles(ctx, read)
	if err != nil {
		return nil, err
	}
	report.Skipped = append(report.Skipped, skipped...)
	addBroken(report, broken)
	return report, nil
}

// addBroken also puts all skipped files in order.
func addBroken(report *format.Report, broken map[string]error) {
	for file, err := range broken {
		report.Skipped = append(report.Skipped, format.Skipped{File: file, Reason: format.Broken, Err: err})
	}
	slices.SortFunc(report.Skipped, func(a, b format.Skipped) int { return strings.Compare(a.File, b.File) })
}

func isBroken(s format.Skipped) bool { return s.Reason == format.Broken }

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

// earlier is what someone had accepted before the change.
type earlier struct {
	accepted map[problem]bool
	unknown  map[string]bool // files that could not be measured, or were generated
}

// touchNoLongerAccepted adds functions with a problem that was accepted before the change and isn't now, though no
// line in them changed. The comment that did it can be anywhere: above package, or a //revive:disable further up.
func (was earlier) touchNoLongerAccepted(open map[string][]format.Problem, now map[place]string, touched map[place]bool) {
	for file, problems := range open {
		for _, p := range problems {
			at := placeAt(p.Places[0])
			if was.unknown[file] || was.accepted[problem{file, now[at], p.Rule}] { // when unknown, show too much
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
		if languageOf(name).canHide(codes[i]) {
			old = append(old, files.File{Name: name, Code: codes[i]})
		}
	}
	return old, nil
}

// measureOld takes all the old versions at once, as a linter can take seconds to start. A file that can't be
// read only makes the review show too much. If the linter itself fails, that is an error.
func measureOld(ctx context.Context, old []files.File) (earlier, error) {
	was := earlier{accepted: map[problem]bool{}, unknown: map[string]bool{}}
	report, broken, err := measureFiles(ctx, old)
	if err != nil {
		return was, err
	}
	for file := range broken {
		was.unknown[file] = true
	}
	for _, s := range report.Skipped {
		was.unknown[s.File] = true
	}
	functions := signatures(report)
	for _, p := range report.Problems {
		if is, _ := p.Accepted(); is {
			at := p.Places[0]
			was.accepted[problem{at.File, functions[placeAt(at)], p.Rule}] = true
		}
	}
	return was, nil
}
