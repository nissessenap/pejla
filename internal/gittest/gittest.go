// Package gittest keeps the git in tests away from the machine's own settings and repos.
package gittest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Isolate turns off the machine's git config, and sets who commits. In a git hook, GIT_DIR and others point at the
// repo that is worked in, so without this a test could write to it.
func Isolate(t *testing.T) {
	t.Helper()
	for _, setting := range os.Environ() {
		if name, _, _ := strings.Cut(setting, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, "") // puts it back after the test
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"XDG_CONFIG_HOME":         t.TempDir(), // has an ignore file too
		"GIT_CEILING_DIRECTORIES": filepath.Dir(t.TempDir()),
		"GIT_AUTHOR_NAME":         "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(name, value)
	}
}
