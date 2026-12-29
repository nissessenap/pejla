// Package files reads code from a repo, the same way for every language.
package files

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/NissesSenap/pejla/internal/format"
)

// ByteOrderMark is what some editors on Windows put first in a file. It's not a part of the code.
const ByteOrderMark = "\uFEFF"

// File is one file as it is on disk, or an older version of it.
type File struct {
	Name string // path from the root of the repo, with /
	Code []byte
}

// Lines is how many the file has. A last one without a newline is a line too, as in revive.
func (f File) Lines() int {
	lines := bytes.Count(f.Code, []byte("\n"))
	if len(f.Code) > 0 && f.Code[len(f.Code)-1] != '\n' {
		lines++
	}
	return lines
}

// Read gives the content of the files, and those that were skipped. excluded says which ones a language never reads.
// Linters get the content from here and don't open the files themselves, so that no link can lead them out of root.
func Read(root *os.Root, names []string, excluded func(name string) bool) ([]File, []format.Skipped, error) {
	var read []File
	var skipped []format.Skipped
	for _, name := range names {
		skip := excluded(name)
		if !skip {
			var err error
			if skip, err = isLink(root, name); err != nil {
				return nil, nil, err
			}
		}
		if skip {
			skipped = append(skipped, format.Skipped{File: name, Reason: format.Excluded})
			continue
		}
		code, err := root.ReadFile(name) // an os.Root doesn't follow links that leave it
		if err != nil {
			return nil, nil, err
		}
		read = append(read, File{Name: name, Code: code})
	}
	return read, skipped, nil
}

// isLink is for links to a file. What they point at is measured under its own name, if it's in the repo.
func isLink(root *os.Root, name string) (bool, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%s is in git but not on disk. Is this a sparse checkout?", name)
	}
	if err != nil {
		return false, err
	}
	if mode := info.Mode().Type(); mode != 0 && mode != fs.ModeSymlink {
		return false, fmt.Errorf("%s is not a regular file", name)
	}
	return info.Mode().Type() == fs.ModeSymlink, nil
}
