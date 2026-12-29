package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Lines are the first and the last of a function.
type Lines struct{ First, Last int }

// Touched gives how many commits on main changed any of those lines, in the order that they are given for each file. The
// months and renames are as in Main. The lines are followed back through each commit, until the one that added them. Code that
// was moved is new where it is now.
func (c *Commit) Touched(ctx context.Context, files map[string][]Lines, now time.Time) (map[string][]int, error) {
	counts := map[string][]int{}
	current := map[string]*followed{} // by the name at that time
	for name, lines := range files {
		counts[name] = make([]int, len(lines))
		current[name] = &followed{counts[name], slices.Clone(lines)}
	}
	if len(files) == 0 {
		return counts, nil
	}
	// A commit that --since-as-filter leaves out can have moved the lines of older ones. Then a count can be a little wrong. It
	// only happens when a commit on main has a much older date than the one before it.
	args := []string{
		"-c", "log.showRoot=true", "log", "--first-parent", "--diff-merges=first-parent", "--since-as-filter=" + start(now.UTC()).Format(time.RFC3339),
		"--format=format:%x00", "--patch", "--unified=0", "--inter-hunk-context=0", "--indent-heuristic", "--text", "--find-renames", "-l10000",
		"--src-prefix=a/", "--dst-prefix=b/", "--no-show-signature", "--no-color", "--no-notes", "--no-ext-diff", "--no-textconv", "--no-relative",
		"--ignore-submodules=all", "--end-of-options", c.ID, "--",
	}
	args = append(args, patterns(append(formerly, c.suffixes...))...)
	err := stream(command(ctx, c.Root, args...), func(out io.Reader) error {
		return readPatches(out, func(commit []patch) { back(current, commit) })
	})
	return counts, err
}

// formerly are the suffixes that files can have had before they were renamed to one that we measure.
var formerly = []string{".js", ".jsx", ".mjs", ".cjs"}

// followed is the functions of a file, as far back as we have come.
type followed struct {
	counts []int
	lines  []Lines // where they were then. A Last of 0 is for one that wasn't there yet
}

// back goes past one commit.
func back(current map[string]*followed, commit []patch) {
	before := map[string]*followed{}
	for _, p := range commit {
		f := current[p.name]
		if f == nil {
			continue
		}
		for i, at := range f.lines {
			if at.Last > 0 && p.Touches(at.First, at.Last) {
				f.counts[i]++
			}
			f.lines[i] = p.linesBefore(at)
		}
		if p.was != p.name { // renamed, or new and then it wasn't there
			delete(current, p.name)
			before[p.was] = f
		}
	}
	delete(before, "")
	maps.Copy(current, before)
}

// patch is what a commit did to one file.
type patch struct {
	Change
	name, was string // was is empty for a new file, and name for one that was removed
}

// linesBefore gives where a function was, as well as that can be known. If its first or last lines were replaced, it is taken to
// have started or ended as far into what was there instead.
func (p patch) linesBefore(at Lines) Lines {
	before := Lines{p.firstBefore(at.First), p.lastBefore(at.Last)}
	if at.Last == 0 || before.Last < before.First {
		return Lines{}
	}
	return before
}

func (p patch) firstBefore(line int) int {
	longer := 0 // how much, from the blocks above
	for _, b := range p.blocks {
		if b.from > 2*line {
			break
		}
		if b.to >= 2*line { // the line is in the block
			added := b.to/2 - b.from/2 + 1
			return b.from/2 - longer + min(line-b.from/2, added-b.longer)
		}
		longer += b.longer
	}
	return line - longer
}

func (p patch) lastBefore(line int) int {
	longer := 0
	for _, b := range p.blocks {
		if b.from > 2*line {
			break
		}
		if b.to >= 2*line {
			added := b.to/2 - b.from/2 + 1
			removed := added - b.longer
			// Counted from the top, as code can have been added below it, or from the bottom, as the function can be shorter now.
			fromTop, fromBottom := min(line-b.from/2+1, removed), removed-(b.to/2-line)
			return b.from/2 - longer + max(fromTop, fromBottom) - 1
		}
		longer += b.longer
	}
	return line - longer
}

// stream lets read have the output while git writes it, as all patches of a year can be large.
func stream(cmd *exec.Cmd, read func(io.Reader) error) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git: %w", err)
	}
	failed := read(out)
	if failed != nil {
		_ = out.Close() // git stops when nobody reads
	}
	if err := cmd.Wait(); err != nil && failed == nil {
		message := strings.TrimSpace(stderr.String())
		if strings.Contains(message, "promisor") {
			message = "the clone doesn't have all versions of the files, which are needed to count how often functions change. In GitHub's checkout, remove filter. " + message
		}
		return fmt.Errorf("git: %w: %s", err, message)
	}
	return failed
}

// readPatches calls done for each commit, the newest first.
func readPatches(out io.Reader, done func([]patch)) error {
	in := bufio.NewReader(out) // and not a Scanner, as that has a limit for how long a line can be
	r := patchReader{done: done}
	for {
		line, err := in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if line == "" {
			break
		}
		if err := r.read(strings.TrimSuffix(line, "\n")); err != nil {
			return err
		}
	}
	if r.open() {
		return errors.New("git log: the output ends too early")
	}
	done(r.commit)
	return nil
}

type patchReader struct {
	hunk
	commit []patch // the last one is being read
	done   func([]patch)
}

func (r *patchReader) read(line string) error {
	if r.open() {
		err := r.hunk.read(line)
		if !r.open() {
			last := &r.commit[len(r.commit)-1]
			last.Change = last.with(r.hunk)
		}
		return err
	}
	switch {
	case line == "\x00": // before each commit
		r.done(r.commit)
		r.commit = nil
	case strings.HasPrefix(line, "diff --git "):
		r.commit = append(r.commit, patch{})
	case len(r.commit) > 0:
		return r.header(line, &r.commit[len(r.commit)-1])
	case line != "":
		return fmt.Errorf("git log: can't read %q", line)
	}
	return nil
}

// header reads a line that is outside the hunks.
func (r *patchReader) header(line string, p *patch) (err error) {
	if strings.HasPrefix(line, "@@") {
		r.hunk, err = newHunk(line)
		return err
	}
	for _, header := range []struct {
		start, prefix string
		name          *string
	}{{"--- ", "a/", &p.was}, {"+++ ", "b/", &p.name}, {"rename from ", "", &p.was}, {"rename to ", "", &p.name}} {
		if rest, ok := strings.CutPrefix(line, header.start); ok {
			*header.name, err = headerName(rest, header.prefix)
			return err
		}
	}
	return nil
}

// headerName gives an empty name for /dev/null. Git puts quotes around unusual names, and a tab after those with spaces.
func headerName(s, prefix string) (string, error) {
	s = strings.TrimSuffix(s, "\t")
	if prefix != "" && s == "/dev/null" {
		return "", nil
	}
	if strings.HasPrefix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return "", fmt.Errorf("git log: can't read the file name %s", s)
		}
		s = unquoted
	}
	name, ok := strings.CutPrefix(s, prefix)
	if !ok {
		return "", fmt.Errorf("git log: unexpected file %q", s)
	}
	return name, nil
}
