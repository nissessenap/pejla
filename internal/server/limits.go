package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// ownLimit is one that a repo has changed.
type ownLimit struct {
	Rule     string
	Value    int
	Defaults string // such as 80 in Go and 70 in Python and Scala
}

// ownLimitsOf puts the languages together, as a repo has one value for all of them.
func ownLimitsOf(limits []format.Limit) []ownLimit {
	var own []ownLimit
	for _, l := range limits {
		if !slices.ContainsFunc(own, func(o ownLimit) bool { return o.Rule == l.Rule }) {
			own = append(own, ownLimit{l.Rule, l.Value, defaultsOf(l.Rule, limits)})
		}
	}
	return own
}

func defaultsOf(rule string, limits []format.Limit) string {
	var values []int
	languages := map[int][]string{}
	for _, l := range limits {
		if l.Rule != rule {
			continue
		}
		if l.Language == "" {
			return fmt.Sprint(l.Default)
		}
		if languages[l.Default] == nil {
			values = append(values, l.Default)
		}
		languages[l.Default] = append(languages[l.Default], l.Language)
	}
	var parts []string
	for _, value := range values {
		parts = append(parts, fmt.Sprintf("%d in %s", value, listOf(languages[value])))
	}
	return listOf(parts)
}

// listOf writes them as a, b and c.
func listOf(all []string) string {
	last := len(all) - 1
	if last < 1 {
		return strings.Join(all, "")
	}
	return strings.Join(all[:last], ", ") + " and " + all[last]
}
