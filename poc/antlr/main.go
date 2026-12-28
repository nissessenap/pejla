package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/antlr4-go/antlr/v4"

	"antlrgo/gopar"
)

type result struct {
	File      string
	Error     string `json:",omitempty"`
	Functions []*function
}

func main() {
	root, ext := os.Args[1], os.Args[2]
	var files []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && filepath.Ext(p) == ext {
			rel, _ := filepath.Rel(root, p)
			files = append(files, rel)
		}
		return err
	})
	start := time.Now()
	results := make([]result, len(files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, f := range files {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			code, _ := os.ReadFile(filepath.Join(root, f))
			r := result{File: f}
			if ext == ".go" {
				errs := &stopAtFirst{}
				l := gopar.NewGoLexer(antlr.NewInputStream(string(code)))
				l.RemoveErrorListeners()
				l.AddErrorListener(errs)
				p := gopar.NewGoParser(antlr.NewCommonTokenStream(l, 0))
				p.RemoveErrorListeners()
				p.AddErrorListener(errs)
				p.SourceFile()
				if errs.err != nil {
					r.Error = errs.err.Error()
				}
			} else if ext == ".java" {
				if t, err := parseJava(code); err != nil {
					r.Error = err.Error()
				} else {
					r.Functions = measureAll(javaNode(t, nil))
				}
			} else if t, err := parsePython(code); err != nil {
				r.Error = err.Error()
			} else {
				r.Functions = measureAll(pythonNode(t, false))
			}
			results[i] = r
		})
	}
	wg.Wait()
	broken := 0
	for _, r := range results {
		if r.Error != "" {
			broken++
		}
	}
	fmt.Fprintf(os.Stderr, "ANTLR %s: %d files, %d not read, %.2f s\n", root, len(files), broken, time.Since(start).Seconds())
	json.NewEncoder(os.Stdout).Encode(results)
}
