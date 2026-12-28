package main

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"antlrgo/javapar"
)

// Java, with ANTLR's public grammar, and Checkstyle's rule for complexity.

func parseJava(code []byte) (tree antlr.Tree, err error) {
	defer func() {
		if r := recover(); r != nil {
			tree, err = nil, fmt.Errorf("syntax error: %v", r)
		}
	}()
	errs := &stopAtFirst{}
	lexer := javapar.NewJavaLexer(antlr.NewInputStream(string(code)))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := javapar.NewJavaParser(antlr.NewCommonTokenStream(lexer, 0))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	return p.Compilationunit(), errs.err
}

// javaNode gets start from the declaration around a method, as its annotations are there.
func javaNode(t antlr.Tree, start antlr.Token) *node {
	n := &node{}
	function := func(name string, r antlr.ParserRuleContext) {
		n.fn = &function{Name: name, First: start.GetLine(), Column: start.GetColumn() + 1, Last: r.GetStop().GetLine()}
	}
	switch t := t.(type) {
	case *javapar.ClassBodyDeclarationContext:
		start = t.GetStart()
	case *javapar.InterfaceBodyDeclarationContext:
		start = t.GetStart()
	case *javapar.CompactConstructorDeclarationContext:
		start = t.GetStart()
		function(t.Identifier().GetText(), t)
	case *javapar.MethodDeclarationContext:
		function(t.Identifier().GetText(), t)
	case *javapar.ConstructorDeclarationContext:
		function(t.Identifier().GetText(), t)
	case *javapar.InterfaceCommonBodyDeclarationContext:
		function(t.Identifier().GetText(), t)
	case *javapar.TernaryExpressionContext, *javapar.GuardContext:
		n.adds = 1
	case antlr.TerminalNode:
		switch t.GetSymbol().GetTokenType() {
		case javapar.JavaLexerIF, javapar.JavaLexerFOR, javapar.JavaLexerWHILE, javapar.JavaLexerCASE, javapar.JavaLexerCATCH:
			n.adds = 1
		case javapar.JavaLexerAND, javapar.JavaLexerOR:
			n.adds, n.logic = 1, true
		}
	}
	for _, c := range t.GetChildren() {
		n.in = append(n.in, javaNode(c, start))
	}
	return n
}
