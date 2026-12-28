package scala

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
	rule "github.com/NissesSenap/pejla/scalafix"
)

// Exit codes of Scalafix. They are added together when there are several reasons.
const (
	exitParseError  = 2
	exitCommandLine = 4 // also for a rule that it can't compile
	exitProblems    = 64
)

// offline keeps Scalafix from downloading what the rule needs, as pejla makes no network calls. A launcher from
// coursier can still download Scalafix itself, if it never ran before. It has no setting for that.
const offline = "COURSIER_MODE=offline"

// result is what came out for one file: the line that the rule wrote about it, and what Scalafix printed.
type result struct {
	File      string     `json:"file"`
	Functions []function `json:"functions"`
	Comments  []comment  `json:"comments"`

	shown  map[shown]bool
	broken string // why it can't be parsed, with the position first
}

// function is described in scalafix/README.md.
type function struct {
	Name       string         `json:"name"`
	Parameters []string       `json:"parameters"`
	DocLine    int            `json:"doc_line"`
	FirstLine  int            `json:"first_line"`
	Column     int            `json:"column"`
	LastLine   int            `json:"last_line"`
	Values     map[string]int `json:"values"`
	Lines      map[string]int `json:"lines"`
	Suppressed []string       `json:"suppressed"`
}

// shown is a problem that Scalafix printed, so nobody accepted it.
type shown struct {
	line, column int
	rule         string
}

type scalafix struct{ path, version string }

var isVersion = regexp.MustCompile(`^\d+\.\d+\S*$`)

func find(ctx context.Context) (*scalafix, error) {
	path, err := exec.LookPath("scalafix")
	if err != nil {
		return nil, fmt.Errorf("the Scala files need Scalafix, which pejla can't find: %w. How to install it is in docs/guide.md", err)
	}
	if path, err = filepath.Abs(path); err != nil { // it runs in another folder
		return nil, err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), offline)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	version := strings.TrimSpace(string(out))
	if err != nil || !isVersion.MatchString(version) {
		return nil, fmt.Errorf("scalafix --version gave %q (%v): %s", version, err, strings.TrimSpace(stderr.String()))
	}
	return &scalafix{path: path, version: version}, nil
}

// run gives a result for each file, by its name. Scalafix gets copies with a number as name, in a folder of their own.
// So it can't follow a link out of the repo, doesn't see the repo's own config, and no odd file name can confuse us.
func (s *scalafix) run(ctx context.Context, dialect string, all []files.File) (map[string]*result, error) {
	dir, err := os.MkdirTemp("", "pejla")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // only a temporary folder
	if dir, err = realPath(dir); err != nil {
		return nil, err
	}
	if err := prepare(dir, all); err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, s.path, "--syntactic", "--scala-version", dialect, "--charset", "UTF-8",
		"--config", filepath.Join(dir, "scalafix.conf"), "--rules", "file:"+filepath.Join(dir, "Pejla.scala"), filepath.Join(dir, "code"))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), offline, "PEJLA_LIST="+filepath.Join(dir, "list"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := failure(ctx, cmd.Run(), stdout.String()+stderr.String()); err != nil {
		return nil, err
	}
	list, err := os.ReadFile(filepath.Join(dir, "list"))
	if err != nil && !errors.Is(err, os.ErrNotExist) { // it's missing if no file could be parsed
		return nil, err
	}
	return output{filepath.Join(dir, "code"), list, stdout.String(), cmd.ProcessState.ExitCode()}.read(all)
}

// realPath is for TMPDIR, which can be a link or relative. Scalafix runs in another folder, and prints full paths.
func realPath(dir string) (string, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return filepath.Abs(dir)
}

// failure is nil if Scalafix looked at the files, whatever it found.
func failure(ctx context.Context, err error, printed string) error {
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	code := -1
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	}
	if code > 0 && code&^(exitParseError|exitProblems) == 0 {
		return nil
	}
	hint := ""
	if code == exitCommandLine {
		hint = "it can't use our rule. If it has something left to download, see docs/guide.md: "
	}
	return fmt.Errorf("scalafix: %w: %s%s", err, hint, strings.TrimSpace(printed))
}

func prepare(dir string, all []files.File) error {
	var config strings.Builder
	for _, l := range limits.Scala {
		fmt.Fprintf(&config, "Pejla.%s = %d\n", l.Rule, l.Value)
	}
	err := errors.Join(
		os.WriteFile(filepath.Join(dir, "scalafix.conf"), []byte(config.String()), 0o600),
		os.WriteFile(filepath.Join(dir, "Pejla.scala"), rule.Rule, 0o600),
		os.Mkdir(filepath.Join(dir, "code"), 0o700),
	)
	for i, f := range all {
		err = errors.Join(err, os.WriteFile(filepath.Join(dir, "code", strconv.Itoa(i)+".scala"), f.Code, 0o600))
	}
	return err
}
