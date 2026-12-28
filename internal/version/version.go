// Package version says which version of pejla this is.
package version

import (
	"runtime/debug"
	"strings"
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
