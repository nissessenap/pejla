package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T) {
	outside := t.TempDir()
	t.Chdir(t.TempDir())
	if err := errors.Join(
		os.WriteFile("a.go", []byte("code"), 0o600), os.WriteFile("no.go", nil, 0o600), os.Mkdir("folder.go", 0o700),
		os.WriteFile(filepath.Join(outside, "secret.go"), []byte("secret"), 0o600),
		os.Symlink("a.go", "link.go"), os.Symlink(filepath.Join(outside, "secret.go"), "out.go"), os.Symlink(outside, "out"),
	); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	excluded := func(name string) bool { return name == "no.go" }

	read, skipped, err := Read(root, []string{"a.go", "link.go", "no.go", "out.go"}, excluded)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%s %s", read, skipped); got != "[{a.go code}] [{link.go excluded <nil>} {no.go excluded <nil>} {out.go excluded <nil>}]" {
		t.Error(got)
	}
	for _, name := range []string{"out/secret.go", "folder.go", "missing.go", "../a.go"} {
		if read, _, err := Read(root, []string{"a.go", name}, excluded); err == nil {
			t.Errorf("%s: no error, but %s", name, read)
		}
	}
}

func TestLines(t *testing.T) {
	for code, want := range map[string]int{"": 0, "\n": 1, "a": 1, "a\n": 1, "a\nb": 2, "a\r\n\n": 2} {
		if got := (File{Code: []byte(code)}).Lines(); got != want {
			t.Errorf("%q: %d, want %d", code, got, want)
		}
	}
}
