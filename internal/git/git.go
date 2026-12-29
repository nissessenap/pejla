// Package git finds what a change touched, with the git CLI.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Change is a set of lines in a file, as it is on disk now.
type Change struct {
	all    bool
	blocks []block // from the top of the file
	// Old is the git object with the file as it was, or empty for a new file.
	Old string
}

// block is some changed lines. from and to are the first and last, with line n as 2n. 2n+1 is between line n and the next,
// where lines were removed.
type block struct {
	from, to int
	longer   int // how many more lines there are now, or fewer if it's negative
}

// Touches says if the change has a line from first to last.
func (c Change) Touches(first, last int) bool {
	if c.all {
		return true
	}
	for _, b := range c.blocks {
		if b.from <= 2*last && b.to >= 2*first {
			return true
		}
	}
	return false
}

// LineBefore gives the number that a line had in the old file. It must be one that the change didn't touch.
func (c Change) LineBefore(line int) int {
	before := line
	for _, b := range c.blocks {
		if b.to < 2*line {
			before -= b.longer
		}
	}
	return before
}

// Changes compares the files on disk with the commit where HEAD left base. It returns the root of the repo,
// and every file with one of the suffixes that was changed or is new, also those not yet added to git. Deleted files are
// left out.
func Changes(ctx context.Context, dir, base string, suffixes ...string) (string, map[string]Change, error) {
	root, err := rootOf(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	commit, err := mergeBase(ctx, root, base)
	if err != nil {
		return "", nil, err
	}
	changes, err := tracked(ctx, root, commit, suffixes)
	if err != nil {
		return "", nil, err
	}
	untracked, err := list(ctx, root, suffixes, "--others", "--exclude-standard")
	if err != nil {
		return "", nil, err
	}
	for name := range untracked {
		changes[name] = Change{all: true}
	}
	return root, changes, nil
}

// Files gives the root of the repo that dir is in, and every file on disk with one of the suffixes that git doesn't ignore,
// also those not yet added to git. Submodules are other repos, so they are left out.
func Files(ctx context.Context, dir string, suffixes ...string) (string, []string, error) {
	root, err := rootOf(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	files, err := indexed(ctx, root, suffixes)
	if err != nil {
		return "", nil, err
	}
	untracked, err := list(ctx, root, suffixes, "--others", "--exclude-standard")
	if err != nil {
		return "", nil, err
	}
	maps.Copy(files, untracked)
	gone, err := deleted(ctx, root, suffixes)
	if err != nil {
		return "", nil, err
	}
	for name := range gone {
		delete(files, name)
	}
	return root, slices.Sorted(maps.Keys(files)), nil
}

// deleted gives the files that git knows but that are not on disk. Neither command finds all of them: ls-files misses
// those in a folder that is now a link to another one, and diff-files those with a merge conflict.
func deleted(ctx context.Context, root string, suffixes []string) (map[string]bool, error) {
	files, err := list(ctx, root, suffixes, "--deleted")
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, root, append([]string{"diff-files", "-z", "--name-only", "--diff-filter=D", "--no-ext-diff", "--no-textconv",
		"--no-relative", "--ignore-submodules=all", "--"}, patterns(suffixes)...)...)
	if err != nil {
		return nil, err
	}
	for name := range strings.SplitSeq(string(out), "\x00") {
		files[name] = true
	}
	return files, nil
}

// submodule is the mode that git gives one.
const submodule = "160000 "

// indexed gives the files that git knows, without submodules.
func indexed(ctx context.Context, root string, suffixes []string) (map[string]bool, error) {
	entries, err := list(ctx, root, suffixes, "--cached", "--stage")
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for entry := range entries {
		info, name, _ := strings.Cut(entry, "\t") // mode, object and stage, then the name
		if name == "" {
			return nil, fmt.Errorf("git ls-files: can't read %q", entry)
		}
		if !strings.HasPrefix(info, submodule) {
			files[name] = true
		}
	}
	return files, nil
}

func rootOf(ctx context.Context, dir string) (string, error) {
	if err := checkGitDir(ctx, dir); err != nil {
		return "", err
	}
	top, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	return strings.TrimSuffix(string(top), "\n"), err
}

// checkGitDir gives an error if GIT_DIR is for another repo than the one that dir is in, as pejla would then review one that
// the user didn't mean.
func checkGitDir(ctx context.Context, dir string) error {
	setting, isSet := os.LookupEnv("GIT_DIR")
	if !isSet {
		return nil
	}
	const hint = "pejla reviews the repo that the folder is in, but GIT_DIR is"
	var found [2]os.FileInfo
	for i, env := range [][]string{{"GIT_DIR=" + setting}, nil} {
		cmd := command(ctx, dir, "rev-parse", "--absolute-git-dir")
		cmd.Env = append(cmd.Env, env...)
		out, err := output(cmd)
		if err != nil {
			return fmt.Errorf("%s %q: %w", hint, setting, err)
		}
		if found[i], err = os.Stat(strings.TrimSuffix(string(out), "\n")); err != nil {
			return err
		}
	}
	if !os.SameFile(found[0], found[1]) {
		return fmt.Errorf("%s %q, which is another one", hint, setting)
	}
	return nil
}

// patterns match the files with the suffixes, in any folder.
func patterns(suffixes []string) []string {
	var all []string
	for _, suffix := range suffixes {
		all = append(all, "*"+suffix)
	}
	return all
}

// list gives the entries from git ls-files.
func list(ctx context.Context, root string, suffixes []string, which ...string) (map[string]bool, error) {
	out, err := run(ctx, root, slices.Concat([]string{"ls-files", "-z"}, which, []string{"--"}, patterns(suffixes))...)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name != "" {
			names[name] = true
		}
	}
	return names, nil
}

