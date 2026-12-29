// Package settings reads .pejla.yml, which a repo can have in its root.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v4"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// File is the name, from the root of the repo.
const File = ".pejla.yml"

// Settings is what a repo has chosen. The zero value is for a repo without the file.
type Settings struct {
	Exclude []string `yaml:"exclude"`
	// Limits only has those that the repo changes, for all its languages.
	Limits limits.Changed `yaml:"limits"`
}

// Read gives the settings as they are on disk.
func Read(root *os.Root) (Settings, error) {
	info, err := root.Lstat(File)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	if !info.Mode().IsRegular() { // a link is an error in a commit too
		return Settings{}, fmt.Errorf("%s is not a regular file", File)
	}
	code, err := root.ReadFile(File)
	if err != nil {
		return Settings{}, err
	}
	return Parse(code)
}

// Parse reads the content of the file. What it doesn't know is an error, so that a misspelled setting is noticed.
func Parse(code []byte) (Settings, error) {
	var documents []Settings // none if the file is empty or only has comments
	if err := yaml.Load(code, &documents, yaml.WithAllDocuments(), yaml.WithKnownFields()); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", File, err)
	}
	if len(documents) == 0 {
		return Settings{}, nil
	}
	if len(documents) > 1 {
		return Settings{}, fmt.Errorf("%s: has more than one YAML document", File)
	}
	for i, pattern := range documents[0].Exclude {
		clean := strings.TrimSuffix(pattern, "/")
		if err := check(clean); err != nil {
			return Settings{}, fmt.Errorf("%s: can't exclude %q: %w", File, pattern, err)
		}
		documents[0].Exclude[i] = clean
	}
	for _, rule := range slices.Sorted(maps.Keys(documents[0].Limits)) {
		if err := checkLimit(rule, documents[0].Limits[rule]); err != nil {
			return Settings{}, fmt.Errorf("%s: can't set the limit %s: %w", File, rule, err)
		}
	}
	return documents[0], nil
}

// leastSimilar is the lowest limit for similar functions. With less in common they aren't similar, and every function would be compared with most others.
const leastSimilar = 50

func checkLimit(rule string, value int) error {
	switch {
	case !slices.Contains(limits.Rules(), rule):
		return fmt.Errorf("the rules with a limit are %s", strings.Join(limits.Rules(), ", "))
	case rule == format.Similar && (value < leastSimilar || value > 100):
		return fmt.Errorf("%d is not a percentage from %d to 100", value, leastSimilar)
	case value < 1:
		return fmt.Errorf("%d is not at least 1, and the limit is the first value that is a problem", value)
	}
	return nil
}

// check finds patterns that would never match anything.
func check(pattern string) error {
	switch {
	case strings.HasPrefix(pattern, "!"):
		return errors.New("a pattern can't start with !, as there is no way to take a file back in")
	case pattern == "." || !fs.ValidPath(pattern):
		return errors.New("write the path from the root of the repo, without / or . first")
	case !doublestar.ValidatePattern(pattern):
		return errors.New("the pattern is not valid")
	}
	return nil
}

// Excludes says if the file, or a folder that it is in, matches one of the patterns.
func (s Settings) Excludes(name string) bool {
	return slices.ContainsFunc(s.Exclude, func(pattern string) bool {
		return doublestar.MatchUnvalidated(pattern+"/**", name) // which matches the pattern itself too
	})
}
