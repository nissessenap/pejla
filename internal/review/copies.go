package review

import (
	"context"
	"maps"
	"os"
	"slices"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/golang"
)

// copied has the copied code in some files, and the files by name.
type copied struct {
	problems []format.Problem
	files    map[string]files.File
}

// findCopies looks in the files, which are all in one language. Generated files don't count.
func findCopies(root string, names []string) (*copied, error) {
	read, _, err := readFiles(root, names)
	if err != nil {
		return nil, err
	}
	read = slices.DeleteFunc(read, func(f files.File) bool { return golang.Generated(f.Code) })
	problems, err := copies.Find(copies.Go, read)
	if err != nil {
		return nil, err
	}
	byName := map[string]files.File{}
	for _, f := range read {
		byName[f.Name] = f
	}
	for _, p := range problems {
		for i, at := range p.Places {
			p.Places[i].Accepted = golang.AcceptCopy(byName[at.File], at.FirstLine, at.LastLine)
		}
	}
	return &copied{problems, byName}, nil
}

// touchedCopies gives the copies with a place that the change touched, and those places first. Any file
// in the repo can have the other places, so all are read.
func touchedCopies(ctx context.Context, dir, root string, changes map[string]git.Change) ([]format.Problem, error) {
	_, names, err := git.Files(ctx, dir, ".go")
	if err != nil {
		return nil, err
	}
	found, err := findCopies(root, names)
	if err != nil {
		return nil, err
	}
	fewer, err := found.acceptFewer(ctx, root, changes)
	if err != nil {
		return nil, err
	}
	touched := func(at format.Place) bool {
		if at.Accepted == nil && fewer[at.File] {
			return true
		}
		return changes[at.File].Touches(at.FirstLine, at.LastLine)
	}
	var problems []format.Problem
	for _, p := range found.problems {
		ours, others := split(p.Places, touched)
		if len(ours) > 0 {
			p.Places = append(ours, others...)
			problems = append(problems, p)
		}
	}
	return problems, nil
}

func split(places []format.Place, by func(format.Place) bool) (yes, no []format.Place) {
	for _, at := range places {
		if by(at) {
			yes = append(yes, at)
		} else {
			no = append(no, at)
		}
	}
	return yes, no
}

// acceptFewer gives the files where a copy could be accepted before the change and isn't now, though no line in it
// changed.
func (c *copied) acceptFewer(ctx context.Context, root string, changes map[string]git.Change) (map[string]bool, error) {
	open := map[string]bool{}
	for _, p := range c.problems {
		for _, at := range p.Places {
			if at.Accepted == nil && changes[at.File].Old != "" {
				open[at.File] = true
			}
		}
	}
	old, err := oldVersions(ctx, root, changes, slices.Sorted(maps.Keys(open)))
	if err != nil {
		return nil, err
	}
	fewer := map[string]bool{}
	for _, f := range old {
		fewer[f.Name] = golang.AcceptsFewerCopies(f, c.files[f.Name])
	}
	return fewer, nil
}

func readFiles(rootDir string, names []string) ([]files.File, []format.Skipped, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	return files.Read(root, names, golang.Excluded)
}
