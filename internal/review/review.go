// Package review lists the problems in what a change touched.
package review

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/golang"
)

// Run compares the repo that dir is in with the commit where HEAD left base. The report has the functions
// that the change touched and their problems, and problems outside functions in the files it touched.
func Run(ctx context.Context, dir, base string) (*format.Report, error) {
	rootDir, changes, err := git.Changes(ctx, dir, base)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	files := slices.DeleteFunc(slices.Sorted(maps.Keys(changes)), func(f string) bool { return !strings.HasSuffix(f, ".go") })
	report, err := golang.Measure(root, files)
	if err != nil {
		return nil, err
	}

	type key struct {
		file         string
		line, column int
	}
	touched := map[key]bool{}
	report.Functions = slices.DeleteFunc(report.Functions, func(f format.Function) bool {
		// The doc comment counts, as a //nolint in it decides what is accepted. One above package did that for all.
		c := changes[f.File]
		is := c.Touches(f.DocLine, f.LastLine) || c.LostNolint(f.PackageLine)
		touched[key{f.File, f.FirstLine, f.Column}] = is
		return !is
	})
	report.Problems = slices.DeleteFunc(report.Problems, func(p format.Problem) bool {
		return !slices.ContainsFunc(p.Places, func(p format.Place) bool {
			return p.Function == "" || touched[key{p.File, p.FirstLine, p.Column}]
		})
	})
	return report, nil
}
