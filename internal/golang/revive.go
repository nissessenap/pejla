package golang

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	goversion "github.com/hashicorp/go-version"
	"github.com/mgechev/revive/lint"
	"github.com/mgechev/revive/rule"

	"github.com/NissesSenap/pejla/internal/format"
)

// reviveRule is what one of our rules is called in revive, and how to read the value, which is only in its texts.
type reviveRule struct {
	name  string
	value *regexp.Regexp
}

var reviveRules = map[string]reviveRule{
	format.Complexity: {"cyclomatic", regexp.MustCompile(`has cyclomatic complexity (\d+) \(`)},
	format.Cognitive:  {"cognitive-complexity", regexp.MustCompile(`has cognitive complexity (\d+) \(`)},
	format.Arguments:  {"argument-limit", regexp.MustCompile(`but got (\d+)$`)},
	format.Length:     {"function-length", regexp.MustCompile(`number of lines .* but got (\d+)$`)},
	format.FileLength: {"file-length-limit", regexp.MustCompile(`file length is (\d+) lines`)},
	// We take revive's count as it is, where each else if is one level deeper.
	format.Nesting: {"max-control-nesting", regexp.MustCompile(`nesting exceeds (\d+)$`)},
}

// hit is one value that was measured, and where.
type hit struct {
	rule          string
	value         int
	offset        int
	line, endLine int  // what a //nolint has to cover to accept it
	last          int  // the last line, as revive's own comments can be further down
	ours          bool // not from revive, so its own comments say nothing about it
}

// linters gives the version of revive from go.mod, and our own for what we count.
func linters() ([]format.Linter, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/mgechev/revive" {
				return []format.Linter{
					{Name: "revive", Version: strings.TrimPrefix(dep.Version, "v")},
					{Name: "pejla", Version: strings.TrimPrefix(info.Main.Version, "v")},
				}, nil
			}
		}
	}
	return nil, errors.New("pejla was built without the version of revive")
}

// addRevive runs revive, and gives the sources with all their values. revive reads copies of the files, in which its own
// comments and //line do nothing, and then those with such comments once more with them on, to see what they hide.
// If a hit doesn't fit in its file, that file is not in all, but in broken, with the reason.
func addRevive(sources []*source) (all []*measured, broken map[string]error, err error) {
	hits, err := runRevive(sources, false)
	if err != nil {
		return nil, nil, err
	}
	notHidden, err := findNotHidden(sources)
	if err != nil {
		return nil, nil, err
	}
	broken = map[string]error{}
	for i, s := range sources {
		m := &measured{source: s, hits: map[*span][]hit{}, notHidden: notHidden[s]}
		if err := m.assign(slices.Concat(s.own, hits[i])); err != nil {
			broken[s.file] = err
			continue
		}
		all = append(all, m)
	}
	return all, broken, nil
}

// findNotHidden gives what revive says when its own comments work, for the sources that have any.
func findNotHidden(sources []*source) (map[*source]map[hit]bool, error) {
	commented := slices.DeleteFunc(slices.Clone(sources), func(s *source) bool { return len(s.directives) == 0 })
	hits, err := runRevive(commented, true)
	if err != nil {
		return nil, err
	}
	notHidden := map[*source]map[hit]bool{}
	for i, s := range commented {
		notHidden[s] = map[hit]bool{}
		for _, h := range hits[i] {
			notHidden[s][h] = true
		}
	}
	return notHidden, nil
}

// assign ties each hit to the function it is in.
func (m *measured) assign(hits []hit) error {
	for _, h := range hits {
		sp := m.spanAt(h.offset)
		switch {
		case h.rule == format.FileLength:
			sp = m.whole
		case sp == nil && h.ours: // a condition can be outside the functions
			sp = m.whole
		case sp == nil:
			return fmt.Errorf("%s:%d: revive reported %s outside any function", m.file, h.line, h.rule)
		}
		m.hits[sp] = append(m.hits[sp], h)
	}
	if got := m.value(m.whole, format.FileLength); got != m.whole.lastLine && m.whole.lastLine > 1 {
		return fmt.Errorf("%s: revive counted %d lines and not %d, did it read the file?", m.file, got, m.whole.lastLine)
	}
	return nil
}

func (s *source) spanAt(offset int) *span {
	for _, sp := range s.spans {
		if sp.start <= offset && offset < sp.end {
			return sp
		}
	}
	return nil
}

// levels is how many depths of nesting one run looks for.
const levels = 10

