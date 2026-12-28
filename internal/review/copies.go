package review

import (
	"context"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
)

// copied has the copied code in some files, and by name those that it is in.
type copied struct {
	problems []format.Problem
	files    map[string]*copyFile
	broken   map[string]error // why some files could not be compared with the others
}

// findCopies looks in the files. Those in one language are never a copy of those in another. Generated files don't count.
func findCopies(root string, names []string) (*copied, error) {
	read, _, err := readFiles(root, names)
	if err != nil {
		return nil, err
	}
	found := &copied{files: map[string]*copyFile{}, broken: map[string]error{}}
	for _, l := range languages {
		ours := slices.DeleteFunc(slices.Clone(read), func(f files.File) bool { return path.Ext(f.Name) != l.suffix || l.generated(f.Code) })
		problems, broken := copies.Find(l.copies, ours)
		maps.Copy(found.broken, broken)
		found.add(problems, ours)
	}
	return found, nil
}

// add also says which places are accepted.
func (c *copied) add(problems []format.Problem, all []files.File) {
	code := map[string]files.File{}
	for _, f := range all {
		code[f.Name] = f
	}
	for _, p := range problems {
		for i, at := range p.Places {
			if c.files[at.File] == nil {
				c.files[at.File] = newCopyFile(code[at.File])
			}
			p.Places[i].Accepted = c.files[at.File].accepted(at.FirstLine, at.LastLine)
		}
	}
	c.problems = append(c.problems, problems...)
}

// checkedLanguages gives the suffixes of the changed files that were not skipped.
func checkedLanguages(changes map[string]git.Change, skipped []format.Skipped) []string {
	var found []string
	for name := range changes {
		if !slices.ContainsFunc(skipped, func(s format.Skipped) bool { return s.File == name }) {
			found = append(found, path.Ext(name))
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// addCopies adds all copies in the files to the report.
func addCopies(report *format.Report, root string, names []string) error {
	found, err := findCopies(root, withoutBroken(names, report))
	if err != nil {
		return err
	}
	report.Problems = append(report.Problems, found.problems...)
	addBroken(report, found.broken)
	return nil
}

// addTouchedCopies adds the copies with a place that the change touched, and those places first. Any file
// in the repo can have the other places, so all are read.
func addTouchedCopies(ctx context.Context, report *format.Report, dir string, changes map[string]git.Change) error {
	suffixes := checkedLanguages(changes, report.Skipped)
	if len(suffixes) == 0 { // nothing that can be a copy was touched
		return nil
	}
	root, names, err := git.Files(ctx, dir, suffixes...)
	if err != nil {
		return err
	}
	found, err := findCopies(root, withoutBroken(names, report))
	if err != nil {
		return err
	}
	old, err := found.oldVersions(ctx, root, changes)
	if err != nil {
		return err
	}
	report.Problems = append(report.Problems, found.touched(changes, old)...)
	addBroken(report, found.broken)
	return nil
}

// touched gives the copies with a place that the change touched. old has the files as they were.
func (c *copied) touched(changes map[string]git.Change, old map[string]*copyFile) []format.Problem {
	touched := func(at format.Place) bool {
		if changes[at.File].Touches(at.NearFirst, at.NearLast) {
			return true
		}
		was, ok := old[at.File]
		return ok && was.hid(at, c.files[at.File])
	}
	var problems []format.Problem
	for _, p := range c.problems {
		ours, others := split(p.Places, touched)
		if len(ours) > 0 {
			p.Places = append(ours, others...)
			problems = append(problems, p)
		}
	}
	return problems
}

// withoutBroken leaves out the files that are already known to be broken.
func withoutBroken(names []string, report *format.Report) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return slices.ContainsFunc(report.Skipped, func(s format.Skipped) bool { return s.File == name && isBroken(s) })
	})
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
func (c *copied) oldVersions(ctx context.Context, root string, changes map[string]git.Change) (map[string]*copyFile, error) {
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
	byName := map[string]*copyFile{}
	for _, f := range old {
		byName[f.Name] = newCopyFile(f)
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

// copyFile answers questions about the copies in a file, and is only parsed once.
type copyFile struct {
	accepted func(first, last int) *format.Accepted
	unknown  bool     // it doesn't parse, or it's generated, so nothing is accepted
	code     []string // its lines
}

func newCopyFile(file files.File) *copyFile {
	accepted, err := languageOf(file.Name).acceptsCopies(file)
	if err != nil {
		accepted = func(int, int) *format.Accepted { return nil }
	}
	return &copyFile{accepted, err != nil, strings.Split(strings.ReplaceAll(string(file.Code), "\r\n", "\n"), "\n")}
}

// hid says if the file, which is an old version, kept a copy from being listed. No line in the copy has changed since. now
// is the file that it is in.
func (f *copyFile) hid(at format.Place, now *copyFile) bool {
	if f.unknown {
		return true
	}
	if at.Accepted != nil {
		return false
	}
	code := now.code[at.FirstLine-1 : at.LastLine]
	before, after := placesOf(code, f.code), placesOf(code, now.code)
	acceptedAt := func(first int) bool { return f.accepted(first, first+len(code)-1) != nil }
	if len(before) != len(after) { // it can't be known which one it was, so show too much
		return len(before) == 0 || slices.ContainsFunc(before, acceptedAt)
	}
	return acceptedAt(before[slices.Index(after, at.FirstLine)])
}

// placesOf gives the first line of each place that has the code.
func placesOf(code, all []string) []int {
	var places []int
	for i := range len(all) - len(code) + 1 {
		if slices.Equal(all[i:i+len(code)], code) {
			places = append(places, i+1)
		}
	}
	return places
}
