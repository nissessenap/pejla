package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/send"
	"github.com/NissesSenap/pejla/internal/server"
	"github.com/NissesSenap/pejla/internal/store"
	"github.com/NissesSenap/pejla/internal/telemetry"
)

const serveUsage = `pejla serve takes reports from pejla report, and stores them in Postgres.

It has no login. Run a login proxy in front, and let nobody else reach it. See docs/server.md.

All settings come from the environment:

  PEJLA_DATABASE_URL  Postgres, such as postgres://pejla:password@localhost/pejla
  PEJLA_ADDRESS       the address that repos have in PEJLA_SERVER, such as https://pejla.example.com
  PEJLA_OWNERS        IDs of the GitHub organisations whose repos may send, with a comma between.
                      gh api users/NAME --jq .id gives the ID
  PEJLA_BRANCH        the branch that may send. Default main
  PEJLA_BRANCHES      other branches for some repos, by ID, such as 123=master,456=trunk
  PEJLA_LISTEN        where to listen. Default 127.0.0.1:8080

It sends traces and metrics to an OpenTelemetry collector if OTEL_EXPORTER_OTLP_ENDPOINT has its address, such as
http://localhost:4318. See docs/server.md for the other settings.

pejla serve --local is for trying it on one computer, without GitHub or a login. It needs only PEJLA_DATABASE_URL, with a
database that no real server uses. It believes what is sent, and answers only the same computer.
Coding agents can ask it at /mcp.
`

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("pejla serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, serveUsage) }
	local := flags.Bool("local", false, "")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err == nil && flags.NArg() > 0 {
		err = errors.New("serve takes no arguments. See pejla serve --help")
	}
	var s settings
	if err == nil {
		s, err = readSettings(os.Getenv, *local)
	}
	if err == nil {
		err = serve(ctx, s, stdout)
	}
	if err != nil {
		fmt.Fprintln(stderr, errorLine(err, false))
		return exitError
	}
	return exitOK
}

type settings struct {
	database, listen string
	local            bool
	rules            identity.Rules // not when it's local
	telemetry        telemetry.Settings
}

func readSettings(getenv func(string) string, local bool) (settings, error) {
	s := settings{database: getenv("PEJLA_DATABASE_URL"), listen: cmp.Or(getenv("PEJLA_LISTEN"), "127.0.0.1:8080")}
	if s.database == "" {
		return s, errors.New("PEJLA_DATABASE_URL is not set. See pejla serve --help")
	}
	var err error
	if s.telemetry, err = telemetry.Read(getenv); err != nil {
		return s, err
	}
	if local {
		s.local = true
		return s, checkLocal(s.listen, getenv)
	}
	address, err := send.Address("PEJLA_ADDRESS", getenv("PEJLA_ADDRESS"))
	if err != nil {
		return s, err
	}
	owners, err := readOwners(getenv("PEJLA_OWNERS"))
	if err != nil {
		return s, err
	}
	branches, err := readBranches(getenv("PEJLA_BRANCHES"))
	if err != nil {
		return s, err
	}
	s.rules = identity.Rules{Address: address, Owners: owners, Branch: cmp.Or(getenv("PEJLA_BRANCH"), "main"), Branches: branches}
	return s, nil
}

// checkLocal makes it hard to use --local by mistake for a server that others can reach.
func checkLocal(listen string, getenv func(string) string) error {
	if !send.IsLocal(listen) {
		return errors.New("with --local, PEJLA_LISTEN must be on this computer, such as 127.0.0.1:8080")
	}
	for _, name := range []string{"PEJLA_ADDRESS", "PEJLA_OWNERS", "PEJLA_BRANCH", "PEJLA_BRANCHES"} {
		if getenv(name) != "" {
			return fmt.Errorf("%s is for a real server, and can't be used with --local", name)
		}
	}
	return nil
}

func readOwners(list string) ([]int64, error) {
	var owners []int64
	for owner := range strings.SplitSeq(list, ",") {
		id, err := readID(owner)
		if err != nil {
			return nil, fmt.Errorf("PEJLA_OWNERS must have IDs of GitHub organisations, with a comma between: %w", err)
		}
		owners = append(owners, id)
	}
	return owners, nil
}

func readBranches(list string) (map[int64]string, error) {
	branches := map[int64]string{}
	if list == "" {
		return branches, nil
	}
	for pair := range strings.SplitSeq(list, ",") {
		repo, branch, _ := strings.Cut(strings.TrimSpace(pair), "=")
		id, err := readID(repo)
		if err != nil || branch == "" {
			return nil, fmt.Errorf("PEJLA_BRANCHES must be like 123=master,456=trunk, with IDs of repos, and has %q", pair)
		}
		branches[id] = branch
	}
	return branches, nil
}

func readID(s string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("%q is not an ID", s)
	}
	return id, nil
}

// serve runs until ctx is done, and then has 10 seconds to finish the reports that it is reading.
func serve(ctx context.Context, s settings, stdout io.Writer) error {
	log := slog.New(slog.NewJSONHandler(stdout, nil))
	flush, err := telemetry.Start(ctx, s.telemetry, log)
	if err != nil {
		return err
	}
	defer func() {
		last, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		flush(last)
	}()
	db, err := store.Open(ctx, s.database, s.local)
	if err != nil {
		return err
	}
	defer db.Close()
	listener, err := net.Listen("tcp", s.listen)
	if err != nil {
		return err
	}
	answers := &server.Server{Identity: identity.New(s.rules, identity.GitHub, otelhttp.NewTransport(http.DefaultTransport)), Store: db, Log: log}
	if s.local {
		answers.Identity, answers.Address = identity.Local{}, "http://"+listener.Addr().String()
	}
	handler := answers.Handler()
	if s.local {
		handler = server.Local(handler)
	}
	web := &http.Server{
		Handler: handler, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
	}
	stopped := make(chan error, 1)
	context.AfterFunc(ctx, func() {
		last, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := web.Shutdown(last)
		if err != nil {
			err = errors.Join(err, web.Close()) // so that nothing holds on to the database
		}
		stopped <- err
	})
	log.Info("listening", "address", listener.Addr().String(), "local", s.local, "traces", s.telemetry.Traces, "metrics", s.telemetry.Metrics)
	if err := web.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-stopped
}
