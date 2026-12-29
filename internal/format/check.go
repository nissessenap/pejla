package format

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Month is how a month is written in Churn, for time.Format.
const Month = "2006-01"

// FirstMonth is when the months that count start: the one that now is in, in UTC, and the 11 before it.
func FirstMonth(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, time.UTC)
}

// functionRules are those that a function can have a value for.
var functionRules = []string{Complexity, Cognitive, Nesting, Arguments, Length, Conditional}

var rules = append([]string{FileLength, Copy, Similar}, functionRules...)

// These are far more than any repo has, as prometheus has about 30,000 objects and 600,000 tokens.
const (
	maxObjects = 1_000_000
	maxTokens  = 10_000_000 // names, values and brackets
	maxPath    = 2000       // bytes. Postgres can't have much longer ones in an index
	maxName    = 200        // bytes, of a person
	maxCommits = 1_000_000  // that touch a file in a month, that a person made to it, or that touch two files
)

// checkSize looks at the text one token at a time. An empty object or a null takes a lot more space in memory than in the text,
// so without this a small report could use all of it.
func checkSize(text []byte) error {
	in := json.NewDecoder(bytes.NewReader(text))
	objects := 0
	for tokens := 0; ; tokens++ {
		token, err := in.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if token == nil {
			return errors.New("null is not allowed in a report")
		}
		if token == json.Delim('{') {
			objects++
		}
		if objects > maxObjects || tokens > maxTokens {
			return errors.New("the report has too many functions, problems and files")
		}
	}
}

// Parse gives the document, if it follows the format and has nothing more. So that code isn't sent by mistake, a field that
// isn't in the format is an error.
func Parse(text []byte) (*Document, error) {
	if err := checkSize(text); err != nil {
		return nil, err
	}
	// First only the version, as another one can have other fields.
	var version struct{ Report *struct{ Format int } }
	if err := json.Unmarshal(text, &version); err != nil {
		return nil, err
	}
	if version.Report != nil && version.Report.Format != Version {
		return nil, fmt.Errorf("the report has format %d, and this server knows only %d. Use the same version of pejla in the repo and for the server", version.Report.Format, Version)
	}
	in := json.NewDecoder(bytes.NewReader(text))
	in.DisallowUnknownFields()
	var document Document
	if err := in.Decode(&document); err != nil {
		return nil, err
	}
	return &document, document.Check()
}

// linter is a name or a version, such as 0.0.0-20261227204606-2182cfd75427+dirty or (devel).
var linter = regexp.MustCompile(`^[0-9A-Za-z._+()-]{1,100}$`)

// address is what looks like an email address, which must not be sent.
var address = regexp.MustCompile(`[^\s@]@\S`)

var commitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Check gives an error if something in the document breaks the format, or if it isn't complete.
func (d *Document) Check() error {
	if !commitID.MatchString(d.Commit) {
		return errors.New("commit is not the ID of a commit")
	}
	if d.Time.IsZero() {
		return errors.New("time is missing")
	}
	if d.Report == nil || d.Churn == nil {
		return errors.New("report or churn is missing")
	}
	c := checker{functions: map[at]string{}, files: map[string]bool{}}
	if err := c.report(d.Report); err != nil {
		return err
	}
	if err := c.churn(d.Churn); err != nil {
		return err
	}
	if err := c.people(d.People); err != nil {
		return err
	}
	return c.together(d.Together)
}

// at is where a function starts, which no other one does.
type at struct {
	file         string
	line, column int
}

type checker struct {
	functions map[at]string   // their names
	files     map[string]bool // those with functions or problems
}

func (c *checker) report(r *Report) error {
	// A missing list could be a mistake that looks healthy.
	if slices.Contains([]bool{r.Linters == nil, r.Limits == nil, r.Functions == nil, r.Problems == nil, r.Skipped == nil}, true) {
		return errors.New("linters, limits, functions, problems or skipped is missing")
	}
	for _, l := range r.Linters {
		if !linter.MatchString(l.Name) || !linter.MatchString(l.Version) {
			return fmt.Errorf("%q %q is not a linter and its version", l.Name, l.Version)
		}
	}
	if err := checkLimits(r.Limits); err != nil {
		return err
	}
	return errors.Join(first(r.Functions, c.function), first(r.Problems, c.problem), first(r.Skipped, checkSkipped))
}

