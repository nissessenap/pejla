// Package syntax reads code with tree-sitter, for the languages where pejla counts itself.
package syntax

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Node is a part of the code. Comments are not in the tree.
type Node struct {
	Kind  string // such as if_expression, or the word itself, such as "if"
	Field string // what it is to its parent, such as condition, or ""
	Named bool   // false for words and signs that the grammar has no name for
	Text  string

	Parent   *Node
	Children []*Node
	Comments []*Node // only in the root, and all of them

	// Lines count from 1. LastLine is that of the last sign, as a node can have a new line or a comment at the end.
	FirstLine, LastLine int

	start, end int    // of the text, in the whole file
	code       string // the whole file
}

// Parse gives an error if any part of the code can't be read, as what is counted would then be wrong.
func Parse(language *sitter.Language, code []byte) (*Node, error) {
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(language); err != nil {
		return nil, err
	}
	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, errors.New("tree-sitter gave nothing")
	}
	defer tree.Close()
	cursor := tree.Walk()
	defer cursor.Close()

	r := reader{code: string(code), cursor: cursor}
	root := r.node(nil)
	if r.broken != nil {
		return nil, r.broken
	}
	if tree.RootNode().HasError() { // it's in something that is no node of its own
		return nil, errors.New("tree-sitter can't read it, and doesn't say where")
	}
	root.Comments = r.comments
	return root, nil
}

type reader struct {
	code     string
	cursor   *sitter.TreeCursor
	comments []*Node
	broken   error // the first one
}

// node reads the one that the cursor is at, and leaves the cursor there.
func (r *reader) node(parent *Node) *Node {
	at := r.cursor.Node()
	start := at.StartPosition()
	n := &Node{
		Kind: at.Kind(), Field: r.cursor.FieldName(), Named: at.IsNamed(), Parent: parent,
		FirstLine: int(start.Row) + 1, start: int(at.StartByte()), end: int(at.EndByte()), code: r.code,
	}
	if r.broken == nil {
		r.broken = problemAt(at, n)
	}
	if r.cursor.GotoFirstChild() {
		for more := true; more; more = r.cursor.GotoNextSibling() {
			child := r.node(n)
			if r.cursor.Node().IsExtra() && isComment(child) {
				r.comments = append(r.comments, child)
			} else {
				n.Children = append(n.Children, child)
			}
		}
		r.cursor.GotoParent()
	}
	r.trim(n)
	return n
}

func problemAt(at *sitter.Node, n *Node) error {
	switch {
	case at.IsMissing():
		return fmt.Errorf("%d:%d: %s is missing", n.FirstLine, n.Column(), n.Kind)
	case at.IsError():
		return fmt.Errorf("%d:%d: the code from here can't be read", n.FirstLine, n.Column())
	}
	return nil
}

// trim takes away what is after the last sign, and sets the text.
func (r *reader) trim(n *Node) {
	if len(n.Children) == 0 || n.IsString() || isComment(n) { // the text of those is no node
		n.Text = r.code[n.start:n.end]
		n.LastLine = n.FirstLine + strings.Count(strings.TrimRight(n.Text, "\r\n"), "\n")
		return
	}
	n.end, n.LastLine = n.start, n.FirstLine
	for _, c := range n.Children {
		if c.end > c.start { // the end of an indented block can be a node without text, further down
			n.end, n.LastLine = max(n.end, c.end), max(n.LastLine, c.LastLine)
		}
	}
	n.Text = r.code[n.start:n.end]
}

func isComment(n *Node) bool { return strings.Contains(n.Kind, "comment") }

// IsString is for one of any kind, which can have code in it. All of its text counts, also blank lines.
func (n *Node) IsString() bool { return strings.Contains(n.Kind, "string") }

// Column counts from 1, in the same way as Java and JavaScript do.
func (n *Node) Column() int {
	line := n.code[strings.LastIndexByte(n.code[:n.start], '\n')+1 : n.start]
	return 1 + len(utf16.Encode([]rune(line)))
}

// CodeLines adds the lines that have code. A comment has none.
func (n *Node) CodeLines(lines map[int]bool) {
	if len(n.Children) > 0 && !n.IsString() {
		for _, c := range n.Children {
			c.CodeLines(lines)
		}
		return
	}
	if strings.TrimSpace(n.Text) == "" {
		return
	}
	for line := n.FirstLine; line <= n.LastLine; line++ {
		lines[line] = true
	}
}

// Get gives the first child with the field name, or nil.
func (n *Node) Get(field string) *Node {
	return n.first(func(c *Node) bool { return c.Field == field })
}

// Child gives the first child of the kind, or nil.
func (n *Node) Child(kind string) *Node {
	return n.first(func(c *Node) bool { return c.Kind == kind })
}

func (n *Node) first(is func(*Node) bool) *Node {
	if i := slices.IndexFunc(n.Children, is); i >= 0 {
		return n.Children[i]
	}
	return nil
}

// TextWithoutComments joins what is around them.
func (n *Node) TextWithoutComments() string {
	root := n
	for root.Parent != nil {
		root = root.Parent
	}
	var text strings.Builder
	at := n.start
	for _, c := range root.Comments {
		if at <= c.start && c.end <= n.end {
			text.WriteString(n.code[at:c.start])
			at = c.end
		}
	}
	text.WriteString(n.code[at:n.end])
	return text.String()
}
