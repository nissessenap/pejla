package scala

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
)

// isProblem is what comes after the position: the rule, and then a text for people.
var isProblem = regexp.MustCompile(`^\[Pejla\.([a-z-]+)\] `)

// output is what one run of Scalafix gave.
type output struct {
	dir     string // where the copies are
	list    []byte // from our rule
	printed string
	exit    int
}

// read gives a result for each file, by its name. Every file must be in the list or have an error, and the exit code
// must agree. If not, this is a Scalafix that pejla can't read, and a problem could look accepted.
func (o output) read(all []files.File) (map[string]*result, error) {
	results, err := readList(o.list, len(all))
	if err != nil {
		return nil, err
	}
	problems, broken, err := readPrinted(o.dir, o.printed, results)
	if err != nil {
		return nil, err
	}
	if o.exit != exitCode(problems, broken) {
		return nil, fmt.Errorf("scalafix gave exit code %d, but pejla read %d problems and %d broken files in: %s", o.exit, problems, broken, o.printed)
	}
	byName := map[string]*result{}
	for i, f := range all {
		if results[i] == nil {
			return nil, fmt.Errorf("scalafix said nothing about %s", f.Name)
		}
		byName[f.Name] = results[i]
	}
	return byName, nil
}

func readList(list []byte, total int) ([]*result, error) {
	results := make([]*result, total)
	for line := range bytes.Lines(list) {
		r := &result{shown: map[shown]bool{}}
		if err := json.Unmarshal(line, r); err != nil {
			return nil, fmt.Errorf("the list from the Scala rule: %w", err)
		}
		i, err := number(filepath.Base(r.File), total)
		if err != nil {
			return nil, err
		}
		results[i] = r
	}
	return results, nil
}

// exitCode is what Scalafix should give.
func exitCode(problems, broken int) int {
	code := 0
	if problems > 0 {
		code |= exitProblems
	}
	if broken > 0 {
		code |= exitParseError
	}
	return code
}

// readPrinted adds what Scalafix printed to the results. Between the messages are lines of code, which don't start
// with a path in dir.
func readPrinted(dir, printed string, results []*result) (problems, broken int, err error) {
	isMessage := regexp.MustCompile(`^` + regexp.QuoteMeta(dir) + `/(?:\./)?([^/:]+):(\d+):(\d+): error: (.*)$`)
	for line := range strings.Lines(printed) {
		m := isMessage.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		i, err := number(m[1], len(results))
		if err != nil {
			return 0, 0, err
		}
		problem := isProblem.FindStringSubmatch(m[4])
		if problem == nil {
			if results[i] != nil { // parsed, so what is this?
				return 0, 0, fmt.Errorf("scalafix: %s", m[4])
			}
			results[i] = &result{broken: fmt.Sprintf("%s:%s: %s", m[2], m[3], m[4])}
			broken++
			continue
		}
		at := shown{rule: problem[1]}
		at.line, _ = strconv.Atoi(m[2])
		at.column, _ = strconv.Atoi(m[3])
		if results[i] == nil || !results[i].has(at) {
			return 0, 0, errors.New("not in the list from the Scala rule: " + strings.TrimSpace(line))
		}
		results[i].shown[at] = true
		problems++
	}
	return problems, broken, nil
}

// has says if the rule listed a value for the problem.
func (r *result) has(at shown) bool {
	return slices.ContainsFunc(r.Functions, func(f function) bool {
		_, measured := f.Values[at.rule]
		return measured && at == shown{f.FirstLine, f.Column, at.rule}
	})
}

// number reads which file a copy is, from its name.
func number(name string, total int) (int, error) {
	i, err := strconv.ParseUint(strings.TrimSuffix(name, ".scala"), 10, 31)
	if err != nil || int(i) >= total {
		return 0, fmt.Errorf("scalafix: unexpected file %q", name)
	}
	return int(i), nil
}
