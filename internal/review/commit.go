package review

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/settings"
)

// Commit measures the last commit in the repo that dir is in, and counts how often its files changed in the 12 months until
// now. It reads the files from git and not from disk, so that what CI generated or changed is not in the numbers. Unlike All
// it is an error if a file is broken, as the numbers would look better than they are.
func Commit(ctx context.Context, dir string, now time.Time) (*format.Document, error) {
	commit, err := git.Head(ctx, dir, suffixes()...)
	if err != nil {
		return nil, err
	}
	read, skipped, err := readCommit(ctx, commit)
	if err != nil {
		return nil, err
	}
	report, err := whole(ctx, read, skipped)
	if err != nil {
		return nil, err
	}
	if err := report.Complete(); err != nil {
		return nil, err
	}
	document := &format.Document{Commit: commit.ID, Time: commit.Time, Report: report}
	if err := addHistory(ctx, commit, document, now); err != nil {
		return nil, err
	}
	return document, document.Check() // what the server would say, but before anything is sent
}

// readCommit gives the files in the commit, and those that are skipped for the same reasons as on disk. The settings are
// those in the commit.
func readCommit(ctx context.Context, commit *git.Commit) ([]files.File, []format.Skipped, error) {
	chosen, err := commitSettings(ctx, commit)
	if err != nil {
		return nil, nil, err
	}
	var read []files.File
	var skipped []format.Skipped
	var objects []string
	for _, f := range commit.Files {
		if f.Link || isExcluded(f.Name, chosen) {
			skipped = append(skipped, format.Skipped{File: f.Name, Reason: format.Excluded})
			continue
		}
		read = append(read, files.File{Name: f.Name})
		objects = append(objects, f.Object)
	}
	if len(read) == 0 {
		return nil, skipped, nil
	}
	codes, err := git.Read(ctx, commit.Root, objects)
	if err != nil {
		return nil, nil, err
	}
	for i := range read {
		read[i].Code = codes[i]
	}
	return read, skipped, nil
}

func commitSettings(ctx context.Context, commit *git.Commit) (settings.Settings, error) {
	code, err := commit.Read(ctx, settings.File)
	if err != nil {
		return settings.Settings{}, err
	}
	return settings.Parse(code)
}

// addHistory adds how often the files with functions or problems changed, who changed them, which change together, and which functions changed.
func addHistory(ctx context.Context, commit *git.Commit, document *format.Document, now time.Time) error {
	files := slices.Collect(maps.Keys(measuredIn(document.Report)))
	main, err := commit.Main(ctx, files, now)
	if err != nil {
		return err
	}
	people, err := commit.People(ctx, files, now)
	if err != nil {
		return err
	}
	churn := main.Churn()
	document.Churn = []format.Churn{}
	for _, file := range slices.Sorted(maps.Keys(churn)) {
		document.Churn = append(document.Churn, format.Churn{File: file, Commits: churn[file]})
	}
	for _, file := range slices.Sorted(maps.Keys(people)) {
		document.People = append(document.People, format.People{File: file, Commits: people[file]})
	}
	document.Together = together(main)
	return addCommits(ctx, commit, document.Report.Functions, now)
}

// addCommits says how often each function changed.
func addCommits(ctx context.Context, commit *git.Commit, functions []format.Function, now time.Time) error {
	lines := map[string][]git.Lines{}
	for _, f := range functions {
		lines[f.File] = append(lines[f.File], git.Lines{First: f.FirstLine, Last: f.LastLine})
	}
	touched, err := commit.Touched(ctx, lines, now)
	if err != nil {
		return err
	}
	for i := range functions {
		f := &functions[i]
		f.Commits, touched[f.File] = touched[f.File][0], touched[f.File][1:]
	}
	return nil
}

// together gives the pairs of files that change together most. Tests are left out, as they should change with their code.
func together(main git.Main) []format.Together {
	var all []format.Together
	for pair, commits := range main.Together(func(file string) bool { return !score.IsTest(file) }) {
		if commits >= format.LeastTogether {
			all = append(all, format.Together{Files: pair[:], Commits: commits})
		}
	}
	slices.SortFunc(all, func(a, b format.Together) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), slices.Compare(a.Files, b.Files))
	})
	return all[:min(len(all), format.MostTogether)]
}

func measuredIn(report *format.Report) map[string]bool {
	measured := map[string]bool{}
	for _, f := range report.Functions {
		measured[f.File] = true
	}
	for _, p := range report.Problems {
		for _, at := range p.Places {
			measured[at.File] = true
		}
	}
	return measured
}
