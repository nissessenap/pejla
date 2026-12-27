package review

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/golang"
	"github.com/NissesSenap/pejla/internal/scala"
)

// language is how to check the files with one suffix.
type language struct {
	suffix   string
	excluded func(name string) bool
	canHide  func(code []byte) bool
	// measure gives the report, and why each broken file is not in it.
	measure func(ctx context.Context, all []files.File) (*format.Report, map[string]error, error)
}

var languages = []language{
	{".go", golang.Excluded, golang.CanHide, func(_ context.Context, all []files.File) (*format.Report, map[string]error, error) {
		return golang.Measure(all)
	}},
	{".scala", func(string) bool { return false }, scala.CanHide, scala.Measure},
}

func suffixes() []string {
	var all []string
	for _, l := range languages {
		all = append(all, l.suffix)
	}
	return all
}

// languageOf is only for files that git listed by their suffix.
func languageOf(name string) language {
	return languages[slices.Index(suffixes(), path.Ext(name))]
}

// measureFiles gives one report for all languages.
func measureFiles(ctx context.Context, all []files.File) (*format.Report, map[string]error, error) {
	report := &format.Report{
		Format:  format.Version,
		Linters: []format.Linter{}, Functions: []format.Function{}, Problems: []format.Problem{}, Skipped: []format.Skipped{},
	}
	broken := map[string]error{}
	for _, l := range languages {
		part, bad, err := l.measure(ctx, slices.DeleteFunc(slices.Clone(all), func(f files.File) bool { return path.Ext(f.Name) != l.suffix }))
		if err != nil {
			return nil, nil, err
		}
		report.Linters = append(report.Linters, part.Linters...)
		report.Functions = append(report.Functions, part.Functions...)
		report.Problems = append(report.Problems, part.Problems...)
		report.Skipped = append(report.Skipped, part.Skipped...)
		maps.Copy(broken, bad)
	}
	return report, broken, nil
}
