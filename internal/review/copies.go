package review

import (
	"context"
	"maps"
	"os"
	"path"
	"slices"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/golang"
)

// copied has the copied code in some files, and by name those that it is in.
type copied struct {
	problems []format.Problem
	files    map[string]*golang.CopyFile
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
	found := &copied{problems, map[string]*golang.CopyFile{}}
	code := map[string]files.File{}
	for _, f := range read {
		code[f.Name] = f
	}
	for _, p := range problems {
		for i, at := range p.Places {
			if found.files[at.File] == nil {
				found.files[at.File] = golang.NewCopyFile(code[at.File])
			}
			p.Places[i].Accepted = found.files[at.File].Accepted(at.FirstLine, at.LastLine)
		}
	}
	return found, nil
}

// onlyGo is there as copied code is not looked for in Scala yet.
func onlyGo(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return path.Ext(name) != ".go" })
}

// goChecked says if any changed Go file was not skipped.
func goChecked(changes map[string]git.Change, skipped []format.Skipped) bool {
	return slices.ContainsFunc(onlyGo(slices.Collect(maps.Keys(changes))), func(name string) bool {
		return !slices.ContainsFunc(skipped, func(s format.Skipped) bool { return s.File == name })
	})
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
	old, err := found.oldVersions(ctx, root, changes)
	if err != nil {
		return nil, err
	}
	touched := func(at format.Place) bool {
		if changes[at.File].Touches(at.NearFirst, at.NearLast) {
			return true
		}
		was, ok := old[at.File]
		return ok && was.Hid(at, found.files[at.File])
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

// oldVersions gives the changed files with copies as they were, if something in them could have hidden a copy.
func (c *copied) oldVersions(ctx context.Context, root string, changes map[string]git.Change) (map[string]*golang.CopyFile, error) {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if changes[name].Old != "" {
			names = append(names, name)
		}
	}
	old, err := oldVersions(ctx, root, changes, names)
	if err != nil {
		return nil, err
	}
	byName := map[string]*golang.CopyFile{}
	for _, f := range old {
		byName[f.Name] = golang.NewCopyFile(f)
	}
	return byName, nil
}

func readFiles(rootDir string, names []string) ([]files.File, []format.Skipped, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	return files.Read(root, names, func(name string) bool { return languageOf(name).excluded(name) })
}
