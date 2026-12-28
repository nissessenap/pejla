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
)

const (
	exitOK       = 0
	exitProblems = 1
	exitError    = 2
)

const usage = `pejla review --base <ref> lists the problems in the Go and Scala functions that a change touched.
pejla review --all lists the problems in the whole repo.

Both read the files on disk, also those not yet added to git. --base compares them with the commit where HEAD left <ref>.
Copied code is listed with --base if the change touched one of the copies.

Exit code: 0, or 1 for problems with --fail, or 2 when something could not be checked.
If a file that it looks at can't be parsed, the others are still reviewed, but the exit code is then always 2.

`

func main() {
	// So that an interrupted run stops Scalafix, and removes its copies of the code.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Not everything looks at ctx, so don't wait for long.
	context.AfterFunc(ctx, func() { time.Sleep(3 * time.Second); os.Exit(exitError) })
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
	// ponytail: no CLI framework until there is more than one subcommand.
	flags := flag.NewFlagSet("pejla review", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage); flags.PrintDefaults() }
	// ponytail: no default base, as a wrong guess would hide problems.
	flags.StringVar(&o.base, "base", "", "branch, tag or commit to compare with, such as origin/main")
	flags.BoolVar(&o.all, "all", false, "check every function in the repo, and not only what a change touched")
	flags.BoolVar(&o.json, "json", false, "write the format in docs/format.md. Accepted problems are always in it")
	flags.BoolVar(&o.github, "github", false, "for GitHub Actions: also write a warning for each problem that nobody accepted, and add the report to the job summary")
	flags.BoolVar(&o.accepted, "accepted", false, "also show accepted problems, such as those with //nolint, scalafix:off or pejla:accept, and count them for --fail")
	// Problems are a warning by default, so that turning pejla on breaks no CI. Errors always fail.
	flags.BoolVar(&o.fail, "fail", false, "exit with 1 when there are problems")

	if len(args) > 0 && args[0] == "review" {
		args = args[1:]
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return o, fmt.Errorf("unknown command %q, only review exists", args[0])
	}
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
	return len(shown), notChecked(report)
}

// notChecked gives an error if any file is broken, so that a review without all files never passes.
func notChecked(report *format.Report) error {
	var all []string
	for _, s := range report.Skipped {
		if s.Reason == format.Broken {
			all = append(all, s.Err.Error())
		}
	}
	if len(all) == 0 {
		return nil
	}
	return fmt.Errorf("could not check everything: %s", strings.Join(all, "; "))
}

func writeJSON(w io.Writer, report *format.Report) error {
	out := json.NewEncoder(w)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	return out.Encode(report)
}

func measure(ctx context.Context, o options) (*format.Report, error) {
	if o.all {
		return review.All(ctx, ".")
	}
	return review.Run(ctx, ".", o.base)
}
