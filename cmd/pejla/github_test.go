package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

const summaryEnv = "GITHUB_STEP_SUMMARY"

func TestGitHub(t *testing.T) {
	const warning = "::warning file=a.go,line=3,title=pejla::arguments 5, should be below 5: touched\n"
	inRepo(t)
	for _, c := range []struct {
		name, code, args string
		exit             int
		want             string // the warnings
	}{
		{"no problems", before, "", exitOK, ""},
		{"warn", changed, "", exitOK, warning},
		{"fail", changed, "--fail", exitProblems, warning},
		{"accepted only in the report", changed, "--accepted", exitOK, warning},
	} {
		t.Run(c.name, func(t *testing.T) {
			summary := filepath.Join(t.TempDir(), "summary")
			t.Setenv(summaryEnv, summary)
			if err := os.WriteFile(summary, []byte("another step\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			write(t, "a.go", c.code)
			_, report, _ := pejla(t, "--base main "+c.args)
			exit, stdout, stderr := pejla(t, "--base main --github "+c.args)
			if exit != c.exit || stderr != "" {
				t.Errorf("exit %d, want %d. %s", exit, c.exit, stderr)
			}
			log, warnings := splitLog(t, stdout)
			if log != report {
				t.Errorf("the log has\n%s\nwant\n%s", log, report)
			}
			if warnings != c.want {
				t.Errorf("warnings\n%s\nwant\n%s", warnings, c.want)
			}
			if got, want := read(t, summary), "another step\n```\n"+report+"```\n"; got != want {
				t.Errorf("summary\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestGitHubAll(t *testing.T) {
	inRepo(t)
	t.Setenv(summaryEnv, "")
	exit, stdout, stderr := pejla(t, "--all --github --fail")
	if exit != exitProblems || stderr != "" {
		t.Errorf("exit %d: %s", exit, stderr)
	}
	log, warnings := splitLog(t, stdout)
	if !strings.Contains(log, "Problems: 2. Functions: 3.\n") {
		t.Errorf("the log has\n%s", log)
	}
	const rest = ",title=pejla::arguments 5, should be below 5: "
	if want := "::warning file=a.go,line=3" + rest + "touched\n::warning file=a.go,line=7" + rest + "other\n"; warnings != want {
		t.Errorf("warnings\n%s\nwant\n%s", warnings, want)
	}
}

func TestGitHubErrors(t *testing.T) {
	inRepo(t)
	summary := filepath.Join(t.TempDir(), "summary")
	for _, c := range []struct{ name, code, args, summary, want string }{
		{"with json", changed, "--base main --github --json", summary, "--json and --github"},
		{"no summary file", changed, "--base main --github", filepath.Join(summary, "missing"), "job summary: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(summaryEnv, c.summary)
			write(t, "a.go", c.code)
			exit, stdout, stderr := pejla(t, c.args)
			if exit != exitError || stderr != "" {
				t.Errorf("exit %d, want an error, and only on stdout\n%s", exit, stderr)
			}
			if !strings.Contains(stdout, c.want) {
				t.Errorf("error %q, want %q", stdout, c.want)
			}
			if !strings.HasPrefix(stdout, "::error title=pejla::") || strings.Count(stdout, "\n") != 1 {
				t.Errorf("not one error command: %q", stdout)
			}
			if _, err := os.Stat(summary); err == nil {
				t.Error("an error, but also a job summary")
			}
		})
	}
}

// The other files are still in the job summary, which must say that one is missing.
func TestGitHubBrokenFile(t *testing.T) {
	inRepo(t)
	summary := filepath.Join(t.TempDir(), "summary")
	t.Setenv(summaryEnv, summary)
	write(t, "a.go", changed)
	write(t, "b.go", "package a\nfunc {\n")
	exit, stdout, _ := pejla(t, "--base main --github")
	if exit != exitError {
		t.Errorf("exit %d", exit)
	}
	_, commands := splitLog(t, stdout) // the error must come after the report, where GitHub reads commands again
	checkOutput(t, commands, "::warning file=a.go,line=3", "\n::error title=pejla::could not check everything: b.go:2")
	checkOutput(t, read(t, summary), "a.go:3 touched", "because of an error: b.go\n")
}

// A file name that looks like a command must not become one: not in the warnings, and not in the report above them.
func TestGitHubFileNames(t *testing.T) {
	inRepo(t)
	t.Setenv(summaryEnv, "") // as on a laptop
	write(t, "::error::x.go", changed)
	write(t, "b,line=1\r\n::error::100%.go", changed)
	exit, stdout, stderr := pejla(t, "--base main --github")
	if exit != exitOK {
		t.Fatalf("exit %d: %s", exit, stderr)
	}
	_, warnings := splitLog(t, stdout)
	const rest = ",title=pejla::arguments 5, should be below 5: "
	want := "::warning file=%3A%3Aerror%3A%3Ax.go,line=3" + rest + "touched\n" +
		"::warning file=%3A%3Aerror%3A%3Ax.go,line=7" + rest + "other\n" +
		"::warning file=b%2Cline=1%0D%0A%3A%3Aerror%3A%3A100%25.go,line=3" + rest + "touched\n" +
		"::warning file=b%2Cline=1%0D%0A%3A%3Aerror%3A%3A100%25.go,line=7" + rest + "other\n"
	if warnings != want {
		t.Errorf("got\n%s\nwant\n%s", warnings, want)
	}
}

func TestGitHubError(t *testing.T) {
	got := githubError(errors.New("##[error]100%\n::error::x.go:2"))
	if want := `::error title=pejla::##[error]100%25\n::error::x.go:2`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestWarningCopy(t *testing.T) {
	got := warning(format.Problem{Rule: format.Copy, Value: 19, Limit: 10, Places: []format.Place{
		{File: "a.go", Accepted: &format.Accepted{}}, {File: "b.go", FirstLine: 2}, {File: "c.go"},
	}})
	if want := "::warning file=b.go,line=2,title=pejla::copy 19, should be below 10: the same as a.go:0-0 and 1 more\n"; got != want {
		t.Errorf("got  %swant %s", got, want)
	}
}

func TestWarning(t *testing.T) {
	accepted := &format.Accepted{}
	for _, c := range []struct {
		name   string
		places []format.Place
		want   string
	}{
		{"line in the function", []format.Place{{File: "å b.go", Function: new("(*T).f"), FirstLine: 3, Line: 9}}, "file=å b.go,line=9,title=pejla::length 80, should be below 80: (*T).f"},
		{"function without a name", []format.Place{{File: "a.ts", Function: new(""), FirstLine: 1, Column: 16}}, "file=a.ts,line=1,title=pejla::length 80, should be below 80: (no name, column 16)"},
		{"no function", []format.Place{{File: "a.go", FirstLine: 1}}, "file=a.go,line=1,title=pejla::length 80, should be below 80: a.go"},
		{"no function, special characters", []format.Place{{File: "50%\n:,.go", FirstLine: 1}}, `file=50%25%0A%3A%2C.go,line=1,title=pejla::length 80, should be below 80: 50%25\n:,.go`},
		{"function with special characters", []format.Place{{File: "a.scala", Function: new("a\r\n::error::%"), FirstLine: 1}}, `file=a.scala,line=1,title=pejla::length 80, should be below 80: a\r\n::error::%25`},
		{"first place accepted", []format.Place{{File: "a.go", Accepted: accepted}, {File: "b.go", FirstLine: 2}}, "file=b.go,line=2,title=pejla::length 80, should be below 80: b.go"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := warning(format.Problem{Rule: format.Length, Value: 80, Limit: 80, Places: c.places})
			if want := "::warning " + c.want + "\n"; got != want {
				t.Errorf("got  %swant %s", got, want)
			}
		})
	}
}

func TestMaxWarnings(t *testing.T) {
	problems := make([]format.Problem, 12)
	for i := range problems {
		problems[i].Places = []format.Place{{File: "a.go"}}
	}
	if got := warnings(problems[:10]); strings.Count(got, "\n") != 10 || strings.Contains(got, "more") {
		t.Errorf("10 problems gave\n%s", got)
	}
	got := warnings(problems)
	if strings.Count(got, "\n") != 10 || !strings.HasSuffix(got, "::warning title=pejla::3 more problems, see the job summary\n") {
		t.Errorf("12 problems gave\n%s", got)
	}
}

func TestForSummary(t *testing.T) {
	const line = "a.go:1-2 åäö\n"
	short := strings.Repeat(line, 3)
	if got := forSummary(short); got != short {
		t.Errorf("got %q", got)
	}
	got := forSummary("first\n" + strings.Repeat(line, maxSummary/len(line)) + "last\n")
	if len(got) > maxSummary+200 {
		t.Errorf("%d bytes", len(got))
	}
	if rest := strings.ReplaceAll(got, line, ""); !regexp.MustCompile(`^first\n\nThe report is too long .*\n\nlast\n$`).MatchString(rest) {
		t.Errorf("not whole lines, or something is missing: %.500q", rest)
	}
}

// splitLog gives the report, where GitHub reads no commands, and the warnings after it.
func splitLog(t *testing.T, stdout string) (report, warnings string) {
	t.Helper()
	start := regexp.MustCompile(`^::stop-commands::(\w{20,})\n`).FindStringSubmatch(stdout)
	if start == nil {
		t.Fatalf("commands are not stopped first:\n%s", stdout)
	}
	report, warnings, found := strings.Cut(stdout[len(start[0]):], "::"+start[1]+"::\n")
	if !found {
		t.Fatalf("commands are not started again:\n%s", stdout)
	}
	return report, warnings
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
