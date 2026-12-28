package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/python"
	"github.com/NissesSenap/pejla/internal/scala"
)

// show picks the problems to list: those that nobody accepted, or all.
func show(r *format.Report, accepted bool) []format.Problem {
	var shown []format.Problem
	for _, p := range r.Problems {
		if is, _ := p.Accepted(); accepted || !is {
			shown = append(shown, p)
		}
	}
	return shown
}

// text writes the problems, together for each function or group of copies, and then what was left out.
func text(r *format.Report, shown []format.Problem, all bool) string {
	var b strings.Builder
	last := ""
	for _, p := range shown {
		w, d := where(p.Places[0]), details(p.Places[0])
		if p.Rule == format.Copy {
			w, d = places(p.Places), ""
		}
		if w != last {
			fmt.Fprintln(&b, w)
			last = w
		}
		fmt.Fprintf(&b, "  %s%s\n", measured(p), d)
	}
	if len(shown) > 0 {
		b.WriteString("\n")
	}
	functions := "Functions touched"
	if all {
		functions = "Functions"
	}
	fmt.Fprintf(&b, "Problems: %d. %s: %d.\n", len(shown), functions, len(r.Functions))
	b.WriteString(leftOut(r, len(shown)))
	return b.String()
}

func measured(p format.Problem) string {
	return fmt.Sprintf("%s %d, should be below %d", p.Rule, p.Value, p.Limit)
}

func where(p format.Place) string {
	s := fmt.Sprintf("%s:%d", escape(p.File), p.FirstLine)
	if name := p.FunctionName(); name != "" {
		s += " " + escape(name)
	}
	return s
}

// places gives a line for each place of a copy, as some of them can be accepted and others not.
func places(all []format.Place) string {
	var lines []string
	for _, p := range all {
		lines = append(lines, linesOf(p)+details(p))
	}
	return strings.Join(lines, "\n")
}

func linesOf(p format.Place) string {
	return fmt.Sprintf("%s:%d-%d", escape(p.File), p.FirstLine, p.LastLine)
}

func details(p format.Place) string {
	s := ""
	if p.Line > 0 {
		s += fmt.Sprintf(", see line %d", p.Line)
	}
	if p.Accepted != nil {
		s += fmt.Sprintf(", accepted: %q", p.Accepted.Reason)
	}
	return s
}

// leftOut says what the list of problems doesn't cover, so that a short list doesn't look better than it is.
func leftOut(r *format.Report, shown int) string {
	var b strings.Builder
	b.WriteString(brokenFiles(r.Skipped))
	if hidden := len(r.Problems) - shown; hidden > 0 {
		fmt.Fprintf(&b, "Accepted problems not shown: %d. List them with --accepted.\n", hidden)
	}
	if general := count(r.Problems, func(p format.Problem) bool { _, g := p.Accepted(); return g }); general > 0 {
		fmt.Fprintf(&b, "Accepted by a comment that doesn't name what it accepts, so it may be about something else: %d.\n", general)
	}
	generated, excluded := skippedAs(r, format.Generated), skippedAs(r, format.Excluded)
	if generated+excluded > 0 {
		fmt.Fprintf(&b, "Files skipped: %d generated, %d excluded. --json lists them.\n", generated, excluded)
	}
	var linters []string
	for _, l := range r.Linters {
		linters = append(linters, l.Name+" "+l.Version)
	}
	if len(linters) > 0 {
		fmt.Fprintf(&b, "Measured with %s.\n", strings.Join(linters, " and "))
	}
	for _, l := range r.Linters {
		if name := withoutFileLength[l.Name]; name != "" {
			fmt.Fprintf(&b, "Not checked yet: the length of %s files.\n", name)
		}
	}
	return b.String()
}

// withoutFileLength has the languages where that isn't measured, by what reads them.
var withoutFileLength = map[string]string{python.Language.Parser: "Python", scala.Language.Parser: "Scala"}

// brokenFiles names them here too, as the errors are not in the job summary on GitHub.
func brokenFiles(skipped []format.Skipped) string {
	var b strings.Builder
	for _, s := range skipped {
		if s.Reason == format.Broken {
			fmt.Fprintf(&b, "NOT CHECKED, or only partly, because of an error: %s\n", escape(s.File))
		}
	}
	return b.String()
}

func skippedAs(r *format.Report, reason string) int {
	return count(r.Skipped, func(s format.Skipped) bool { return s.Reason == reason })
}

func count[T any](list []T, is func(T) bool) int {
	n := 0
	for _, v := range list {
		if is(v) {
			n++
		}
	}
	return n
}

// escape makes characters visible that could change what a terminal or a CI log shows. File names can have them, and in Scala names of functions too.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strconv.IsPrint(r) {
			b.WriteRune(r)
		} else {
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		}
	}
	return b.String()
}
