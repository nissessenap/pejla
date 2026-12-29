package review

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/golang"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/python"
	"github.com/NissesSenap/pejla/internal/scala"
	"github.com/NissesSenap/pejla/internal/settings"
	"github.com/NissesSenap/pejla/internal/typescript"
	"github.com/NissesSenap/pejla/internal/version"
)

// language is how to check the files in one language.
type language struct {
	name     string // one of format.Languages
	limits   []limits.Limit
	suffixes []string
	excluded func(name string) bool
	// measure gives the report, and why each broken file is not in it.
	measure func(ctx context.Context, all []files.File, changed limits.Changed) (*format.Report, map[string]error, error)

	copies copies.Language
	// functions gives all in a file, without their values.
	functions func(file files.File) ([]format.Function, error)
	generated func(code []byte) bool
	// acceptsCopies gives what says why lines in the file are accepted as a copy, or an error if that can't be known. A copy is a problem from
	// copyLimit lines.
	acceptsCopies func(file files.File, copyLimit int) (func(rule string, first, last int) *format.Accepted, error)
}

var languages = []language{
	{
		name: format.Go, limits: limits.Go,
		suffixes: []string{".go"}, excluded: golang.Excluded,
		measure: func(_ context.Context, all []files.File, changed limits.Changed) (*format.Report, map[string]error, error) {
			return golang.Measure(all, changed)
		},
		copies: copies.Go, functions: golang.Functions, generated: golang.Generated,
		acceptsCopies: func(file files.File, _ int) (func(rule string, first, last int) *format.Accepted, error) {
			return golang.AcceptsCopies(file) // where every declaration needs a comment, however short
		},
	},
	{
		name: format.Python, limits: limits.Python,
		suffixes: []string{".py"}, excluded: func(string) bool { return false },
		measure: python.Language.Measure,
		copies:  copies.Python, functions: python.Language.Functions, generated: func([]byte) bool { return false }, acceptsCopies: python.Language.AcceptsCopies,
	},
	{
		name: format.Scala, limits: limits.Scala,
		suffixes: []string{".scala"}, excluded: func(string) bool { return false },
		measure: scala.Language.Measure,
		copies:  copies.Scala, functions: scala.Language.Functions, generated: func([]byte) bool { return false }, acceptsCopies: scala.Language.AcceptsCopies,
	},
	{
		name: format.TypeScript, limits: limits.TypeScript,
		suffixes: typescript.Suffixes, excluded: typescript.Excluded,
		measure: typescript.Language.Measure,
		copies:  typescript.Language.Copies, functions: typescript.Language.Functions, generated: typescript.Generated, acceptsCopies: typescript.Language.AcceptsCopies,
	},
}

func suffixes() []string {
	var all []string
	for _, l := range languages {
		all = append(all, l.suffixes...)
	}
	return all
}

// languageOf is only for files that git listed by their suffix.
func languageOf(name string) language {
	return languages[slices.IndexFunc(languages, func(l language) bool { return l.has(name) })]
}

func (l language) has(name string) bool { return slices.Contains(l.suffixes, path.Ext(name)) }

// filesOf gives those in the language.
func (l language) filesOf(all []files.File) []files.File {
	return slices.DeleteFunc(slices.Clone(all), func(f files.File) bool { return !l.has(f.Name) })
}

// isExcluded says if a file is never read, because of its language or what the repo has chosen.
func isExcluded(name string, chosen settings.Settings) bool {
	return languageOf(name).excluded(name) || chosen.Excludes(name)
}

// measureFiles gives one report for all languages.
func measureFiles(ctx context.Context, all []files.File, changed limits.Changed) (*format.Report, map[string]error, error) {
	report := format.NewReport()
	broken := map[string]error{}
	for _, l := range languages {
		part, bad, err := l.measure(ctx, l.filesOf(all), changed)
		if err != nil {
			return nil, nil, err
		}
		report.Linters = append(report.Linters, part.Linters...)
		if len(part.Linters) > 0 { // the repo has files in the language
			report.Limits = append(report.Limits, changed.Used(l.limits, l.name)...)
		}
		report.Functions = append(report.Functions, part.Functions...)
		report.Problems = append(report.Problems, part.Problems...)
		report.Skipped = append(report.Skipped, part.Skipped...)
		maps.Copy(broken, bad)
	}
	if len(report.Linters) > 0 { // some of the values are our own
		report.Linters = append(report.Linters, format.Linter{Name: "pejla", Version: version.String()})
		report.Limits = append(report.Limits, changed.Used(limits.Copies, "")...)
	}
	return report, broken, nil
}
