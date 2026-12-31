package server

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

// filePage is what the page of one file shows.
type filePage struct {
	Repo, To       string
	Name, Link     string
	Commit, Date   string
	Old            bool
	Score          string
	Lines, Commits int
	Groups         []group
	Functions      *functions
	Trend          *trend
	People         []person
}

type person struct {
	Name    string
	Commits int
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	ctx, stop := context.WithTimeout(r.Context(), pageTimeout)
	defer stop()
	latest := s.latest(ctx, w, r)
	if latest == nil {
		return
	}
	now := time.Now()
	page := filePageOf(latest.Document, r.FormValue("path"), latest.link(), now)
	if page == nil {
		http.NotFound(w, r)
		return
	}
	page.Repo, page.To = nameOf(latest.ID, latest.Name), fmt.Sprintf("/repos/%d", latest.ID)
	history, err := s.Store.FileHistory(ctx, store.File{Repo: latest.ID, Name: page.Name}, now, store.MostOfFile)
	if err != nil {
		s.failed(w, err)
		return
	}
	people, err := s.Store.People(ctx, latest.ID)
	if err != nil {
		s.failed(w, err)
		return
	}
	page.People = mostFirst(people[page.Name])
	page.Trend = fileTrend(page.Name, history, latest.Document.Commit)
	s.show(w, "file.html", page)
}

// filePageOf gives nil if the file isn't in the report.
func filePageOf(document *format.Document, name string, link func(file string, line int) string, now time.Time) *filePage {
	files := score.Files(document, now)
	i := slices.IndexFunc(files, func(f score.Measured) bool { return f.Name == name })
	if i < 0 {
		return nil
	}
	problems := problemsIn(document.Report, name)
	return &filePage{
		Name: name, Link: link(name, 1), Commit: document.Commit[:12], Date: document.Time.UTC().Format(time.DateOnly), Old: now.Sub(document.Time) > oldAfter,
		Score: scoreText(score.OfFile(problems), true), Lines: files[i].Lines, Commits: files[i].Commits, Groups: grouped(problems, link),
		Functions: functionsOf(document.Report, name, link),
	}
}

// problemsIn gives those with a place in the file, also accepted ones.
func problemsIn(report *format.Report, file string) []format.Problem {
	var problems []format.Problem
	for _, p := range report.Problems {
		if slices.ContainsFunc(p.Places, func(at format.Place) bool { return at.File == file }) {
			problems = append(problems, p)
		}
	}
	return problems
}

func mostFirst(commits map[string]int) []person {
	var people []person
	for name, n := range commits {
		people = append(people, person{name, n})
	}
	slices.SortFunc(people, func(a, b person) int { return cmp.Or(b.Commits-a.Commits, strings.Compare(a.Name, b.Name)) })
	return people
}

// fileTrend gives nil if there is nothing to compare, or if the last one isn't what the page shows.
func fileTrend(file string, history []store.FilePoint, latest string) *trend {
	if len(history) == 0 || history[len(history)-1].Commit != latest {
		return nil
	}
	var all []measured
	for _, p := range history {
		all = append(all, measured{p.Commit, p.Time, score.OfFile(p.Problems), p.Lines, p.Linters, limitsFor(file, p.Limits)})
	}
	t := trendOf(all, "Lines")
	if t != nil {
		t.Dots = t.Points
	}
	return t
}
