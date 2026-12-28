package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type result struct {
	File      string
	Error     string `json:",omitempty"`
	Functions []*function
}

func main() {
	root, ext := os.Args[1], os.Args[2]
	if ext == "tree" { // to look at how a file is read
		code, _ := os.ReadFile(root)
		t, err := parse(code, filepath.Ext(root))
		if err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
		dump(t, 0)
		return
	}
	var files []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, p)
		if err == nil && d.Type().IsRegular() && filepath.Ext(p) == ext && !(ext == ".go" && skippedInGo(rel)) {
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
			results[i] = measure(root, f, ext)
		})
	}
	wg.Wait()
	functions, broken := 0, 0
	for _, r := range results {
		functions += len(r.Functions)
		if r.Error != "" {
			broken++
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %d files, %d functions, %d not read, %.2f s\n", root, len(files), functions, broken, time.Since(start).Seconds())
	json.NewEncoder(os.Stdout).Encode(results)
}

func measure(root, file, ext string) result {
	r := result{File: file}
	code, err := os.ReadFile(filepath.Join(root, file))
	var n *node
	if err == nil && ext == ".go" {
		n, err = readGo(file, code)
	} else if err == nil {
		var t *tree
		if t, err = parse(code, ext); err == nil {
			n = map[string]func(*tree) *node{".scala": readScala, ".py": readPython, ".java": readJava}[ext](t)
		}
	}
	if err != nil {
		r.Error = err.Error()
	} else if n != nil {
		r.Functions = measureAll(n)
	}
	return r
}

func dump(t *tree, d int) {
	fmt.Printf("%s%s:%s %d:%d-%d %q\n", strings.Repeat(" ", d), t.field, t.kind, t.line, t.col, t.last, t.text)
	for _, c := range t.in {
		dump(c, d+1)
	}
}
