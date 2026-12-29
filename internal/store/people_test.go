package store

import (
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
)

// Only the latest report's names are kept, and none in the documents.
func TestPeople(t *testing.T) {
	s, address := open(t)
	send := func(repo, run int64, commit string, people ...format.People) {
		d := sent(commit, "x")
		d.People = people
		save(t, s, identity.Run{RepoID: repo, Repo: string(rune('a' + repo)), ID: run, Attempt: 1}, d)
	}
	const rows = "SELECT concat_ws(' ', repo_id, file, name, commits) FROM people ORDER BY repo_id, file, name"
	send(1, 1, "a", format.People{File: "a.go", Commits: map[string]int{"Ada": 1, "Gone": 2}})
	send(2, 1, "a", format.People{File: "a.go", Commits: map[string]int{"Bo": 3}})
	send(1, 3, "c", format.People{File: "a.go", Commits: map[string]int{"Ada": 4}}, format.People{File: "b.go", Commits: map[string]int{"Bo": 1}})
	send(1, 2, "b", format.People{File: "a.go", Commits: map[string]int{"Late": 1}})
	check(t, address, rows, "1 a.go Ada 4", "1 b.go Bo 1", "2 a.go Bo 3")
	check(t, address, "SELECT count(*)::text FROM reports WHERE document::text LIKE ANY ('{%Ada%,%Gone%,%Bo%,%Late%}')", "0")

	people, err := s.People(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 2 || people["a.go"]["Ada"] != 4 {
		t.Errorf("got %v", people)
	}
	send(1, 4, "d") // nobody changed anything
	check(t, address, rows, "2 a.go Bo 3")
}
