package server

import (
	"fmt"
	"path"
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

// ownLimitsOf puts the languages together, as a repo has one value for all of them. It leaves out those that aren't changed.
func ownLimitsOf(limits []format.Limit) []ownLimit {
	var own []ownLimit
	for _, l := range limits {
		same := func(o ownLimit) bool { return o.Rule == l.Rule && o.Value == l.Value }
		if l.Value != l.Default && !slices.ContainsFunc(own, same) {
			own = append(own, ownLimit{l.Rule, l.Value, defaultsOf(l, limits)})
		}
	}
	return own
}

// defaultsOf is for all languages where the limit is changed to the same.
func defaultsOf(own format.Limit, limits []format.Limit) string {
	if own.Language == "" {
		return fmt.Sprint(own.Default)
	}
	var defaults []int
	languages := map[int][]string{}
	for _, l := range limits {
		if l.Rule != own.Rule || l.Value != own.Value || l.Value == l.Default {
			continue
		}
		if languages[l.Default] == nil {
			defaults = append(defaults, l.Default)
		}
		languages[l.Default] = append(languages[l.Default], l.Language)
	}
	var parts []string
	for _, value := range defaults {
		parts = append(parts, fmt.Sprintf("%d in %s", value, listOf(languages[value])))
	}
	return listOf(parts)
}

// limitsFor gives those that matter for a file.
func limitsFor(file string, limits []format.Limit) []format.Limit {
	language := format.TypeScript // which has several endings
	switch path.Ext(file) {
	case ".go":
		language = format.Go
	case ".py":
		language = format.Python
	case ".scala":
		language = format.Scala
	}
	return slices.DeleteFunc(slices.Clone(limits), func(l format.Limit) bool { return l.Language != "" && l.Language != language })
}

// listOf writes them as a, b and c.
func listOf(all []string) string {
	last := len(all) - 1
	if last < 1 {
		return strings.Join(all, "")
	}
	return strings.Join(all[:last], ", ") + " and " + all[last]
}