// tracked gives the files that git knows and that differ from commit.
func tracked(ctx context.Context, root, commit string, suffixes []string) (map[string]Change, error) {
	noFilters, err := filtersOff(ctx, root)
	if err != nil {
		return nil, err
	}
	// Each option turns off something in the user's or the repo's config that can run a command, hide a
	// change or alter the output. --text is for a .gitattributes that calls the code binary.
	diff := slices.Concat(noFilters, []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-relative", "--text",
		"--find-renames", "--ignore-submodules=all", "--src-prefix=a/", "--dst-prefix=b/"})
	raw, err := run(ctx, root, slices.Concat(diff, []string{"--raw", "--no-abbrev", "-z", "--diff-filter=d", "--end-of-options", commit, "--"}, patterns(suffixes))...)
	if err != nil {
		return nil, err
	}
	changes, err := parseRaw(string(raw))
	if err != nil {
		return nil, err
	}
	patch, err := run(ctx, root, slices.Concat(diff, []string{"--unified=0", "--inter-hunk-context=0", "--end-of-options", commit, "--"}, patterns(suffixes))...)
	if err != nil {
		return nil, err
	}
	return changes, parsePatch(patch, changes)
}

var rawInfo = regexp.MustCompile(`^:\d+ \d+ ([0-9a-f]+) [0-9a-f]+ ([A-Z])\d*$`)

// parseRaw reads the changed files. Each has its modes, objects and status, and then its name, or the old and the
// new one if it was renamed.
func parseRaw(raw string) (map[string]Change, error) {
	changes := map[string]Change{}
	fields := strings.Split(raw, "\x00")
	for len(fields) > 1 { // the last one is empty
		info := rawInfo.FindStringSubmatch(fields[0])
		if info == nil {
			return nil, errors.New("git diff: can't read the list of files")
		}
		name := 1
		if info[2] == "R" {
			name = 2
		}
		if len(fields) < name+2 {
			return nil, errors.New("git diff: the list of files ends too early")
		}
		old := info[1]
		if strings.Trim(old, "0") == "" {
			old = ""
		}
		changes[fields[name]] = Change{Old: old}
		fields = fields[name+1:]
	}
	return changes, nil
}

// Read gives the content of git objects, in the same order.
func Read(ctx context.Context, root string, objects []string) ([][]byte, error) {
	cmd := command(ctx, root, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(objects, "\n") + "\n")
	out, err := output(cmd)
	if err != nil {
		return nil, err
	}
	var contents [][]byte
	for _, object := range objects {
		header, rest, _ := bytes.Cut(out, []byte("\n"))
		var size int
		if _, err := fmt.Sscanf(string(header), object+" blob %d", &size); err != nil || size >= len(rest) {
			return nil, fmt.Errorf("git cat-file: can't read %s: %q", object, header)
		}
		contents = append(contents, rest[:size])
		out = rest[size+1:]
	}
	return contents, nil
}

func mergeBase(ctx context.Context, root, base string) (string, error) {
	commit, err := run(ctx, root, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("base %q: %w", base, err)
	}
	merge, err := run(ctx, root, "merge-base", "--end-of-options", strings.TrimSpace(string(commit)), "HEAD")
	if err != nil {
		return "", fmt.Errorf("no common commit for base %q and HEAD, is the git history too short? %w", base, err)
	}
	return strings.TrimSpace(string(merge)), nil
}

