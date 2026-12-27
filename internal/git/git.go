// Package git finds what a change touched, with the git CLI.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Change is a set of lines in a file, as it is on disk now.
type Change struct {
	all bool
	// ranges are first and last, with line n as 2n. 2n+1 is between line n and the next, where lines were removed.
	ranges  [][2]int
	nolints []int // where a //nolint was removed, as in ranges
}

// Touches says if the change has a line from first to last.
func (c Change) Touches(first, last int) bool {
	if c.all {
		return true
	}
	for _, r := range c.ranges {
		if r[0] <= 2*last && r[1] >= 2*first {
			return true
		}
	}
	return false
}

// LostNolint says if a //nolint was removed above the line.
func (c Change) LostNolint(line int) bool {
	return slices.ContainsFunc(c.nolints, func(at int) bool { return at < 2*line })
}

// Changes compares the files on disk with the commit where HEAD left base. It returns the root of the repo,
// and every file that was changed or is new, also those not yet added to git. Deleted files are left out.
func Changes(ctx context.Context, dir, base string) (string, map[string]Change, error) {
	top, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, err
	}
	root := strings.TrimSuffix(string(top), "\n")

	commit, err := mergeBase(ctx, root, base)
	if err != nil {
		return "", nil, err
	}
	changes, err := tracked(ctx, root, commit)
	if err != nil {
		return "", nil, err
	}
	untracked, err := run(ctx, root, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return "", nil, err
	}
	for name := range strings.SplitSeq(string(untracked), "\x00") {
		if name != "" {
			changes[name] = Change{all: true}
		}
	}
	return root, changes, nil
}

// tracked gives the files that git knows and that differ from commit.
func tracked(ctx context.Context, root, commit string) (map[string]Change, error) {
	noFilters, err := filtersOff(ctx, root)
	if err != nil {
		return nil, err
	}
	// Each option turns off something in the user's or the repo's config that can run a command, hide a
	// change or alter the output. --text is for a .gitattributes that calls the code binary.
	diff := slices.Concat(noFilters, []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-relative", "--text",
		"--find-renames", "--ignore-submodules=all", "--src-prefix=a/", "--dst-prefix=b/"})
	names, err := run(ctx, root, slices.Concat(diff, []string{"--name-only", "-z", "--diff-filter=d", "--end-of-options", commit, "--"})...)
	if err != nil {
		return nil, err
	}
	changes := map[string]Change{}
	for name := range strings.SplitSeq(string(names), "\x00") {
		if name != "" {
			changes[name] = Change{}
		}
	}

	patch, err := run(ctx, root, slices.Concat(diff, []string{"--unified=0", "--inter-hunk-context=0", "--end-of-options", commit, "--"})...)
	if err != nil {
		return nil, err
	}
	return changes, parsePatch(patch, changes)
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
	from, to       int // as in Change
	removed, added int
	nolint         bool // one was removed
}

func newHunk(line string) (hunk, error) {
	m := hunkHeader.FindStringSubmatch(line)
	if m == nil {
		return hunk{}, fmt.Errorf("git diff: can't read %q", line)
	}
	start, _ := strconv.Atoi(m[2])
	h := hunk{removed: lineCount(m[1]), added: lineCount(m[3])}
	h.from, h.to = 2*start, 2*(start+h.added-1)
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
	c.ranges = append(c.ranges, [2]int{h.from, h.to})
	if h.nolint {
		c.nolints = append(c.nolints, h.from)
	}
	return c
}

// read takes one line of the hunk. Any line that doesn't belong there is an error.
func (h *hunk) read(line string) error {
	switch {
	case h.removed > 0 && strings.HasPrefix(line, "-"):
		h.removed--
		h.readRemoved(strings.TrimSpace(line[1:]))
	case h.added > 0 && strings.HasPrefix(line, "+"):
		h.added--
	case !strings.HasPrefix(line, `\`): // no newline at end of file
		return errors.New("git diff: unexpected line in a hunk")
	}
	return nil
}

const endOfFile = math.MaxInt32

var (
	nolintComment  = regexp.MustCompile(`^/[/ ]*nolint\b`)
	disableComment = regexp.MustCompile(`^//\s*revive:disable(:|\s|$)`)
)

// readRemoved looks for comments, as without them something else may no longer be accepted.
func (h *hunk) readRemoved(line string) {
	if nolintComment.MatchString(line) {
		h.nolint = true
	}
	// The last line can be the //nolint of what is on the next one.
	if h.removed == 0 && strings.HasPrefix(line, "//") {
		h.to = max(h.to, h.to/2*2+2)
	}
	if disableComment.MatchString(line) { // it was for the rest of the file
		h.to = endOfFile
	}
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
		file, err = patchName(line[len("+++ "):], changes)
	case strings.HasPrefix(line, "@@"):
		h, err = newHunk(line)
	case strings.HasPrefix(line, "* Unmerged path"):
		err = errors.New("git diff: there are files with merge conflicts")
	}
	return file, h, err
}

// patchName reads the name after +++. Git puts quotes around unusual names, and a tab after those with spaces.
func patchName(s string, changes map[string]Change) (string, error) {
	s = strings.TrimSuffix(s, "\t")
	if s == "/dev/null" {
		return s, nil
	}
	if strings.HasPrefix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return "", fmt.Errorf("git diff: can't read the file name %s", s)
		}
		s = unquoted
	}
	name, ok := strings.CutPrefix(s, "b/")
	if _, known := changes[name]; !ok || !known {
		return "", fmt.Errorf("git diff: unexpected file %q", s)
	}
	return name, nil
}

func run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	// GIT_DIFF_OPTS wins over --unified. Without optional locks, git doesn't write to the index. A partial clone
	// would download what is missing, and pejla makes no network calls.
	cmd.Env = append(os.Environ(), "GIT_DIFF_OPTS=", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
