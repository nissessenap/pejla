package golang

import (
	"bytes"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/format"
)

// sameAs has the golangci-lint linters that measure the same thing as our rule.
var sameAs = map[string][]string{
	format.Complexity: {"gocyclo", "cyclop"},
	format.Cognitive:  {"gocognit"},
	format.Nesting:    {"nestif"},
	format.Length:     {"funlen"},
}

// ownRules are for what pejla finds itself. Only our own comment accepts those.
var ownRules = []string{format.Copy, format.Conditional}

// area has the lines that a comment covers, and the column where the comments next to it start.
type area struct{ from, to, column int }

// nolint is one //nolint comment.
type nolint struct {
	area
	names  []string // none means all
	reason string
}

// own is one of our comments.
type own struct {
	area
	accept.Comment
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
		around := area{pos(group.Pos()).Line, pos(group.End()).Line, pos(group.Pos()).Column}
		for _, c := range group.List {
			if isLineMark.MatchString(c.Text) {
				s.lineMarks = append(s.lineMarks, pos(c.Pos()).Offset+len("//"))
			}
			if d, ok := parseDirective(c, pos(group.End()).Line, pos); ok {
				s.directives = append(s.directives, d)
			}
			if n, ok := parseNolint(c.Text); ok {
				n.area = around
				s.nolints = append(s.nolints, n)
			}
			if o, ok := accept.Parse(c.Text); ok {
				s.accepts = append(s.accepts, own{around, o})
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
// Like golangci-lint, only the first of several //nolint comments in a group counts for that. Of ours, all do.
func (s *source) expand(tree *ast.File, pos position) {
	nolints, accepts := s.nolints, s.accepts
	if len(nolints)+len(accepts) == 0 {
		return
	}
	ast.Inspect(tree, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		start, end := pos(node.Pos()), pos(node.End())
		if i := slices.IndexFunc(nolints, func(n nolint) bool { return n.isAbove(start) }); i >= 0 {
			n := nolints[i]
			n.to = max(n.to, end.Line)
			s.nolints = append(s.nolints, n)
		}
		for _, o := range accepts {
			if o.isAbove(start) {
				o.to = max(o.to, end.Line)
				s.accepts = append(s.accepts, o)
			}
		}
		return true
	})
}

func (a area) isAbove(start token.Position) bool {
	return a.to == start.Line-1 && a.column == start.Column
}

func (a area) covers(h hit) bool { return a.from <= h.line && h.endLine <= a.to }

// accepted says why the hits are accepted, by any kind of comment, or gives nil if any of them isn't.
func (m *measured) accepted(hits []hit) *format.Accepted {
	return allAccepted(hits, func(h hit) *format.Accepted {
		if slices.Contains(ownRules, h.rule) {
			return m.acceptedByUs(h)
		}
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

// acceptedByUs is for our own comment.
func (s *source) acceptedByUs(h hit) *format.Accepted {
	for _, o := range s.accepts {
		if o.covers(h) && slices.Contains(o.Rules, h.rule) {
			return &format.Accepted{Reason: o.Reason}
		}
	}
	return nil
}

func (s *source) acceptedByNolint(h hit) *format.Accepted {
	var general *format.Accepted
	for _, n := range s.nolints {
		if !n.covers(h) {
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
	if n.names == nil || slices.Contains(n.names, "revive") {
		return &format.Accepted{Reason: n.reason, General: true}
	}
	return nil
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
	return slices.ContainsFunc([]string{"nolint", "revive:disable", accept.Word, "Code generated"}, func(word string) bool {
		return bytes.Contains(code, []byte(word))
	})
}
