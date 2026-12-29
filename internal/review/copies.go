package review

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"os"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/settings"
)

// copied has the copied code and similar functions in some files, and by name those that they are in.
type copied struct {
	limits   []limits.Limit // for copies and similar functions
	problems []format.Problem
	files    map[string]*copyFile
	broken   map[string]error // why some files could not be compared with the others
}

// findCopies looks in the files. Those in one language are never a copy of those in another. Generated files don't count. known has the
// functions of files that were already measured, so that they aren't parsed again.
func findCopies(read []files.File, known map[string][]format.Function, changed limits.Changed) *copied {
	found := &copied{limits: changed.Over(limits.Copies), files: map[string]*copyFile{}, broken: map[string]error{}}
	for _, l := range languages {
		ours := slices.DeleteFunc(l.filesOf(read), func(f files.File) bool { return l.generated(f.Code) })
		functions, broken := l.functionsIn(ours, known)
		maps.Copy(found.broken, broken)
		problems, broken := copies.Find(l.copies, ours, functions, found.limits)
		maps.Copy(found.broken, broken)
		found.add(problems, ours)
	}
	return found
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
				c.files[at.File] = c.newFile(code[at.File])
			}
			p.Places[i].Accepted = c.files[at.File].accepted(p.Rule, at.FirstLine, at.LastLine)
		}
	}
	c.problems = append(c.problems, problems...)
}

// functionsIn gives them by file. A file that can't be parsed is in broken.
func (l language) functionsIn(all []files.File, known map[string][]format.Function) (functions map[string][]format.Function, broken map[string]error) {
	parsed, errs := make([][]format.Function, len(all)), make([]error, len(all))
	var work errgroup.Group
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i, f := range all {
		if functions, ok := known[f.Name]; ok {
			parsed[i] = functions
			continue
		}
		work.Go(func() error {
			parsed[i], errs[i] = l.functions(f)
			return nil
		})
	}
	_ = work.Wait() // each file has its own error
	functions, broken = map[string][]format.Function{}, map[string]error{}
	for i, f := range all {
		if errs[i] != nil {
			broken[f.Name] = fmt.Errorf("%s: %w", f.Name, errs[i])
		} else {
			functions[f.Name] = parsed[i]
		}
	}
	return functions, broken
}

// checkedLanguages gives the suffixes of the languages with changed files that were not skipped.
func checkedLanguages(changes map[string]git.Change, skipped []format.Skipped) []string {
	var found []string
	for name := range changes {
		if !slices.ContainsFunc(skipped, func(s format.Skipped) bool { return s.File == name }) {
			found = append(found, languageOf(name).suffixes...)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// addCopies adds all copies and similar functions in the files to the report.
func addCopies(report *format.Report, read []files.File, changed limits.Changed) {
	broken := knownBroken(report)
	read = slices.DeleteFunc(slices.Clone(read), func(f files.File) bool { return broken[f.Name] })
	names := make([]string, len(read))
	for i, f := range read {
		names[i] = f.Name
	}
	found := findCopies(read, functionsOf(report, slices.Values(names)), changed)
	report.Problems = append(report.Problems, found.problems...)
	addBroken(report, found.broken)
}

// functionsOf gives those in the files that were measured, which can have none.
func functionsOf(report *format.Report, measured iter.Seq[string]) map[string][]format.Function {
	functions := map[string][]format.Function{}
	for name := range measured {
		functions[name] = nil
	}
	for _, f := range report.Functions {
		functions[f.File] = append(functions[f.File], f)
	}
	return functions
}

// changedCopies looks for copies in the languages that the change touched. Any file in the repo can have the other places,
// so all are read.
func changedCopies(ctx context.Context, report *format.Report, dir string, changes map[string]git.Change) (*copied, error) {
	suffixes := checkedLanguages(changes, report.Skipped)
	if len(suffixes) == 0 { // nothing that can be a copy was touched
		return &copied{}, nil
	}
	root, names, err := git.Files(ctx, dir, suffixes...)
	if err != nil {
		return nil, err
	}
	broken := knownBroken(report)
	names = slices.DeleteFunc(names, func(name string) bool { return broken[name] })
	from, err := readFiles(root, names)
	if err != nil {
		return nil, err
	}
	return findCopies(from.read, functionsOf(report, maps.Keys(changes)), from.limits), nil
}

func touches(changes map[string]git.Change, at format.Place) bool {
	return changes[at.File].Touches(at.NearFirst, at.NearLast)
}

// untouchedFiles gives the changed files that have a copy which the change didn't touch.
func (c *copied) untouchedFiles(changes map[string]git.Change) []string {
	var names []string
	for _, p := range c.problems {
		for _, at := range p.Places {
			if changes[at.File].Old != "" && !touches(changes, at) {
				names = append(names, at.File)
			}
		}
	}
	return names
}

// touched gives the copies with a place that the change touched, or that wasn't listed before it. Those places are first.
func (c *copied) touched(changes map[string]git.Change, was earlier) []format.Problem {
	old := map[string]*copyFile{}
	for _, file := range was.files {
		old[file.Name] = c.newFile(file)
		old[file.Name].unknown = old[file.Name].unknown || was.unknown[file.Name]
	}
	touched := func(rule string, at format.Place) bool {
		if touches(changes, at) {
			return true
		}
		before, ok := old[at.File]
		return ok && before.hid(rule, at, changes[at.File])
	}
	var problems []format.Problem
	for _, p := range c.problems {
		ours, others := split(p.Places, func(at format.Place) bool { return touched(p.Rule, at) })
		if len(ours) > 0 {
			p.Places = append(ours, others...)
			problems = append(problems, p)
		}
	}
	return problems
}

// knownBroken gives the files that the report already lists as broken.
func knownBroken(report *format.Report) map[string]bool {
	broken := map[string]bool{}
	for _, s := range report.Skipped {
		if isBroken(s) {
			broken[s.File] = true
		}
	}
	return broken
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

// sources is what to measure, and what the settings next to it say.
type sources struct {
	read    []files.File
	skipped []format.Skipped // not read
	limits  limits.Changed
}

// readFiles reads the files on disk, and those that the settings there exclude are skipped.
func readFiles(rootDir string, names []string) (from sources, err error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return from, err
	}
	defer root.Close()
	chosen, err := settings.Read(root)
	if err != nil {
		return from, err
	}
	from.limits = chosen.Limits
	from.read, from.skipped, err = files.Read(root, names, func(name string) bool { return isExcluded(name, chosen) })
	return from, err
}

// copyFile answers questions about the copies in a file, and is only parsed once.
type copyFile struct {
	accepted func(rule string, first, last int) *format.Accepted
	unknown  bool // it doesn't parse, or it's generated, so nothing is accepted
}

func (c *copied) newFile(file files.File) *copyFile {
	accepted, err := languageOf(file.Name).acceptsCopies(file, limits.Of(c.limits, format.Copy))
	if err != nil {
		accepted = func(string, int, int) *format.Accepted { return nil }
	}
	return &copyFile{accepted, err != nil}
}

// hid says if the file, which is an old version, kept a place from being listed. No line in it has changed since.
func (f *copyFile) hid(rule string, at format.Place, change git.Change) bool {
	if f.unknown {
		return true
	}
	return at.Accepted == nil && f.accepted(rule, change.LineBefore(at.FirstLine), change.LineBefore(at.LastLine)) != nil
}
