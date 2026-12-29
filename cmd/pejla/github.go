package main

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// maxWarnings is how many warnings GitHub shows from one step. It drops the rest without saying so.
const maxWarnings = 10

// maxSummary is in bytes. GitHub takes 1 MiB from a step, and other commands in it can write there too.
const maxSummary = 1_000_000

// The characters that end a workflow command, or a property such as the file name in one.
var (
	messageEscaper  = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	propertyEscaper = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
)

// writeGitHub writes the report to the log and to the job summary, and a warning for each of the problems.
func writeGitHub(w io.Writer, report string, problems []format.Problem) error {
	if err := addToSummary(os.Getenv("GITHUB_STEP_SUMMARY"), report); err != nil {
		return err
	}
	// A line in the report starts with a file name, and that can look like a command. So GitHub must not read
	// commands there. The token is random, as a file name could otherwise have it and turn them on again.
	token := rand.Text()
	_, err := fmt.Fprintf(w, "::stop-commands::%s\n%s::%s::\n%s", token, report, token, warnings(problems))
	return err
}

// githubError shows the error on the pull request. As a plain line, a file name with ##[error] in it would be a command.
func githubError(err error) string {
	return "::error title=pejla::" + messageEscaper.Replace(escape(err.Error()))
}

// addToSummary does nothing without a path, as when someone tries --github on their own machine.
func addToSummary(path, report string) error {
	if path == "" {
		return nil
	}
	// Other steps can have written to the file before.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("job summary: %w", err)
	}
	_, err = fmt.Fprintf(f, "```\n%s```\n", forSummary(report))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("job summary: %w", err)
	}
	return nil
}

// forSummary leaves out the middle of a very long report, as GitHub shows nothing at all of a summary over 1 MiB. The end says
// how many problems there are and what was not checked, unless that list is very long too.
func forSummary(report string) string {
	if len(report) <= maxSummary {
		return report
	}
	start, end := report[:maxSummary*9/10], report[len(report)-maxSummary/10:]
	return start[:strings.LastIndexByte(start, '\n')+1] +
		"\nThe report is too long to show here, so lines are missing. The log of the job has all of them.\n\n" +
		end[strings.IndexByte(end, '\n')+1:]
}

func warnings(problems []format.Problem) string {
	listed := problems
	if len(problems) > maxWarnings {
		listed = problems[:maxWarnings-1] // the last one says how many more there are
	}
	var b strings.Builder
	for _, p := range listed {
		b.WriteString(warning(p))
	}
	if more := len(problems) - len(listed); more > 0 {
		fmt.Fprintf(&b, "::warning title=pejla::%d more problems, see the job summary\n", more)
	}
	return b.String()
}

func warning(p format.Problem) string {
	// Point at a place that nobody accepted, if there is one.
	i := max(0, slices.IndexFunc(p.Places, func(p format.Place) bool { return p.Accepted == nil }))
	at := p.Places[i]
	line := at.Line
	if line == 0 {
		line = at.FirstLine
	}
	in := escape(cmp.Or(at.FunctionName(), at.File))
	others := slices.Concat(p.Places[:i], p.Places[i+1:])
	switch p.Rule {
	case format.Copy:
		in = "the same as " + andMore(others)
	case format.Similar:
		in = escape(at.FunctionName()) + " is like " + andMore(others)
	}
	return fmt.Sprintf("::warning file=%s,line=%d,title=pejla::%s\n",
		propertyEscaper.Replace(at.File), line, messageEscaper.Replace(measured(p)+": "+in))
}

// andMore says where the other places are. The report has all of them.
func andMore(others []format.Place) string {
	s := linesOf(others[0])
	if more := len(others) - 1; more > 0 {
		s += fmt.Sprintf(" and %d more", more)
	}
	return s
}