// first gives the first error.
func first[T any](all []T, check func(T) error) error {
	for _, v := range all {
		if err := check(v); err != nil {
			return err
		}
	}
	return nil
}

func checkLimits(all []Limit) error {
	type key struct{ rule, language string }
	seen := map[key]bool{}
	for _, l := range all {
		if err := checkLimit(l); err != nil {
			return err
		}
		if seen[key{l.Rule, l.Language}] {
			return fmt.Errorf("limits has %s twice for the language %q", l.Rule, l.Language)
		}
		seen[key{l.Rule, l.Language}] = true
	}
	return nil
}

func checkLimit(l Limit) error {
	if !slices.Contains(rules, l.Rule) {
		return fmt.Errorf("unknown rule %q for a limit", l.Rule)
	}
	forAll := l.Language == ""
	if forAll != ComparesPlaces(l.Rule) || !forAll && !linter.MatchString(l.Language) {
		return fmt.Errorf("the limit for %s can't be for the language %q", l.Rule, l.Language)
	}
	if min(l.Value, l.Default) < 1 || l.Value == l.Default {
		return fmt.Errorf("the limit for %s is %d, and the default %d", l.Rule, l.Value, l.Default)
	}
	return nil
}

func (c *checker) function(f Function) error {
	if f.Parameters == nil || f.Values == nil {
		return fmt.Errorf("a function in %q has no parameters or values, which can be empty but not left out", f.File)
	}
	if err := checkLines(f.File, f.FirstLine, f.Column, f.LastLine); err != nil {
		return err
	}
	if err := checkText(append([]string{f.Name}, f.Parameters...)...); err != nil {
		return err
	}
	if f.Commits < 0 || f.Commits > maxCommits {
		return fmt.Errorf("a function in %q has %d commits", f.File, f.Commits)
	}
	start := at{f.File, f.FirstLine, f.Column}
	if _, found := c.functions[start]; found {
		return fmt.Errorf("two functions start at %s:%d:%d", f.File, f.FirstLine, f.Column)
	}
	c.functions[start] = f.Name
	c.files[f.File] = true
	return checkValues(f.Values)
}

func checkValues(values map[string]int) error {
	for rule, value := range values {
		if !slices.Contains(functionRules, rule) {
			return fmt.Errorf("unknown value %q for a function", rule)
		}
		if value < 0 {
			return fmt.Errorf("%s is below 0 for a function", rule)
		}
	}
	return nil
}

func (c *checker) problem(p Problem) error {
	if len(p.Places) == 0 {
		return errors.New("a problem has no places")
	}
	if !slices.Contains(rules, p.Rule) {
		return fmt.Errorf("unknown rule %q", p.Rule)
	}
	if p.Limit < 1 || p.Value < p.Limit {
		return fmt.Errorf("a problem with %s in %s has value %d and limit %d", p.Rule, p.Places[0].File, p.Value, p.Limit)
	}
	if one := len(p.Places) == 1; one == ComparesPlaces(p.Rule) {
		return fmt.Errorf("a problem with %s can't have %d places", p.Rule, len(p.Places))
	}
	if !linter.MatchString(p.Linter) {
		return fmt.Errorf("%q is not a linter", p.Linter)
	}
	return first(p.Places, c.place)
}

func (c *checker) place(p Place) error {
	if err := checkLines(p.File, p.FirstLine, p.Column, p.LastLine); err != nil {
		return err
	}
	if p.Line != 0 && (p.Line < p.FirstLine || p.Line > p.LastLine) {
		return fmt.Errorf("line %d is outside the place in %s", p.Line, p.File)
	}
	if p.Function != nil && !c.isListed(p) {
		return fmt.Errorf("a problem is in a function that is not in the list, at %s:%d", p.File, p.FirstLine)
	}
	c.files[p.File] = true
	if p.Accepted != nil {
		return checkText(p.Accepted.Reason)
	}
	return nil
}

