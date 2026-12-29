package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	gitcli "github.com/NissesSenap/pejla/internal/git"
	"github.com/NissesSenap/pejla/internal/review"
	"github.com/NissesSenap/pejla/internal/send"
)

const reportUsage = `pejla report measures the last commit in the repo and sends the numbers to the server in PEJLA_SERVER.

It sends names of files and functions, the types of parameters, numbers, and the reasons for accepting problems. Never code.
It also sends the names of those who changed each file in the last 12 months, and how many commits they made, but no email addresses.
And it sends which files often change in the same commit, and how many commits changed each function.
It only sends from GitHub Actions, in a job with the permission id-token: write, and needs all of git's history.
The exception is a server on the same computer, for trying it: PEJLA_SERVER=http://localhost:8080. See pejla serve --help.

Exit code: 0, or 2 when something could not be measured or sent.

`

func runReport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("pejla report", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, reportUsage); flags.PrintDefaults() }
	dryRun := flags.Bool("dry-run", false, "write what would be sent, and send nothing. Works everywhere")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err == nil && flags.NArg() > 0 {
		err = errors.New("report takes no arguments. See pejla report --help")
	}
	if err == nil {
		err = report(ctx, stdout, *dryRun)
	}
	if err != nil {
		fmt.Fprintln(stderr, errorLine(err, os.Getenv("GITHUB_ACTIONS") == "true"))
		return exitError
	}
	return exitOK
}

func report(ctx context.Context, stdout io.Writer, dryRun bool) error {
	var sender *send.Sender
	if !dryRun {
		var err error
		if sender, err = send.FromEnv(os.Getenv); err != nil {
			return err
		}
		if sender.Repo, err = gitcli.Name(ctx, "."); err != nil {
			return err
		}
	}
	document, err := review.Commit(ctx, ".", time.Now())
	if err != nil {
		return err
	}
	if dryRun {
		return writeJSON(stdout, document)
	}
	if err := sender.Send(ctx, document); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Sent the numbers for %d functions and %d problems in %s.\n",
		len(document.Report.Functions), len(document.Report.Problems), document.Commit[:12])
	return err
}
