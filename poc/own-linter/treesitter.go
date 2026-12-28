package main

import (
	"errors"
	"fmt"
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"
	java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
	scala "github.com/tree-sitter/tree-sitter-scala/bindings/go"
)

// tree is what an adapter needs from tree-sitter.
type tree struct {
	kind, field string
	text        string // only for leaves
	line, col   int    // from 1
	last        int
	empty       bool
	next        bool // there is another of the same kind after it
	in          []*tree
}

func (t *tree) get(field string) *tree {
	for _, c := range t.in {
		if c.field == field && !c.isComment() {
			return c
		}
	}
	return nil
}

func (t *tree) has(kinds ...string) bool {
	return slices.ContainsFunc(t.in, func(c *tree) bool { return slices.Contains(kinds, c.kind) })
}

func (t *tree) count(kind string) (n int) {
	for _, c := range t.in {
		if c.kind == kind {
			n++
		}
	}
	return n
}

func (t *tree) isComment() bool { return t.kind == "comment" || t.kind == "block_comment" }

// inside skips blocks and parentheses of these kinds that have only one thing in them.
func (t *tree) inside(kinds ...string) *tree {
	for slices.Contains(kinds, t.kind) {
		var only *tree
		for _, c := range t.in {
			switch {
			case c.isComment() || c.empty || c.kind == "(" || c.kind == ")":
			case only != nil:
				return t
			default:
				only = c
			}
		}
		if only == nil {
			return t
		}
		t = only
	}
	return t
}

func (t *tree) isText() bool { return t.kind == "string" || t.kind == "interpolated_string" }

var languages = map[string]*ts.Language{
	".java":  ts.NewLanguage(java.Language()),
	".scala": ts.NewLanguage(scala.Language()),
	".py":    ts.NewLanguage(python.Language()),
}

// parse fails closed: any error or missing token in the tree is an error for the file.
func parse(code []byte, ext string) (*tree, error) {
	p := ts.NewParser()
	defer p.Close()
	if err := p.SetLanguage(languages[ext]); err != nil {
		return nil, err
	}
	t := p.Parse(code, nil)
	if t == nil {
		return nil, errors.New("no tree")
	}
	defer t.Close()
	if t.RootNode().HasError() {
		return nil, fmt.Errorf("syntax error, line %d", firstError(t.RootNode()))
	}
	c := t.Walk()
	defer c.Close()
	return convert(c, code), nil
}

func firstError(n *ts.Node) uint {
	for i := range n.ChildCount() {
		if c := n.Child(i); c.IsError() || c.IsMissing() {
			return c.StartPosition().Row + 1
		} else if c.HasError() {
			return firstError(c)
		}
	}
	return n.StartPosition().Row + 1
}

func convert(c *ts.TreeCursor, code []byte) *tree {
	n := c.Node()
	a, b := n.StartPosition(), n.EndPosition()
	t := &tree{kind: n.Kind(), field: c.FieldName(), line: int(a.Row) + 1, col: int(a.Column) + 1, last: int(b.Row) + 1, empty: n.StartByte() == n.EndByte()}
	if b.Column == 0 && b.Row > a.Row {
		t.last--
	}
	if !c.GotoFirstChild() {
		t.text = n.Utf8Text(code)
		return t
	}
	for ok := true; ok; ok = c.GotoNextSibling() {
		t.in = append(t.in, convert(c, code))
	}
	c.GotoParent()
	last := map[string]*tree{}
	for _, child := range t.in {
		if before := last[child.kind]; before != nil {
			before.next = true
		}
		last[child.kind] = child
	}
	// An indented block ends where the next code starts, so take the last line that has code.
	for _, child := range slices.Backward(t.in) {
		if t.isText() {
			break
		}
		if !child.empty && !child.isComment() {
			t.last = child.last
			break
		}
	}
	return t
}