// filtersOff gives the options that stop git from running the clean filters in its config on the files it reads.
func filtersOff(ctx context.Context, root string) ([]string, error) {
	keys, err := run(ctx, root, "config", "-z", "--name-only", "--get-regexp", `^filter\..*\.(clean|process|required)$`)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 { // no such key
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var options []string
	for key := range strings.SplitSeq(string(keys), "\x00") {
		if strings.Contains(key, "=") {
			return nil, fmt.Errorf("git config %q: can't turn off a filter with = in its name", key)
		}
		if key != "" {
			value := ""
			if strings.HasSuffix(key, ".required") {
				value = "false"
			}
			options = append(options, "-c", key+"="+value)
		}
	}
	return options, nil
}

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// hunk is one block of changed lines. removed and added count down as its lines are read.
type hunk struct {
	block
	removed, added int
}

func newHunk(line string) (hunk, error) {
	m := hunkHeader.FindStringSubmatch(line)
	if m == nil {
		return hunk{}, fmt.Errorf("git diff: can't read %q", line)
	}
	start, _ := strconv.Atoi(m[2])
	h := hunk{removed: lineCount(m[1]), added: lineCount(m[3])}
	h.block = block{from: 2 * start, to: 2 * (start + h.added - 1), longer: h.added - h.removed}
	if h.added == 0 { // the removed lines were between start and the next one
		h.from, h.to = 2*start+1, 2*start+1
	}
	return h, nil
}

// lineCount reads the number of lines in a hunk header, which is left out when it is 1.
func lineCount(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

func (h *hunk) open() bool { return h.removed > 0 || h.added > 0 }

func (c Change) with(h hunk) Change {
	c.blocks = append(c.blocks, h.block)
	return c
}

// read takes one line of the hunk. Any line that doesn't belong there is an error.
func (h *hunk) read(line string) error {
	switch {
	case h.removed > 0 && strings.HasPrefix(line, "-"):
		h.removed--
	case h.added > 0 && strings.HasPrefix(line, "+"):
		h.added--
	case !strings.HasPrefix(line, `\`): // no newline at end of file
		return errors.New("git diff: unexpected line in a hunk")
	}
	return nil
}

// parsePatch adds the changed lines to the files in changes.
func parsePatch(patch []byte, changes map[string]Change) error {
	var file string
	var h hunk
	var err error
	for raw := range bytes.Lines(patch) {
		line := strings.TrimSuffix(string(raw), "\n")
		if !h.open() {
			file, h, err = parseHeader(line, file, changes)
		} else if err = h.read(line); !h.open() {
			changes[file] = changes[file].with(h)
		}
		if err != nil {
			return err
		}
	}
	delete(changes, "") // where the lines of deleted files went
	if h.open() {
		return errors.New("git diff: the output ends too early")
	}
	return nil
}

// parseHeader reads a line outside the hunks. It gives the file that the next hunk is in, and the hunk if one starts.
func parseHeader(line, file string, changes map[string]Change) (string, hunk, error) {
	var h hunk
	var err error
	switch {
	case strings.HasPrefix(line, "+++ "):
		if file, err = nameIn(line[len("+++ "):], "b/"); err == nil {
			err = checkKnown(file, changes)
		}
	case strings.HasPrefix(line, "@@"):
		h, err = newHunk(line)
	case strings.HasPrefix(line, "* Unmerged path"):
		err = errors.New("git diff: there are files with merge conflicts")
	}
	return file, h, err
}

// checkKnown gives an error for a file that git didn't list before. A removed one has no name in the patch.
func checkKnown(file string, changes map[string]Change) error {
	if _, known := changes[file]; !known && file != "" {
		return fmt.Errorf("git diff: unexpected file %q", file)
	}
	return nil
}

// nameIn reads a name after a word such as +++ in a patch. It is empty for /dev/null, which only stands where names have a
// prefix. Git puts quotes around unusual names, and a tab after those with spaces.
func nameIn(s, prefix string) (string, error) {
	s = strings.TrimSuffix(s, "\t")
	if prefix != "" && s == "/dev/null" {
		return "", nil
	}
	if strings.HasPrefix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return "", fmt.Errorf("git: can't read the file name %s", s)
		}
		s = unquoted
	}
	name, ok := strings.CutPrefix(s, prefix)
	if !ok {
		return "", fmt.Errorf("git: unexpected file %q", s)
	}
	return name, nil
}

// otherRepo has the settings that say which repo git uses, whatever folder it runs in. Git sets them for its hooks. In a
// linked worktree git would then take that folder for the root, and a file in another folder would look deleted.
var otherRepo = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}

// environment is ours without otherRepo, so that git looks for the repo that the folder is in.
func environment() []string {
	return slices.DeleteFunc(os.Environ(), func(setting string) bool {
		name, _, _ := strings.Cut(setting, "=")
		return slices.Contains(otherRepo, name)
	})
}

func run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return output(command(ctx, dir, args...))
}

func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	// GIT_DIFF_OPTS wins over --unified. Without optional locks, git doesn't write to the index. A partial clone
	// would download what is missing, and pejla makes no network calls. An older git only knows the second of those
	// settings, which allows no protocol at all. The rest keep * working for files in any folder.
	cmd.Env = append(environment(), "LC_ALL=C", "GIT_DIFF_OPTS=", "GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none", "GIT_LITERAL_PATHSPECS=0", "GIT_NOGLOB_PATHSPECS=0",
		"GIT_GLOB_PATHSPECS=0", "GIT_ICASE_PATHSPECS=0")
	return cmd
}

func output(cmd *exec.Cmd) ([]byte, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