func (c *checker) isListed(p Place) bool {
	name, found := c.functions[at{p.File, p.FirstLine, p.Column}]
	return found && name == *p.Function
}

func checkSkipped(s Skipped) error {
	switch s.Reason {
	case Generated, Excluded:
		return checkFile(s.File)
	case Broken:
		return errors.New("a file is broken, so the report is not complete")
	}
	return fmt.Errorf("unknown reason %q for skipping a file", s.Reason)
}

func (c *checker) churn(all []Churn) error {
	seen := map[string]bool{}
	for _, churn := range all {
		if !c.files[churn.File] || seen[churn.File] {
			return fmt.Errorf("churn has %q twice, or it is not in the report", churn.File)
		}
		seen[churn.File] = true
		for month, commits := range churn.Commits {
			if _, err := time.Parse(Month, month); err != nil || commits < 1 || commits > maxCommits {
				return fmt.Errorf("churn for %q has %d commits in %q", churn.File, commits, month)
			}
		}
	}
	return nil
}

func (c *checker) people(all []People) error {
	seen := map[string]bool{}
	for _, people := range all {
		if !c.files[people.File] || seen[people.File] {
			return fmt.Errorf("people has %q twice, or it is not in the report", people.File)
		}
		seen[people.File] = true
		for name, commits := range people.Commits {
			if err := checkPerson(name, commits); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *checker) together(all []Together) error {
	if len(all) > MostTogether {
		return fmt.Errorf("together has %d pairs of files, and at most %d are allowed", len(all), MostTogether)
	}
	seen := map[[2]string]bool{}
	for _, t := range all {
		pair, err := c.pair(t)
		if err != nil {
			return err
		}
		if seen[pair] {
			return fmt.Errorf("together has %q twice", t.Files)
		}
		seen[pair] = true
	}
	return nil
}

func (c *checker) pair(t Together) (pair [2]string, err error) {
	if len(t.Files) != 2 || t.Files[0] >= t.Files[1] {
		return pair, fmt.Errorf("together has %q, which is not two files in order", t.Files)
	}
	for _, file := range t.Files {
		if !c.files[file] {
			return pair, fmt.Errorf("together has %q, which is not in the report", file)
		}
	}
	if t.Commits < LeastTogether || t.Commits > maxCommits {
		return pair, fmt.Errorf("together has %d commits for %q", t.Commits, t.Files)
	}
	return [2]string(t.Files), nil
}

func checkPerson(name string, commits int) error {
	if name == "" || len(name) > maxName {
		return fmt.Errorf("the name of a person has %d bytes, and not 1 to %d", len(name), maxName)
	}
	if commits < 1 || commits > maxCommits {
		return fmt.Errorf("a person has %d commits", commits)
	}
	if address.MatchString(name) {
		return errors.New("a person has an email address as the name")
	}
	return checkText(name)
}

func checkLines(file string, firstLine, column, lastLine int) error {
	if min(firstLine, column) < 1 || lastLine < firstLine {
		return fmt.Errorf("wrong lines or column in %q", file)
	}
	return checkFile(file)
}

func checkFile(name string) error {
	if len(name) > maxPath {
		return fmt.Errorf("the path %q... is longer than %d bytes", name[:100], maxPath)
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("the name of the file %q is not in UTF-8, so it can't be in a report", name)
	}
	if name == "." || !fs.ValidPath(name) {
		return fmt.Errorf("%q is not a path from the root of the repo", name)
	}
	return checkText(name)
}

// checkText refuses what Postgres can't store.
func checkText(all ...string) error {
	for _, s := range all {
		if strings.Contains(s, "\x00") {
			return errors.New("a text has a zero byte in it")
		}
	}
	return nil
}
