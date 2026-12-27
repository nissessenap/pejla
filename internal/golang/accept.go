package golang

import (
	"bytes"
	"go/ast"
	"regexp"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// sameAs has the golangci-lint linters that measure the same thing as our rule.
var sameAs = map[string][]string{
	format.Complexity: {"gocyclo", "cyclop"},
	format.Cognitive:  {"gocognit"},
	format.Nesting:    {"nestif"},
	format.Length:     {"funlen"},
	format.Copy:       {"dupl"},
}

// nolint is one //nolint comment, and the lines it covers.
type nolint struct {
	from, to, column int
	names            []string // none means all
	reason           string
}

// directive is one //revive:disable comment. revive itself says what it hides, this is for the reason.
type directive struct {
	colon  int // offset of the : in revive:
	line   int
	only   int // the one line it is for, or 0 for the rest of the file
	names  []string
	reason string
}

var (
	isNolint    = regexp.MustCompile(`^nolint( |:|$)`)
	isDirective = regexp.MustCompile(`^//\s*revive:disable(?:-(line|next-line))?(?::(\S+))?\s*(?: (.+))?$`)
	isLineMark  = regexp.MustCompile(`^/[/*]line `)
)

func (s *source) readComments(tree *ast.File, pos position) {
	for _, group := range tree.Comments {
		for _, c := range group.List {
			if isLineMark.MatchString(c.Text) {
				s.lineMarks = append(s.lineMarks, pos(c.Pos()).Offset+len("//"))
			}
			if d, ok := parseDirective(c, pos(group.End()).Line, pos); ok {
				s.directives = append(s.directives, d)
			}
			if n, ok := parseNolint(c.Text); ok {
				n.from, n.to, n.column = pos(group.Pos()).Line, pos(group.End()).Line, pos(group.Pos()).Column
				s.nolints = append(s.nolints, n)
			}
		}
	}
	s.expand(tree, pos)
}

// parseDirective reads one of revive's own comments. Like revive, it says that all comments in a group are on its last line.
func parseDirective(c *ast.Comment, line int, pos position) (directive, bool) {
	m := isDirective.FindStringSubmatch(c.Text)
	if m == nil {
		return directive{}, false
	}
	d := directive{
		colon:  pos(c.Pos()).Offset + strings.Index(c.Text, ":"),
		line:   line,
		reason: strings.TrimSpace(m[3]),
	}
	switch m[1] {
	case "line":
		d.only = d.line
	case "next-line":
		d.only = d.line + 1
	}
	if m[2] != "" {
		d.names = strings.Split(m[2], ",")
	}
	return d, true
}

// parseNolint reads a comment as golangci-lint does.
func parseNolint(text string) (nolint, bool) {
	text = strings.TrimLeft(text, "/ ")
	if !isNolint.MatchString(text) {
		return nolint{}, false
	}
	text, reason, _ := strings.Cut(text, "//")
	n := nolint{reason: strings.TrimSpace(reason)}
	list, named := strings.CutPrefix(text, "nolint:")
	if !named {
		return n, true
	}
	for name := range strings.SplitSeq(list, ",") {
		n.names = append(n.names, strings.ToLower(strings.TrimSpace(name)))
	}
	if strings.HasPrefix(list, "all") || slices.Contains(n.names, "all") {
		n.names = nil
	}
	return n, true
}

func (d directive) covers(h hit) bool {
	if d.names != nil && !slices.Contains(d.names, reviveRules[h.rule].name) {
		return false
	}
	if d.only > 0 {
		return slices.Contains([]int{h.line, h.last}, d.only)
	}
	return d.line <= h.last
}

// expand lets a comment cover all of what starts on the line below it, in the same column.
// Like golangci-lint, only the first of several comments in a group counts for that.
func (s *source) expand(tree *ast.File, pos position) {
	comments := s.nolints
	if len(comments) == 0 {
		return
	}
	ast.Inspect(tree, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		start := pos(node.Pos())
		i := slices.IndexFunc(comments, func(n nolint) bool { return n.to == start.Line-1 && n.column == start.Column })
		if i >= 0 {
			n := comments[i]
			n.to = max(n.to, pos(node.End()).Line)
			s.nolints = append(s.nolints, n)
		}
		return true
	})
}

// accepted says why the hits are accepted, by either kind of comment, or gives nil if any of them isn't.
func (m *measured) accepted(hits []hit) *format.Accepted {
	return allAccepted(hits, func(h hit) *format.Accepted {
		if a := m.acceptedByNolint(h); a != nil {
			return a
		}
		return m.acceptedByRevive(h)
	})
}

func allAccepted(hits []hit, by func(hit) *format.Accepted) *format.Accepted {
	var all *format.Accepted
	for _, h := range hits {
		a := by(h)
		if a == nil {
			return nil
		}
		if all == nil {
			all = a
		}
		all.General = all.General || a.General
	}
	return all
}

func (s *source) acceptedByNolint(h hit) *format.Accepted {
	var general *format.Accepted
	for _, n := range s.nolints {
		if n.from > h.line || n.to < h.endLine {
			continue
		}
		a := n.accepts(h.rule)
		if a != nil && !a.General {
			return a
		}
		if general == nil {
			general = a
		}
	}
	return general
}

// accepts says why the comment accepts problems of the rule, or gives nil if it's about something else.
func (n nolint) accepts(rule string) *format.Accepted {
	if slices.ContainsFunc(n.names, func(name string) bool { return slices.Contains(sameAs[rule], name) }) {
		return &format.Accepted{Reason: n.reason}
	}
	if n.names == nil || n.revive(rule) {
		return &format.Accepted{Reason: n.reason, General: true}
	}
	return nil
}

// revive says if the comment is for revive, which has rules for nearly everything here but copies.
func (n nolint) revive(rule string) bool {
	return rule != format.Copy && slices.Contains(n.names, "revive")
}

// hides says if revive's own comments hide the hit.
func (m *measured) hides(h hit) bool { return m.notHidden != nil && !m.notHidden[h] }

// acceptedByRevive is for what revive hides when its own comments work.
func (m *measured) acceptedByRevive(h hit) *format.Accepted {
	if h.ours || !m.hides(h) {
		return nil
	}
	var closest directive
	for _, d := range m.directives { // the last one before the end of the problem
		if d.covers(h) && !closest.saysMore(d) {
			closest = d
		}
	}
	return &format.Accepted{Reason: closest.reason, General: closest.names == nil}
}

// saysMore is for two comments in the same group, where one with a name says more than one without.
func (d directive) saysMore(than directive) bool {
	if d.line != than.line {
		return false
	}
	return d.names != nil && than.names == nil
}

// CanHide is a fast check for what can keep a problem from being shown: a comment that accepts it, or the header of
// generated code.
func CanHide(code []byte) bool {
	return slices.ContainsFunc([]string{"nolint", "revive:disable", "Code generated"}, func(word string) bool {
		return bytes.Contains(code, []byte(word))
	})
}
