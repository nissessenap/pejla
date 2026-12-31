package main

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/pgtest"
	"github.com/NissesSenap/pejla/internal/store"
	"github.com/NissesSenap/pejla/internal/telemetry"
)

func env(changes ...string) func(string) string {
	all := map[string]string{"PEJLA_DATABASE_URL": "postgres://x", "PEJLA_ADDRESS": "https://pejla.example.com/", "PEJLA_OWNERS": "42"}
	for i := 0; i < len(changes); i += 2 {
		all[changes[i]] = changes[i+1]
	}
	return func(name string) string { return all[name] }
}

func TestSettings(t *testing.T) {
	got, err := readSettings(env(), false)
	want := settings{"postgres://x", "127.0.0.1:8080", false, identity.Rules{Address: "https://pejla.example.com", Owners: []int64{42}, Branch: "main", Branches: map[int64]string{}}, telemetry.Settings{}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %v", got, err)
	}
	got, err = readSettings(env("PEJLA_OWNERS", "42, 43", "PEJLA_BRANCH", "master", "PEJLA_BRANCHES", "1=main, 2=a/b=c", "PEJLA_LISTEN", ":80"), false)
	want = settings{"postgres://x", ":80", false, identity.Rules{
		Address: "https://pejla.example.com", Owners: []int64{42, 43}, Branch: "master", Branches: map[int64]string{1: "main", 2: "a/b=c"},
	}, telemetry.Settings{}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %v", got, err)
	}
	for _, c := range [][]string{
		{"PEJLA_DATABASE_URL", ""}, {"PEJLA_ADDRESS", ""}, {"PEJLA_ADDRESS", "http://pejla.example.com"}, {"PEJLA_ADDRESS", "https://"}, {"PEJLA_ADDRESS", "https:pejla"}, {"PEJLA_ADDRESS", "https://a?b"},
		{"PEJLA_OWNERS", ""}, {"PEJLA_OWNERS", "acme"}, {"PEJLA_OWNERS", "42,"}, {"PEJLA_OWNERS", "0"},
		{"PEJLA_BRANCHES", "acme/shop=main"}, {"PEJLA_BRANCHES", "1"}, {"PEJLA_BRANCHES", "1="},
	} {
		if got, err := readSettings(env(c...), false); err == nil || !strings.Contains(err.Error(), c[0]) {
			t.Errorf("%q: %+v %v", c, got, err)
		}
	}
}

func TestLocalSettings(t *testing.T) {
	only := func(changes ...string) func(string) string {
		return env(append([]string{"PEJLA_ADDRESS", "", "PEJLA_OWNERS", ""}, changes...)...)
	}
	if got, err := readSettings(only(), true); err != nil || !got.local || got.listen != "127.0.0.1:8080" {
		t.Errorf("got %+v %v", got, err)
	}
	for _, c := range [][]string{
		{"PEJLA_DATABASE_URL", ""}, {"PEJLA_LISTEN", ":8080"}, {"PEJLA_LISTEN", "0.0.0.0:8080"}, {"PEJLA_LISTEN", "192.168.0.1:8080"},
		{"PEJLA_ADDRESS", "https://pejla.example.com"}, {"PEJLA_OWNERS", "42"}, {"PEJLA_BRANCH", "main"}, {"PEJLA_BRANCHES", "1=main"},
	} {
		if got, err := readSettings(only(c...), true); err == nil || !strings.Contains(err.Error(), c[0]) {
			t.Errorf("%q: %+v %v", c, got, err)
		}
	}
}

// start runs pejla serve, and gives its address. stop asks it to stop, and gives the rest of its log.
func start(t *testing.T, args []string, env ...string) (address string, stop func() string) {
	t.Helper()
	cmd := exec.Command(binary, append([]string{"serve"}, args...)...)
	cmd.Env = append(os.Environ(), append(env, "PEJLA_DATABASE_URL="+pgtest.Database(t), "PEJLA_LISTEN=127.0.0.1:0")...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() }) //nolint:errcheck // only if the test stopped early
	lines := bufio.NewReader(stdout)
	line, _ := lines.ReadString('\n')
	found := regexp.MustCompile(`"address":"([^"]+)"`).FindStringSubmatch(line)
	if found == nil {
		t.Fatalf("no address in %q", line)
	}
	return "http://" + found[1], func() string {
		t.Helper()
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		log, _ := io.ReadAll(lines) // before Wait, which closes it
		if err := cmd.Wait(); err != nil {
			t.Errorf("after SIGTERM: %v", err)
		}
		return string(log)
	}
}

