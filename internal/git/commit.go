package git

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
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

	suffixes []string // that Files have
}

type CommitFile struct {
	Name   string
	Object string
	Link   bool // a symbolic link
}

// Head gives the last commit in the repo that dir is in, with every file that has one of the suffixes. Submodules are other
// repos, so they are left out. A shallow clone is an error, as Main would count too little.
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
	return &Commit{Root: root, ID: id, Time: time.Unix(unix, 0).UTC(), Files: files, suffixes: suffixes}, err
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

// months is how many Main counts, with the one that now is in.
const months = 12

// start is the first moment that counts. git reads "<date> - 1 year" as something else, so the date is worked out here.
func start(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month()-(months-1), 1, 0, 0, 0, 0, time.UTC)
}

// Main is the commits on main that touched some files, with the newest first. A merged branch is one commit.
type Main []touched

type touched struct {
	month string   // in UTC
	files []string // by their names now
}

// Main gives the commits from the months that count, and which of the files each touched. A renamed file is followed, unless one
// commit moved and edited more than 10,000 files.
func (c *Commit) Main(ctx context.Context, files []string, now time.Time) (Main, error) {
	now = now.UTC()
	commits, err := c.log(ctx, now, "--first-parent", "--diff-merges=first-parent")
	if err != nil {
		return nil, err
	}
	var main Main
	follow(commits, files, nil, func(files []string, commit logged) {
		month := commit.time
		if month.After(now) { // from a computer with the wrong time
			month = now
		}
		main = append(main, touched{month.Format("2006-01"), files})
	})
	return main, nil
}

// Churn gives how many commits touched each file, for each month. Months without commits are left out.
func (m Main) Churn() map[string]map[string]int {
	counts := map[string]map[string]int{}
	for _, commit := range m {
		for _, file := range commit.files {
			count(counts, file, commit.month)
		}
	}
	return counts
}

// Pair is two files, in the order of their names.
type Pair [2]string

// largeCommit is how many files make a commit say nothing about which of them belong together, as when all are reformatted.
const largeCommit = 30

// Together gives how many commits touched both files, for each pair among those that keep accepts. A commit with more than 30 of
// those files is left out.
func (m Main) Together(keep func(file string) bool) map[Pair]int {
	pairs := map[Pair]int{}
	for _, commit := range m {
		var files []string
		for _, file := range commit.files {
			if keep(file) {
				files = append(files, file)
			}
		}
		if len(files) > largeCommit {
			continue
		}
		slices.Sort(files)
		for i, a := range files {
			for _, b := range files[i+1:] {
				pairs[Pair{a, b}]++
			}
		}
	}
	return pairs
}

// People gives how many commits each person made to each of the files, in the same months as Main, by the author's name. Each
// commit inside a merged branch counts, as the one who merged it may not have written it. Bots are left out. The same email
// address is one person, who gets the name of the latest commit. git takes names from .mailmap, but the one on disk.
func (c *Commit) People(ctx context.Context, files []string, now time.Time) (map[string]map[string]int, error) {
	commits, err := c.log(ctx, now.UTC(), "--no-merges", "--topo-order")
	if err != nil {
		return nil, err
	}
	names := latestNames(commits)
	// A branch can change a file by its old name after it was renamed on main, so all old names must be known first.
	old := follow(commits, files, nil, func([]string, logged) {})
	counts := map[string]map[string]int{}
	follow(commits, files, old, func(files []string, commit logged) {
		if !commit.isPerson() {
			return
		}
		for _, file := range files {
			count(counts, file, names[commit.who()])
		}
	})
	return counts, nil
}

func (l logged) isPerson() bool {
	return l.name != "" && !strings.HasSuffix(l.name, "[bot]")
}

// who is the same for all commits by one person.
func (l logged) who() string {
	if l.email == "" {
		return l.name
	}
	return "<" + l.email // which no name has in it
}

func latestNames(commits []logged) map[string]string {
	names, latest := map[string]string{}, map[string]time.Time{}
	for _, c := range commits {
		if who := c.who(); c.isPerson() && c.time.After(latest[who]) {
			names[who], latest[who] = c.name, c.time
		}
	}
	return names
}

func count(counts map[string]map[string]int, file, by string) {
	if counts[file] == nil {
		counts[file] = map[string]int{}
	}
	counts[file][by]++
}

// log gives the commits since the start, with the newest first.
func (c *Commit) log(ctx context.Context, now time.Time, which ...string) ([]logged, error) {
	args := append([]string{"-c", "log.showRoot=true", "log", "-z"}, which...)
	out, err := run(ctx, c.Root, append(args,
		// --since stops at the first older commit, also when newer ones come after it, as dates can be in any order.
		"--since-as-filter="+start(now).Format(time.RFC3339), "--name-status", "--find-renames", "-l10000", "--format=format:%x00%ct<%aN<%aE",
		"--encoding=UTF-8", "--no-show-signature", "--no-color", "--no-notes", "--no-ext-diff", "--no-textconv", "--no-relative", "--ignore-submodules=all",
		"--end-of-options", c.ID)...)
	if err != nil {
		return nil, err
	}
	return parseLog(string(out))
}

// logged is a commit with the files that it touched. Those that it renamed have their new name as the key and the old one as
// the value. For the others both are the same.
type logged struct {
	time  time.Time
	email string // of the author. It never leaves this package
	name  string
	files map[string]string
}

// parseLog reads the time and the author of each commit, and then a status and a name for each file, or two names if it was renamed.
// The author and the first status are in one field, with a newline between them. There are empty fields between commits.
func parseLog(out string) ([]logged, error) {
	var commits []logged
	fields := strings.Split(out, "\x00")
	for len(fields) > 0 {
		field := fields[0]
		fields = fields[1:]
		head, status, _ := strings.Cut(field, "\n")
		if commit, ok := parseHead(head); ok {
			commits = append(commits, commit)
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

// address is what looks like an email address.
var address = regexp.MustCompile(`([^\s@]+)@\S+`)

// parseHead reads the time, name and email address. Only the last can have a < in it. Some have an address as their name, and
// then only what is before the @ is kept.
func parseHead(head string) (logged, bool) {
	parts := strings.SplitN(head, "<", 3)
	unix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || len(parts) < 3 {
		return logged{}, false
	}
	name := address.ReplaceAllString(strings.ToValidUTF8(parts[1], ""), "$1")
	name = strings.TrimSpace(strings.ToValidUTF8(name[:min(len(name), 200)], "")) // the most that the format allows
	if name == "%aN" {                                                            // git writes that when the commit is broken
		name = ""
	}
	return logged{time: time.Unix(unix, 0).UTC(), email: strings.ToLower(parts[2]), name: name, files: map[string]string{}}, true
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

// follow goes from the newest commit to the oldest, and follows each file back to the names it had. For each commit that touched
// some of them it calls touched with their names now. A name that no file had at that time is looked for in old. All names that they had before are returned.
func follow(commits []logged, files []string, old map[string]string, touched func(files []string, commit logged)) map[string]string {
	all := map[string]string{}
	current := map[string]string{} // from the name at that time to the name now
	for _, name := range files {
		current[name] = name
	}
	for _, commit := range commits {
		before := map[string]string{}
		var found []string
		for name, was := range commit.files {
			file, ours := current[name]
			if !ours {
				file, ours = old[name]
			}
			if !ours {
				continue
			}
			found = append(found, file)
			if was != name {
				delete(current, name)
				before[was] = file
			}
		}
		if len(found) > 0 {
			touched(found, commit)
		}
		maps.Copy(current, before)
		maps.Copy(all, before)
	}
	return all
}
