package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/store"
)

func TestFilePage(t *testing.T) {
	f := newFixture(t)
	const page = "/repos/7/file?path=shop%2Fa%23b%3F.go"
	now := time.Now()
	f.saveCommit(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 1, Attempt: 1}, strings.Repeat("a", 40), now.Add(-time.Hour))
	f.look(t, page, []string{
		"<h1><code>shop/a#b?.go</code></h1>", `<a href="/repos/7">acme/shop</a>`, "A trend needs at least two commits",
		"Complexity 18</strong>, should be below 9", "line 10 &lt;script&gt;", "<dd>7</dd>", `<p class="score-now">6.8</p>`, "<dd>90</dd>", "/shop/a%23b%3F.go#L1\"",
	}, []string{"<svg", "Old numbers"})

	f.saveCommit(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 2, Attempt: 1}, strings.Repeat("b", 40), now)
	f.look(t, page, []string{"<svg", "No change", ">Lines</th>", "commit aaaaaaaaaaaa</title>"}, []string{"A trend needs", `style="`})
	f.look(t, page, []string{`<tr><td>&lt;script&gt;alert(1)&lt;/script&gt;</td><td class="number">5</td></tr>
<tr><td>Ada</td><td class="number">2</td></tr>`}, nil)
	f.look(t, "/repos/7/file?path=b.go", []string{"Nobody in the 12 months", "b.go:1-12", "accepted: hidden"}, nil) // accepted problems lower the score, so they are here

	f.save(t, identity.Run{RepoID: 8, Repo: "acme/old", ID: 1, Attempt: 1}, now.AddDate(0, 0, -31))
	f.look(t, "/repos/8/file?path=b.go", []string{"Has the repo stopped sending?"}, nil)

	document, err := format.Parse([]byte(valid)) // format 2
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Save(t.Context(), &identity.Run{RepoID: 9, Repo: "acme/older", ID: 1, Attempt: 1}, document); err != nil {
		t.Fatal(err)
	}
	f.look(t, "/repos/9/file?path=a.go", []string{"has no names"}, []string{"Nobody"})
	f.look(t, "/repos/9", nil, []string{">People<", "changed by"})

	for _, path := range []string{"/repos/7/file", "/repos/7/file?path=nope.go", "/repos/10/file?path=b.go", "/repos/x/file?path=b.go"} {
		if status, _ := f.ask("GET", path, "", nil); status != http.StatusNotFound {
			t.Errorf("%s: %d", path, status)
		}
	}
	f.store.Close()
	if status, _ := f.ask("GET", page, "", nil); status != http.StatusInternalServerError {
		t.Errorf("without a database: %d", status)
	}
}

func TestFileTrendNeedsTheLatest(t *testing.T) {
	first, last := strings.Repeat("a", 40), strings.Repeat("b", 40)
	history := []store.FilePoint{{Commit: first, Time: monday, Lines: 1}, {Commit: last, Time: monday.Add(time.Hour), Lines: 2}}
	for _, c := range []struct {
		history []store.FilePoint
		latest  string
		want    bool
	}{
		{history, last, true}, {history, "other", false}, {history[:1], first, false}, {nil, "", false},
	} {
		if got := fileTrend(c.history, c.latest); (got != nil) != c.want {
			t.Errorf("%d commits, and %q is the latest: %+v", len(c.history), c.latest, got)
		}
	}
	if got := fileTrend(history, last).Last; got.Size != 2 || got.Score != "10" {
		t.Errorf("got %+v", got)
	}
}
