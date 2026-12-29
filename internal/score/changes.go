package score

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// Changes counts the problems that only one of two reports has. They are the ones that lower the score, so also accepted ones.
// A problem is the same if it has the same rule in the same function, or for a copy in the same functions and files. It can have
// got better or worse. If its function or file was renamed, it counts as both added and gone.
func Changes(before, after []format.Problem) (added, gone int) {
	left := map[string]int{}
	for _, p := range after {
		if slices.ContainsFunc(p.Places, notTest) {
			left[identityOf(p)]++
		}
	}
	for _, p := range before {
		if slices.ContainsFunc(p.Places, notTest) {
			left[identityOf(p)]--
		}
	}
	for _, n := range left {
		added += max(0, n)
		gone += max(0, -n)
	}
	return added, gone
}

// identityOf has no lines, as those change with the code above.
func identityOf(p format.Problem) string {
	var places []string
	for _, at := range p.Places {
		name := ""
		if at.Function != nil {
			name = *at.Function
		}
		places = append(places, at.File+"\x00"+name)
	}
	slices.Sort(places)
	return p.Rule + "\x00" + strings.Join(places, "\x00")
}
