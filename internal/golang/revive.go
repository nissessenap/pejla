package golang

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// TestedRevive is the version whose texts and counting we have checked.
const TestedRevive = "1.18.0"

type reviveRule struct {
	name      string
	arguments string // the lowest limit, so that revive gives every value
	value     *regexp.Regexp
}

// revive has the values only in its texts.
var reviveRules = map[string]reviveRule{
	format.Complexity: {"cyclomatic", "0", regexp.MustCompile(`has cyclomatic complexity (\d+) \(`)},
	format.Cognitive:  {"cognitive-complexity", "0", regexp.MustCompile(`has cognitive complexity (\d+) \(`)},
	format.Arguments:  {"argument-limit", "0", regexp.MustCompile(`but got (\d+)$`)},
	format.Length:     {"function-length", "0, 1", regexp.MustCompile(`number of lines .* but got (\d+)$`)}, // 0 is off
	format.FileLength: {"file-length-limit", "{max = 1}", regexp.MustCompile(`file length is (\d+) lines`)}, // 0 is off
}

// Nesting has no value, only the limit that was passed. So revive runs once for each level.
// GUESS, still open: we take revive's count as it is, where each else if is one level deeper.
var nestingRule = reviveRule{name: "max-control-nesting", value: regexp.MustCompile(`nesting exceeds (\d+)$`)}

func init() { reviveRules[format.Nesting] = nestingRule }

// hit is one thing revive reported.
type hit struct {
	rule          string
	value         int
	offset        int
	line, endLine int  // what a comment has to cover to accept it
	filledIn      bool // by pejla, so revive's own comments say nothing about it
}

type revive struct{ path, version string }

var versionText = regexp.MustCompile(`(?im)^version:?\s+(\S+)`)

func findRevive(ctx context.Context) (revive, error) {
	path, err := exec.LookPath("revive")
	if err != nil {
		return revive{}, fmt.Errorf("revive is needed for Go: %w. Install it with: go install github.com/mgechev/revive@v%s", err, TestedRevive)
	}
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return revive{}, fmt.Errorf("revive --version: %w", err)
	}
	m := versionText.FindSubmatch(out)
	if m == nil {
		return revive{}, fmt.Errorf("revive --version: can't read %q", out)
	}
	return revive{path, strings.TrimPrefix(string(m[1]), "v")}, nil
}

// Every run has a file with known values, so that a version that counts in another way is an error.
const knownCode = `package known

func known(a, b int) {
	for range a {
		for range b {
			if a > 0 && b > 0 {
				for {
				}
			}
		}
	}
}
`

var knownValues = map[string]int{
	format.Complexity: 6, format.Cognitive: 11, format.Nesting: 4, format.Arguments: 2, format.Length: 8,
}

// measure adds revive's hits to the sources. It reads copies of the files, in which its own comments and
// //line do nothing, and then those with such comments once more with them on, to see what they hide.
func (r revive) measure(ctx context.Context, sources []*source) error {
	known, err := parse("known.go", []byte(knownCode))
	if err != nil {
		return err
	}
	all := append(slices.Clone(sources), known)
	hits, err := r.run(ctx, all, false)
	if err != nil {
		return err
	}
	for i, s := range all {
		if err := s.assign(hits[i]); err != nil {
			return err
		}
	}
	for rule, want := range knownValues {
		if got := known.spans[0].value(rule); got != want {
			return fmt.Errorf("revive %s gave %s %d and not %d for a known function. pejla is tested with %s", r.version, rule, got, want, TestedRevive)
		}
	}
	return r.measureLive(ctx, sources)
}

// measureLive finds what revive still reports when its own comments work.
func (r revive) measureLive(ctx context.Context, sources []*source) error {
	commented := slices.DeleteFunc(slices.Clone(sources), func(s *source) bool { return len(s.directives) == 0 })
	if len(commented) == 0 {
		return nil
	}
	live, err := r.run(ctx, commented, true)
	if err != nil {
		return err
	}
	for i, s := range commented {
		s.live = map[hit]bool{}
		for _, h := range live[i] {
			s.live[h] = true
		}
	}
	return nil
}