func get(t *testing.T, address string) string {
	t.Helper()
	response, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close() //nolint:errcheck // it has been read
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// The real binary starts, answers, and stops when it is asked to. It takes nothing without a token from GitHub.
func TestServe(t *testing.T) {
	address, stop := start(t, nil, "PEJLA_ADDRESS=https://pejla.example.com", "PEJLA_OWNERS=42")
	if body := get(t, address+"/healthz"); body != "ok\n" {
		t.Errorf("healthz: %s", body)
	}
	inRepo(t)
	t.Setenv("PEJLA_SERVER", address)
	if exit, stdout, stderr := execute(t, "report"); exit != exitError || !strings.Contains(stderr, "the server refused the report: the token is not valid") {
		t.Errorf("exit %d\n%s%s", exit, stdout, stderr)
	}
	stop()
}

// From pejla report to the page, on one computer.
func TestServeLocal(t *testing.T) {
	address, stop := start(t, []string{"--local"})
	inRepo(t)
	git(t, "remote", "add", "origin", "git@github.com:acme/shop.git")
	t.Setenv("PEJLA_SERVER", address)
	for range 2 { // the second replaces the first
		if exit, stdout, stderr := execute(t, "report"); exit != exitOK || !strings.HasPrefix(stdout, "Sent the numbers for 3 functions") {
			t.Fatalf("exit %d\n%s%s", exit, stdout, stderr)
		}
	}
	page := get(t, address)
	if strings.Count(page, "acme/shop") != 1 || !strings.Contains(page, "a.go") {
		t.Errorf("the page:\n%s", page)
	}
	link := regexp.MustCompile(`/repos/-\d+`).FindString(page)
	if page := get(t, address+link); link == "" || !strings.Contains(page, "<h1>acme/shop") {
		t.Errorf("%q:\n%s", link, page)
	}
	stop()
}

func TestServeLocalAnswersAgents(t *testing.T) {
	address, stop := start(t, []string{"--local"})
	inRepo(t)
	t.Setenv("PEJLA_SERVER", address)
	if exit, stdout, stderr := execute(t, "report"); exit != exitOK {
		t.Fatalf("exit %d\n%s%s", exit, stdout, stderr)
	}
	answer := askAgents(t, address, "list_repos", nil)
	if !strings.Contains(answer, `"start_with":["a.go"]`) || !strings.Contains(answer, `"page":"`+address+"/repos/-") {
		t.Error(answer)
	}
	stop()
}

// askAgents calls a tool as a coding agent does, and gives the text of the answer.
func askAgents(t *testing.T, address, tool string, arguments map[string]any) string {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: address + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close() //nolint:errcheck // nothing useful to do
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	return result.Content[0].(*mcp.TextContent).Text
}

// collector takes what OpenTelemetry sends, and gives it as it was, for each path. Names and text can be read in it.
func collector(t *testing.T) (address string, sent func(path string) string) {
	t.Helper()
	var mu sync.Mutex
	all := map[string]string{}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		all[r.URL.Path] += string(body)
	}))
	t.Cleanup(web.Close)
	return web.URL, func(path string) string {
		mu.Lock()
		defer mu.Unlock()
		return all[path]
	}
}

