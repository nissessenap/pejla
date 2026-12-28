// Package scala measures Scala files.
package scala

import (
	"fmt"

	sitter "github.com/tree-sitter/go-tree-sitter"
	grammar "github.com/tree-sitter/tree-sitter-scala/bindings/go"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/measure"
	"github.com/NissesSenap/pejla/internal/syntax"
)

// Language is Scala 2 and 3.
var Language = measure.Language{Parser: "tree-sitter-scala", Limits: limits.Scala, Copies: copies.Scala, Read: read, Continues: continues}

var parser = sitter.NewLanguage(grammar.Language())

func read(file files.File) (*measure.File, error) {
	root, err := parse(file.Code)
	if err != nil {
		return nil, err
	}
	comments, lines := root.Lines()
	return &measure.File{Functions: functions(root), Comments: comments, Code: lines}, nil
}

func parse(code []byte) (*syntax.Node, error) {
	prepared, err := prepare(code)
	if err != nil {
		return nil, err
	}
	root, err := syntax.Parse(parser, code, prepared)
	if err != nil {
		return nil, fmt.Errorf("%w. If it compiles, it can be a known gap in docs/languages.md", err)
	}
	return root, nil
}