// runRevive gives the hits for each source. With comments set, revive obeys its own.
func runRevive(sources []*source, comments bool) ([][]hit, error) {
	hits := make([][]hit, len(sources))
	rules, err := valueRules()
	if err != nil {
		return nil, err
	}
	// revive says only that the nesting is over a limit, so there is one rule for each level, until none is.
	for level, deeper := 0, true; deeper; level += levels {
		nesting, err := nestingRules(level)
		if err != nil {
			return nil, err
		}
		failures, err := lintCopies(sources, append(rules, nesting...), comments)
		if err != nil {
			return nil, err
		}
		if deeper, err = addHits(hits, failures, sources, level+levels); err != nil {
			return nil, err
		}
		rules = nil // these have given all their values
	}
	return hits, nil
}

type configurable interface {
	lint.Rule
	lint.ConfigurableRule
}

// valueRules have the lowest limits, so that revive gives every value. 0 would turn the last two off.
func valueRules() ([]lint.Rule, error) {
	var rules []lint.Rule
	for _, r := range []struct {
		rule      configurable
		arguments lint.Arguments
	}{
		{&rule.CyclomaticRule{}, lint.Arguments{int64(0)}},
		{&rule.CognitiveComplexityRule{}, lint.Arguments{int64(0)}},
		{&rule.ArgumentsLimitRule{}, lint.Arguments{int64(0)}},
		{&rule.FunctionLength{}, lint.Arguments{int64(0), int64(1)}},
		{&rule.FileLengthLimitRule{}, lint.Arguments{map[string]any{"max": int64(1)}}},
	} {
		if err := r.rule.Configure(r.arguments); err != nil {
			return nil, fmt.Errorf("revive: %w", err)
		}
		rules = append(rules, r.rule)
	}
	return rules, nil
}

func nestingRules(first int) ([]lint.Rule, error) {
	var rules []lint.Rule
	for level := first; level < first+levels; level++ {
		r := &rule.MaxControlNestingRule{}
		if err := r.Configure(lint.Arguments{int64(level)}); err != nil {
			return nil, fmt.Errorf("revive: %w", err)
		}
		rules = append(rules, nestingRule{r})
	}
	return rules, nil
}

// goVersion is only here so that revive doesn't look for a go.mod. None of the rules use it.
var goVersion = goversion.Must(goversion.NewVersion("1.0"))

// lintCopies names the copies by number, and gives revive their content, so that it never opens a file itself.
func lintCopies(sources []*source, rules []lint.Rule, comments bool) ([]lint.Failure, error) {
	packages := make([][]string, len(sources))
	for i := range sources {
		packages[i] = []string{strconv.Itoa(i)}
	}
	linter := lint.New(func(name string) ([]byte, error) {
		i, err := strconv.Atoi(name)
		if err != nil {
			return nil, err
		}
		return sources[i].copyFor(comments), nil
	}, 0)
	found, err := linter.Lint(packages, rules, lint.Config{IgnoreGeneratedHeader: true, GoVersion: goVersion})
	if err != nil {
		return nil, fmt.Errorf("revive: %w", err)
	}
	var failures []lint.Failure
	for f := range found {
		failures = append(failures, f)
	}
	return failures, nil
}

// addHits also says if anything was nested as deep as the last level that was looked for.
func addHits(hits [][]hit, failures []lint.Failure, sources []*source, last int) (deeper bool, err error) {
	for _, f := range failures {
		i, err := strconv.Atoi(f.Filename())
		if err != nil { // such as an error in revive itself
			return false, fmt.Errorf("revive: %s: %s", f.Filename(), f.Failure)
		}
		h, err := readHit(f, sources[i])
		if err != nil {
			return false, fmt.Errorf("revive: %s:%d: %w", sources[i].file, f.Position.Start.Line, err)
		}
		hits[i] = append(hits[i], h)
		if h.rule == format.Nesting && h.value == last {
			deeper = true
		}
	}
	return deeper, nil
}

func readHit(f lint.Failure, s *source) (hit, error) {
	start := f.Position.Start
	h := hit{offset: start.Offset, line: start.Line, endLine: start.Line, last: max(start.Line, f.Position.End.Line)}
	for name, rule := range reviveRules {
		if m := rule.value.FindStringSubmatch(f.Failure); m != nil && rule.name == f.RuleName {
			h.rule = name
			h.value, _ = strconv.Atoi(m[1])
		}
	}
	switch h.rule {
	case "":
		return h, fmt.Errorf("can't read %q from %q", f.Failure, f.RuleName)
	case format.Nesting:
		h.value++ // it is deeper than the limit
	case format.FileLength:
		h.line, h.endLine = s.packageLine, s.lastDeclLine
	}
	return h, nil
}

// copyFor gives the code with //line turned off, and revive's own comments too unless they should work.
// Every byte stays in its place.
func (s *source) copyFor(comments bool) []byte {
	code := bytes.Clone(s.code)
	for _, offset := range s.lineMarks {
		code[offset] = 'L'
	}
	if !comments {
		for _, d := range s.directives {
			code[d.colon] = '_'
		}
	}
	return code
}