func TestServeSendsTracesAndMetrics(t *testing.T) {
	to, sent := collector(t)
	address, stop := start(t, []string{"--local"}, "OTEL_EXPORTER_OTLP_ENDPOINT="+to)
	inRepo(t)
	git(t, "remote", "add", "origin", "git@github.com:acme/shop.git")
	t.Setenv("PEJLA_SERVER", address)
	if exit, stdout, stderr := execute(t, "report"); exit != exitOK {
		t.Fatalf("exit %d\n%s%s", exit, stdout, stderr)
	}
	request, err := http.NewRequest(http.MethodGet, address+"/repos/1/file?path=secret-file", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "localhost:7"
	request.Header.Set("User-Agent", "secret-browser")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close() //nolint:errcheck // nothing was read
	get(t, address+"/healthz")
	stop() // which also sends what is left
	for path, want := range map[string][]string{
		"/v1/traces":  {"PUT /api/v1/report", "read report", "acme/shop", "INSERT INTO reports", "GET /repos/{id}/file"},
		"/v1/metrics": {"http.server.request.duration", "GET /repos/{id}/file", "db.client.operation.duration", "go.goroutine.count"},
	} {
		got := sent(path)
		for _, text := range want {
			// The method and the route are apart in metrics.
			if !strings.Contains(got, strings.TrimPrefix(text, "GET ")) {
				t.Errorf("%s has no %q", path, text)
			}
		}
		for _, text := range []string{"secret-", "client.address", "network.peer", "healthz"} {
			if strings.Contains(got, text) {
				t.Errorf("%s has %q", path, text)
			}
		}
	}
	var traces collectortrace.ExportTraceServiceRequest
	if err := proto.Unmarshal([]byte(sent("/v1/traces")), &traces); err != nil { // several after each other are one
		t.Fatal(err)
	}
	if got := routes(&traces); !slices.Equal(got, []string{"/api/v1/report", "/repos/{id}/file"}) {
		t.Errorf("the routes in the traces are %q", got)
	}
	if strings.Contains(sent("/v1/metrics"), "localhost") {
		t.Error("the metrics have the Host header, which anyone can choose")
	}
}

// routes gives http.route for each request, in order.
func routes(traces *collectortrace.ExportTraceServiceRequest) []string {
	var all []string
	for _, resource := range traces.ResourceSpans {
		for _, scope := range resource.ScopeSpans {
			for _, span := range scope.Spans {
				for _, attribute := range span.Attributes {
					if attribute.Key == "http.route" {
						all = append(all, attribute.Value.GetStringValue())
					}
				}
			}
		}
	}
	slices.Sort(all)
	return all
}

// Without a setting for it, nothing is sent. One that pejla can't follow stops it.
func TestServeWithoutCollector(t *testing.T) {
	to, sent := collector(t)
	address, stop := start(t, []string{"--local"}, "OTEL_EXPORTER_OTLP_ENDPOINT="+to, "OTEL_SDK_DISABLED=true", "OTEL_RESOURCE_ATTRIBUTES=broken")
	get(t, address)
	stop()
	if got := sent("/v1/traces") + sent("/v1/metrics"); got != "" {
		t.Errorf("sent %q", got)
	}
	t.Setenv("PEJLA_DATABASE_URL", "postgres://x")
	t.Setenv("OTEL_METRICS_EXPORTER", "prometheus")
	if exit, _, stderr := execute(t, "serve", "--local"); exit != exitError || !strings.Contains(stderr, "OTEL_METRICS_EXPORTER must be") {
		t.Errorf("exit %d\n%s", exit, stderr)
	}
}

// A collector that hangs is only a line in the log, and the other signal still gets there.
func TestServeWhenTheCollectorHangs(t *testing.T) {
	to, sent := collector(t)
	hangs := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck // so that the server sees when the client has gone
		<-r.Context().Done()
	}))
	t.Cleanup(hangs.Close)
	address, stop := start(t, []string{"--local"}, "OTEL_EXPORTER_OTLP_ENDPOINT="+to, "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT="+hangs.URL)
	if body := get(t, address); !strings.Contains(body, "<html") {
		t.Errorf("the page:\n%s", body)
	}
	log := stop()
	if !strings.Contains(log, `"msg":"problem with traces or metrics"`) {
		t.Errorf("the log:\n%s", log)
	}
	if !strings.Contains(sent("/v1/metrics"), "http.server.request.duration") {
		t.Error("the metrics were lost")
	}
}

func TestServeErrors(t *testing.T) {
	t.Setenv("PEJLA_ADDRESS", "https://pejla.example.com")
	t.Setenv("PEJLA_OWNERS", "42")
	for database, want := range map[string]string{
		"": "PEJLA_DATABASE_URL is not set", "postgres://pejla:hidden@127.0.0.1:1/x": "preparing the database",
	} {
		t.Setenv("PEJLA_DATABASE_URL", database)
		exit, stdout, stderr := execute(t, "serve")
		if exit != exitError || stdout != "" || !strings.Contains(stderr, want) || strings.Contains(stderr, "hidden") {
			t.Errorf("exit %d\n%s%s", exit, stdout, stderr)
		}
	}
}

// A web page can have a name that points to this computer.
func TestServeLocalRefusesOtherNames(t *testing.T) {
	address, stop := start(t, []string{"--local"})
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "evil.example.com"
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close() //nolint:errcheck // nothing was read
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("got %s", response.Status)
	}
	stop()
}

func TestServeRefusesUncheckedReports(t *testing.T) {
	address := pgtest.Database(t)
	db, err := store.Open(t.Context(), address, false)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	pgtest.Exec(t, address, "INSERT INTO repos (id, name) VALUES (-1, 'acme/shop')") // as --local does
	t.Setenv("PEJLA_DATABASE_URL", address)
	t.Setenv("PEJLA_ADDRESS", "https://pejla.example.com")
	t.Setenv("PEJLA_OWNERS", "42")
	t.Setenv("PEJLA_LISTEN", "nowhere") // so that it never waits for reports
	if exit, stdout, stderr := execute(t, "serve"); exit != exitError || !strings.Contains(stderr, "without checking them") {
		t.Errorf("exit %d\n%s%s", exit, stdout, stderr)
	}
}
