package review

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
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
	churn, err := churnOf(ctx, commit, report, now)
	if err != nil {
		return nil, err
	}
	document := &format.Document{Commit: commit.ID, Time: commit.Time, Report: report, Churn: churn}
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

// churnOf is for the files with functions or problems.
func churnOf(ctx context.Context, commit *git.Commit, report *format.Report, now time.Time) ([]format.Churn, error) {
	measured := map[string]bool{}
	for _, f := range report.Functions {
		measured[f.File] = true
	}
	for _, p := range report.Problems {
		for _, at := range p.Places {
			measured[at.File] = true
		}
	}
	counts, err := commit.Churn(ctx, slices.Collect(maps.Keys(measured)), now)
	if err != nil {
		return nil, err
	}
	churn := []format.Churn{}
	for _, file := range slices.Sorted(maps.Keys(counts)) {
		churn = append(churn, format.Churn{File: file, Commits: counts[file]})
	}
	return churn, nil
}