// assign ties each hit to the function it is in.
func (s *source) assign(hits []hit) error {
	for _, h := range hits {
		if h.rule == format.FileLength {
			s.whole.hits = append(s.whole.hits, h)
			continue
		}
		sp := s.spanAt(h.offset)
		if sp == nil {
			return fmt.Errorf("%s:%d: revive reported %s outside any function", s.file, h.line, h.rule)
		}
		sp.hits = append(sp.hits, h)
	}
	for _, sp := range s.spans {
		sp.fillIn()
	}
	if got := s.whole.value(format.FileLength); got != s.whole.lastLine && s.whole.lastLine > 1 {
		return fmt.Errorf("%s: revive counted %d lines and not %d, did it read the file?", s.file, got, s.whole.lastLine)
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

// fillIn adds two values that revive can't give: a body of one line, as 0 turns that rule off,
// and the number of parameters without names, which it counts as 0.
func (sp *span) fillIn() {
	if !sp.declared {
		return
	}
	at := hit{offset: sp.start, line: sp.firstLine, endLine: sp.firstLine, filledIn: true}
	if sp.length == 1 {
		at.rule, at.value = format.Length, 1
		sp.hits = append(sp.hits, at)
	}
	if sp.unnamed {
		at.rule, at.value = format.Arguments, len(sp.parameters)
		sp.hits = append(sp.hits, at)
	}
}

// run gives the hits for each source. With comments set, revive obeys its own.
func (r revive) run(ctx context.Context, sources []*source, comments bool) ([][]hit, error) {
	dir, err := os.MkdirTemp("", "pejla-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	names, err := writeCopies(dir, sources, comments)
	if err != nil {
		return nil, err
	}

	hits := make([][]hit, len(sources))
	deeper := true
	for level := 0; deeper; level++ {
		failures, err := r.lint(ctx, dir, names, config(level))
		if err != nil {
			return nil, err
		}
		if deeper, err = addHits(hits, failures, sources, level); err != nil {
			return nil, err
		}
	}
	return hits, nil
}

// addHits also says if anything was nested deeper than the level.
func addHits(hits [][]hit, failures []failure, sources []*source, level int) (deeper bool, err error) {
	for _, f := range failures {
		i, err := strconv.Atoi(strings.TrimSuffix(f.Position.Start.Filename, ".go"))
		if err != nil || i < 0 || i >= len(sources) {
			return false, fmt.Errorf("revive: %s: %s", f.Position.Start.Filename, f.Failure)
		}
		h, err := f.hit(sources[i], level)
		if err != nil {
			return false, fmt.Errorf("revive: %s:%d: %w", sources[i].file, f.Position.Start.Line, err)
		}
		hits[i] = append(hits[i], h)
		deeper = deeper || h.rule == format.Nesting
	}
	return deeper, nil
}

// writeCopies gives the copies short names, so that none can look like an option or a file for another system.
func writeCopies(dir string, sources []*source, comments bool) ([]string, error) {
	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = strconv.Itoa(i) + ".go"
		if err := os.WriteFile(filepath.Join(dir, names[i]), s.copyFor(comments), 0o600); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// config has all rules for the first level, and then only nesting.
func config(level int) string {
	var b strings.Builder
	b.WriteString("ignoreGeneratedHeader = true\nconfidence = 0.0\nseverity = \"warning\"\n")
	for name, rule := range reviveRules {
		arguments := rule.arguments
		if name == format.Nesting {
			arguments = strconv.Itoa(level)
		} else if level > 0 {
			continue
		}
		fmt.Fprintf(&b, "[rule.%s]\narguments = [%s]\n", rule.name, arguments)
	}
	return b.String()
}

// failure is what revive writes for each hit.
type failure struct {
	Failure  string
	RuleName string
	Position struct {
		Start struct {
			Filename     string
			Offset, Line int
		}
	}
}

func (r revive) lint(ctx context.Context, dir string, names []string, config string) ([]failure, error) {
	const configName = "pejla.toml"
	if err := os.WriteFile(filepath.Join(dir, configName), []byte(config), 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, r.path, append([]string{"-config", configName, "-formatter", "json"}, names...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("revive: %w: %s%s", err, out, stderr.Bytes())
	}
	var failures []failure
	if err := json.Unmarshal(out, &failures); err != nil {
		return nil, fmt.Errorf("revive: can't read its output: %w", err)
	}
	return failures, nil
}

// hit reads the value from the text.
func (f failure) hit(s *source, level int) (hit, error) {
	start := f.Position.Start
	h := hit{offset: start.Offset, line: start.Line, endLine: start.Line}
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
		if h.value != level {
			return h, fmt.Errorf("nesting %d in the run for %d", h.value, level)
		}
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
