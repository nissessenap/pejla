package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/review"
	"github.com/NissesSenap/pejla/internal/version"
)

const (
	exitOK       = 0
	exitProblems = 1
	exitError    = 2
)

const usage = `pejla review --base <ref> lists the problems in the Go, Python, Scala and TypeScript functions that a change touched.
pejla review --all lists the problems in the whole repo.
pejla report sends the numbers for the last commit, and never code, to your own server. See pejla report --help.
pejla serve is that server. See pejla serve --help.
pejla version writes which version this is.

Both kinds of review read the files on disk, also those not yet added to git. --base compares them with the commit where HEAD left <ref>.
Copied code and similar functions are listed with --base if the change touched one of them.

A file called .pejla.yml in the root of the repo can leave out files and change the limits. See docs/guide.md.

Exit code: 0, or 1 for problems with --fail, or 2 when something could not be checked.
If a file that it looks at can't be parsed, the others are still reviewed, but the exit code is then always 2.

`

func main() {
	// So that an interrupted run stops git too.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

type options struct {
	base                              string
	all, json, github, accepted, fail bool
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("pejla review", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage); flags.PrintDefaults() }
	// No default base, as a wrong guess would hide problems.
	flags.StringVar(&o.base, "base", "", "branch, tag or commit to compare with, such as origin/main")
	flags.BoolVar(&o.all, "all", false, "check every function in the repo, and not only what a change touched")
	flags.BoolVar(&o.json, "json", false, "write the format in docs/format.md. Accepted problems are always in it")
	flags.BoolVar(&o.github, "github", false, "for GitHub Actions: also write a warning for each problem that nobody accepted, and add the report to the job summary")
	flags.BoolVar(&o.accepted, "accepted", false, "also show accepted problems, such as those with //nolint or pejla:accept, and count them for --fail")
	// Problems are a warning by default, so that turning pejla on breaks no CI. Errors always fail.
	flags.BoolVar(&o.fail, "fail", false, "exit with 1 when there are problems")

	if err := flags.Parse(args); err != nil {
		return o, err
	}
	return o, validate(o, flags)
}

func validate(o options, flags *flag.FlagSet) error {
	if given(flags, "base") == o.all || flags.NArg() > 0 {
		return errors.New("review needs either --base <ref> or --all, and no other arguments. See pejla --help")
	}
	if !o.all && o.base == "" {
		return errors.New("--base is empty")
	}
	if o.json && o.github {
		return errors.New("--json and --github can't be used together")
	}
	return nil
}

// given says if the user wrote the flag, also with an empty value.
func given(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	command := "review"
	if len(args) > 0 && args[0] == "--version" {
		args = []string{"version"}
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	if command != "serve" { // which finishes what it is doing first
		// Not everything looks at ctx, so don't wait for long.
		stop := context.AfterFunc(ctx, func() { time.Sleep(3 * time.Second); os.Exit(exitError) })
		defer stop()
	}
	switch command {
	case "review":
		return runReview(ctx, args, stdout, stderr)
	case "report":
		return runReport(ctx, args, stdout, stderr)
	case "serve":
		return runServe(ctx, args, stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, "pejla "+version.String())
		return exitOK
	}
	fmt.Fprintf(stderr, "pejla: unknown command %q, only review, report, serve and version exist\n", command)
	return exitError
}

func runReview(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, err := parseArgs(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	var problems int
	if err == nil {
		problems, err = reviewTo(ctx, stdout, o)
	}
	if err != nil {
		if o.github { // in the same stream as the report, as GitHub reads no commands until the end of that
			stderr = stdout
		}
		fmt.Fprintln(stderr, errorLine(err, o.github))
		return exitError
	}
	if o.fail && problems > 0 {
		return exitProblems
	}
	return exitOK
}

func errorLine(err error, github bool) string {
	if github {
		return githubError(err)
	}
	return "pejla: " + escape(err.Error())
}

// reviewTo writes the review, and gives the number of problems that count. If some files are broken, the others are in the
// review, and there is an error too.
func reviewTo(ctx context.Context, w io.Writer, o options) (int, error) {
	report, err := measure(ctx, o)
	if err != nil {
		return 0, err
	}
	shown := show(report, o.accepted)
	switch {
	case o.json:
		err = writeJSON(w, report)
	case o.github:
		err = writeGitHub(w, text(report, shown, o.all), show(report, false))
	default:
		_, err = io.WriteString(w, text(report, shown, o.all))
	}
	if err != nil {
		return 0, err
	}
	return len(shown), report.Complete()
}

func writeJSON(w io.Writer, value any) error {
	out := json.NewEncoder(w)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	return out.Encode(value)
}

func measure(ctx context.Context, o options) (*format.Report, error) {
	if o.all {
		return review.All(ctx, ".")
	}
	return review.Run(ctx, ".", o.base)
}
