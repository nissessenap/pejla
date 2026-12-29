// Package version says which version of pejla this is.
package version

import (
	"errors"
	"path"
	"runtime/debug"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// release is set by scripts/build-program.sh. Go itself doesn't see a tag without a v, such as 0.1.0, as a version.
var release string

// String gives the release without a v, such as 0.1.0, or what Go knows about the commit it was built from.
func String() string {
	if release != "" {
		return release
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "unknown"
}

// Linter gives the version of a linter or parser that is built in, from go.mod, as the list in a report. The name is the last
// part of its module.
func Linter(name string) ([]format.Linter, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if path.Base(dep.Path) == name {
				return []format.Linter{{Name: name, Version: strings.TrimPrefix(dep.Version, "v")}}, nil
			}
		}
	}
	return nil, errors.New("pejla was built without the version of " + name)
}
