package git

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
)

// Commit is what HEAD points at. What is on disk makes no difference.
type Commit struct {
	Root  string // of the repo
	ID    string
	Time  time.Time // the committer date
	Files []CommitFile
}

type CommitFile struct {
	Name   string
	Object string
	Link   bool // a symbolic link
}

// Head gives the last commit in the repo that dir is in, with every file that has one of the suffixes. Submodules are other
// repos, so they are left out. A shallow clone is an error, as Churn would count too little.
func Head(ctx context.Context, dir string, suffixes ...string) (*Commit, error) {
	root, err := rootOf(ctx, dir)
	if err != nil {
		return nil, err
	}
	shallow, err := run(ctx, root, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(shallow)) != "false" {
		return nil, errors.New("the clone doesn't have all history, which is needed to count how often files change. In GitHub's checkout, set fetch-depth: 0")
	}
	out, err := run(ctx, root, "log", "-1", "--no-show-signature", "--no-color", "--format=%H %ct", "--end-of-options", "HEAD")
	if err != nil {
		return nil, err
	}
	id, seconds, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("git log: can't read %q", out)
	}
	tree, err := run(ctx, root, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", id)
	if err != nil {
		return nil, err
	}
	files, err := parseTree(string(tree), suffixes)
	return &Commit{Root: root, ID: id, Time: time.Unix(unix, 0).UTC(), Files: files}, err
}

// Read gives the content of one file in the commit, or nothing if it isn't there. A symbolic link is an error.
func (c *Commit) Read(ctx context.Context, name string) ([]byte, error) {
	tree, err := run(ctx, c.Root, "ls-tree", "-z", "--full-tree", "--end-of-options", c.ID, "--", name)
	if err != nil {
		return nil, err
	}
	found, err := parseTree(string(tree), []string{name})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	if found[0].Link {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	codes, err := Read(ctx, c.Root, []string{found[0].Object})
	if err != nil {
		return nil, err
	}
	return codes[0], nil
}

func parseTree(tree string, suffixes []string) ([]CommitFile, error) {
	var files []CommitFile
	for entry := range strings.SplitSeq(strings.TrimSuffix(tree, "\x00"), "\x00") {
		if entry == "" { // the commit has no files
			continue
		}
		info, name, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(info) // mode, type and object
		if name == "" || len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree: can't read %q", entry)
		}
		if fields[1] == "blob" && hasSuffix(name, suffixes) {
			files = append(files, CommitFile{Name: name, Object: fields[2], Link: fields[0] == "120000"})
		}
	}
	return files, nil
}

func hasSuffix(name string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// months is how many Churn counts, with the one that now is in.
const months = 12

// Churn gives how many commits touched each of the files, for each month. A merged branch counts as one commit, and a renamed
// file keeps its count, unless one commit moved and edited more than 10,000 files. Months are in UTC, and those without commits
// are left out.
func (c *Commit) Churn(ctx context.Context, files []string, now time.Time) (map[string]map[string]int, error) {
	now = now.UTC()
	// git reads "<date> - 1 year" as something else, so the date is worked out here.
	start := time.Date(now.Year(), now.Month()-(months-1), 1, 0, 0, 0, 0, time.UTC)
	// --since stops at the first older commit, also when newer ones come after it, as dates can be in any order.
	out, err := run(ctx, c.Root, "-c", "log.showRoot=true", "log", "-z", "--first-parent", "--diff-merges=first-parent",
		"--since-as-filter="+start.Format(time.RFC3339), "--name-status", "--find-renames", "-l10000", "--format=format:%x00%ct",
		"--no-show-signature", "--no-color", "--no-notes", "--no-ext-diff", "--no-textconv", "--no-relative", "--ignore-submodules=all",
		"--end-of-options", c.ID)
	if err != nil {
		return nil, err
	}
	commits, err := parseLog(string(out))
	if err != nil {
		return nil, err
	}
	return countCommits(commits, files, now), nil
}

// logged is a commit with the files that it touched. Those that it renamed have their new name as the key and the old one as
// the value. For the others both are the same.
type logged struct {
	time  time.Time
	files map[string]string
}

// parseLog reads the time of each commit, and then a status and a name for each file, or two names if it was renamed.
// The time and the first status are in one field, with a newline between them. There are empty fields between commits.
func parseLog(out string) ([]logged, error) {
	var commits []logged
	fields := strings.Split(out, "\x00")
	for len(fields) > 0 {
		field := fields[0]
		fields = fields[1:]
		seconds, status, _ := strings.Cut(field, "\n")
		if unix, err := strconv.ParseInt(seconds, 10, 64); err == nil {
			commits = append(commits, logged{time.Unix(unix, 0).UTC(), map[string]string{}})
			field = status
		}
		if field == "" {
			continue
		}
		if len(commits) == 0 {
			return nil, errors.New("git log: a file without a commit")
		}
		names := namesAfter(field)
		if names == 0 {
			return nil, fmt.Errorf("git log: can't read %q", field)
		}
		if len(fields) < names || fields[names-1] == "" {
			return nil, fmt.Errorf("git log: no name after %q", field)
		}
		commits[len(commits)-1].files[fields[names-1]] = fields[0]
		fields = fields[names:]
	}
	return commits, nil
}

// namesAfter gives how many names come after a status, or 0 for one that we don't know.
func namesAfter(status string) int {
	switch status[0] {
	case 'A', 'M', 'D', 'T':
		return 1
	case 'R':
		return 2
	}
	return 0
}

// countCommits goes from the newest commit to the oldest, and follows each file back to the names it had.
func countCommits(commits []logged, files []string, now time.Time) map[string]map[string]int {
	counts := map[string]map[string]int{}
	current := map[string]string{} // from the name at that time to the name now
	for _, name := range files {
		counts[name] = map[string]int{}
		current[name] = name
	}
	for _, commit := range commits {
		month := commit.time
		if month.After(now) { // from a computer with the wrong time
			month = now
		}
		before := map[string]string{}
		for name, old := range commit.files {
			file, ours := current[name]
			if !ours {
				continue
			}
			counts[file][month.Format("2006-01")]++
			if old != name {
				delete(current, name)
				before[old] = file
			}
		}
		maps.Copy(current, before)
	}
	maps.DeleteFunc(counts, func(_ string, byMonth map[string]int) bool { return len(byMonth) == 0 })
	return counts
}
