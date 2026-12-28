package syntax

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
	scala "github.com/tree-sitter/tree-sitter-scala/bindings/go"
)

func parse(code string) (*Node, error) {
	return Parse(sitter.NewLanguage(scala.Language()), []byte(code), []byte(code))
}

func TestParse(t *testing.T) {
	root, err := parse("object A {\n  /* a\n  b */ val å = \"x\ty\"; val b = /* c */ 1 // d\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	object := root.Child("object_definition")
	if name := object.Get("name"); name.Text != "A" || name.Kind != "identifier" || !name.Named || name.Parent != object {
		t.Errorf("name: %+v", name)
	}
	if object.FirstLine != 1 || object.LastLine != 4 || object.Get("nothing") != nil || object.Child("nothing") != nil {
		t.Errorf("object: %+v", object)
	}
	second := object.Get("body").Children[slices.Index(object.Get("body").Children, object.Get("body").Child("val_definition"))+2]
	if second.FirstLine != 3 || second.Column() != 23 || second.TextWithoutComments() != "val b =  1" {
		t.Errorf("second val: %d:%d %q", second.FirstLine, second.Column(), second.TextWithoutComments())
	}
	var comments []string
	for _, c := range root.Comments {
		comments = append(comments, fmt.Sprintf("%d-%d %s", c.FirstLine, c.LastLine, c.Text))
	}
	if got := strings.Join(comments, "|"); got != "2-3 /* a\n  b */|3-3 /* c */|3-3 // d" {
		t.Errorf("comments: %s", got)
	}
}

func TestCodeLines(t *testing.T) {
	root, err := parse("object A {\n\n  // a\n  val b = \"\"\"c\n\n  d\"\"\"\n  /* e\n  */ val f = 1\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	comments, lines := root.Lines()
	if got := fmt.Sprint(slices.Sorted(maps.Keys(comments)), slices.Sorted(maps.Keys(lines))); got != "[3 7 8] [1 4 5 6 8 9]" {
		t.Errorf("got %s", got)
	}
}

func TestParseError(t *testing.T) {
	for code, want := range map[string]string{
		"object A {\n  def f((a: Int) = 1\n}": "2:",
		"object A {\n  val å = ((1)\n}":       "2:",
	} {
		if root, err := parse(code); root != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: got %v", code, err)
		}
	}
}
