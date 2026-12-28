// Package syntax reads code with tree-sitter, for the languages where pejla counts itself.
package syntax

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/NissesSenap/pejla/internal/files"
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

	start, end int // of the text, in the whole file
	file       *file
}

type file struct {
	code   string
	starts []int // of each line
}

// Parse gives an error if any part of the code can't be read, as what is counted would then be wrong. prepared is what tree-sitter
// gets, which can be different from the code but must be as long.
func Parse(language *sitter.Language, code, prepared []byte) (*Node, error) {
	if len(code) != len(prepared) {
		return nil, errors.New("the prepared code has another length")
	}
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(language); err != nil {
		return nil, err
	}
	tree := parser.Parse(prepared, nil)
	if tree == nil {
		return nil, errors.New("tree-sitter gave nothing")
	}
	defer tree.Close()
	cursor := tree.Walk()
	defer cursor.Close()

	r := reader{file: newFile(string(code)), cursor: cursor}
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

func newFile(code string) *file {
	afterMark := len(code) - len(strings.TrimPrefix(code, files.ByteOrderMark))
	f := &file{code: code, starts: []int{afterMark}}
	for i := range len(code) {
		if code[i] == '\n' {
			f.starts = append(f.starts, i+1)
		}
	}
	return f
}

// line gives the number of the line that the offset is on, from 1.
func (f *file) line(offset int) int { return sort.SearchInts(f.starts, offset+1) }

type reader struct {
	file     *file
	cursor   *sitter.TreeCursor
	comments []*Node
	broken   error // the first one
}

// node reads the one that the cursor is at, and leaves the cursor there.
func (r *reader) node(parent *Node) *Node {
	at := r.cursor.Node()
	n := &Node{
		Kind: at.Kind(), Field: r.cursor.FieldName(), Named: at.IsNamed(), Parent: parent,
		start: int(at.StartByte()), end: int(at.EndByte()), file: r.file,
	}
	n.FirstLine = r.file.line(n.start)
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
	if len(n.Children) == 0 || n.isString() || isComment(n) { // the text of those is no node
		n.Text = r.file.code[n.start:n.end]
		n.LastLine = n.FirstLine + strings.Count(strings.TrimRight(n.Text, "\r\n"), "\n")
		return
	}
	n.end, n.LastLine = n.start, n.FirstLine
	for _, c := range n.Children {
		if c.end > c.start { // the end of an indented block can be a node without text, further down
			n.end, n.LastLine = max(n.end, c.end), max(n.LastLine, c.LastLine)
		}
	}
	n.Text = r.file.code[n.start:n.end]
}

func isComment(n *Node) bool { return strings.Contains(n.Kind, "comment") }

// isString is for one of any kind, which can have code in it. All of its text counts, also blank lines.
func (n *Node) isString() bool { return strings.Contains(n.Kind, "string") }

// Column counts from 1, in the same way as Java and JavaScript do.
func (n *Node) Column() int {
	line := n.file.code[n.file.starts[n.FirstLine-1]:n.start]
	return 1 + len(utf16.Encode([]rune(line)))
}

// CodeLines adds the lines that have code. A comment has none.
func (n *Node) CodeLines(lines map[int]bool) {
	if len(n.Children) > 0 && !n.isString() {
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

// Lines is for the root. It gives the lines that have comments, and those that have code.
func (n *Node) Lines() (comments, code map[int]bool) {
	comments, code = map[int]bool{}, map[int]bool{}
	for _, c := range n.Comments {
		for line := c.FirstLine; line <= c.LastLine; line++ {
			comments[line] = true
		}
	}
	n.CodeLines(code)
	return comments, code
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

// NamedChildren is without words and signs that the grammar has no name for.
func (n *Node) NamedChildren() []*Node {
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *Node) bool { return !c.Named })
}

// All gives those of the kind, n itself too. One inside another comes after it.
func (n *Node) All(is func(*Node) bool) []*Node {
	var all []*Node
	if is(n) {
		all = append(all, n)
	}
	for _, c := range n.Children {
		all = append(all, c.All(is)...)
	}
	return all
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
			text.WriteString(n.file.code[at:c.start])
			at = c.end
		}
	}
	text.WriteString(n.file.code[at:n.end])
	return text.String()
}
