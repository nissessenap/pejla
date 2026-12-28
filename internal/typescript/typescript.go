// Package typescript measures TypeScript files, also those with JSX.
package typescript

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/measure"
	tsc "github.com/microsoft/TypeScript/tsc/pejla"
)

// Language is TypeScript, and never JavaScript.
var Language = measure.Language{
	Parser: "typescript", Version: tsc.Version(), Limits: limits.TypeScript,
	Copies: copies.Language{Read: pieces, Declares: declares}, Read: read, Continues: continues, Generated: Generated,
}

// Suffixes are those of the files with TypeScript.
var Suffixes = []string{".ts", ".tsx", ".mts", ".cts"}

// Excluded is for code from others.
func Excluded(file string) bool {
	return slices.Contains(strings.Split(path.Dir(file), "/"), "node_modules")
}

// TypeScript has no fixed text for generated files. These two are the most common, first on a line in the comments above all code.
var (
	topComments = regexp.MustCompile(`^(?:\s|//.*|/\*(?s:.*?)\*/)*`)
	isGenerated = regexp.MustCompile(`(?m)^[\s/*]*(?:@generated(?:\s*(?:\*/)?\s*$|\s+(?:by|from|SignedSource)\b)|Code generated .*DO NOT EDIT)`)
)

// Generated says if the file says so itself.
func Generated(code []byte) bool {
	return isGenerated.Match(topComments.Find(bytes.TrimPrefix(code, []byte(files.ByteOrderMark))))
}

func read(file files.File) (*measure.File, error) {
	s, err := parse(file)
	if err != nil {
		return nil, err
	}
	if all := s.tree.Diagnostics(); len(all) > 0 {
		return nil, s.errorFrom(all[0])
	}
	comments, code := s.lines()
	return &measure.File{Functions: s.functions(), Comments: comments, Code: code}, nil
}

// source is a file with its tree, which has no comments and only some of the signs.
type source struct {
	code   string
	tree   *tsc.SourceFile
	starts []int          // of each line
	pieces []copies.Piece // in order, also those of the code in a template
	last   place          // so that a long line isn't read again for each function on it
}

// parse also gives a source if the code is broken, as copies are looked for in that too.
func parse(file files.File) (*source, error) {
	if !utf8.Valid(file.Code) {
		return nil, errors.New("1: it's not UTF-8")
	}
	kind := tsc.ScriptKindTS
	if path.Ext(file.Name) == ".tsx" {
		kind = tsc.ScriptKindTSX
	}
	s := &source{code: string(file.Code), starts: []int{0}}
	if strings.HasPrefix(s.code, files.ByteOrderMark) { // no editor counts it as a character
		s.starts[0] = len(files.ByteOrderMark)
	}
	for i := range len(s.code) {
		if s.code[i] == '\n' {
			s.starts = append(s.starts, i+1)
		}
	}
	s.tree = tsc.ParseSourceFile(tsc.SourceFileParseOptions{FileName: tsc.RootedFilePath("/" + file.Name)}, s.code, kind)
	s.pieces = s.readPieces(false)
	return s, nil
}

// line counts from 1.
func (s *source) line(offset int) int {
	i, _ := slices.BinarySearch(s.starts, offset+1)
	return max(1, i)
}

func (s *source) errorFrom(d *tsc.Diagnostic) error {
	return fmt.Errorf("%d: %s", s.line(d.Pos()), d.String())
}
