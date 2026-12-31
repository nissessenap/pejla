package server

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

//go:embed pages
var pages embed.FS

// html/template shows names and reasons as text, as a repo could put HTML in them.
var templates = template.Must(template.New("").Funcs(template.FuncMap{"label": label, "lower": strings.ToLower}).ParseFS(pages, "pages/*.html"))

const (
	pageTimeout = 20 * time.Second
	// mostOnFirstPage is how many reports from each repo there are in a trend there.
	mostOnFirstPage = 60
	// oldAfter is when the numbers of a repo are marked as old. It may only be a quiet repo, but it may also have stopped sending.
	oldAfter = 30 * 24 * time.Hour
)

// listed is a repo on the first page.
type listed struct {
	ID                     int64
	Name, Date             string
	Old, Low               bool
	Score, Worst, WorstHas string
	Start                  []string
	Limits                 []ownLimit
	Trend                  *trend
}

func (s *Server) repos(w http.ResponseWriter, r *http.Request) {
	ctx, stop := context.WithTimeout(r.Context(), pageTimeout)
	defer stop()
	now := time.Now()
	repos, err := s.Store.Repos(ctx, now)
	if err != nil {
		s.failed(w, err)
		return
	}
	history, err := s.Store.History(ctx, store.AllRepos, now, mostOnFirstPage)
	if err != nil {
		s.failed(w, err)
		return
	}
	var all []listed
	for _, r := range repos {
		worst := r.Health.Worst()
		total, ok := r.Health.Total()
		all = append(all, listed{
			ID: r.ID, Name: nameOf(r.ID, r.Name), Date: r.Time.UTC().Format(time.DateOnly), Old: now.Sub(r.Time) > oldAfter,
			Score: scoreText(total, ok), Low: ok && low(total), Worst: worst, WorstHas: scoreText(r.Health.Category(worst)), Start: r.Start, Limits: ownLimitsOf(r.Limits), Trend: repoTrend(history[r.ID]),
		})
	}
	s.show(w, "repos.html", struct {
		Repos    []listed
		Overview *overview
	}{all, overviewOf(repos)})
}

// details is what the page of one repo shows.
type details struct {
	Name, Commit, Date string
	Old                bool
	Score              string
	Functions          string // such as 4,523 functions
	Limits             []ownLimit
	Categories         []category
	First, Rest        []file // what to fix
	RestFrom           int    // the place in the list of the first of Rest
	Accepted           int
	Trend              *trend
	Growth             *growth
	Map                *fileMap
	Monthly            *monthly
	Busy               *busy
	Shares             *shares
	Lines              []categoryLine
	Together           *together
}

type category struct {
	Rule, Score, Change string
	Low                 bool
}

type file struct {
	Folder, Base, To string
	Place            int // in the list, from 1
	Number           int // on the map, or 0
	Commits          int
	Problems         int
	Worst            *worst
	Groups           []group
}

// worst is the problem that is furthest over its limit.
type worst struct{ Function, Text string }

// group is a function with its problems, or the places of one copy, or some similar functions.
type group struct {
	Places   []place
	Problems []format.Problem
}

type place struct {
	Name, Link string
	Accepted   *format.Accepted
}

// latestReport is the latest from the repo in the address.
type latestReport struct {
	ID       int64
	Name     string // empty if another repo has it now
	Document *format.Document
}

func (l *latestReport) link() func(file string, line int) string {
	return linkTo(l.Name, l.Document.Commit)
}

// latest gives nil if there is none, and has then answered.
func (s *Server) latest(ctx context.Context, w http.ResponseWriter, r *http.Request) *latestReport {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	name, document, err := s.Store.Latest(ctx, id)
	if errors.Is(err, store.ErrNoRepo) {
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		s.failed(w, err)
		return nil
	}
	return &latestReport{id, name, document}
}

func (s *Server) repo(w http.ResponseWriter, r *http.Request) {
	ctx, stop := context.WithTimeout(r.Context(), pageTimeout)
	defer stop()
	latest := s.latest(ctx, w, r)
	if latest == nil {
		return
	}
	id, document := latest.ID, latest.Document
	now := time.Now()
	toFix := score.ToFix(document, now)
	d := detailsOf(id, latest.Name, document, now)
	d.addFiles(id, toFix, latest.link())
	people, err := s.Store.People(ctx, id)
	if err != nil {
		s.failed(w, err)
		return
	}
	v := view{Repo: id, Folder: r.FormValue("in"), By: r.FormValue("by"), People: people}
	files := score.Files(document, now)
	d.Map = mapOf(files, toFix, v)
	if d.Map == nil && v.Folder != "" { // it was in an older commit
		http.NotFound(w, r)
		return
	}
	history, err := s.Store.History(ctx, id, now, 200)
	if err != nil {
		s.failed(w, err)
		return
	}
	d.addTrend(history[id])
	d.Busy, d.Shares = busyOf(id, files, toFix), sharesOf(files)
	d.Together = togetherOf(id, document)
	months, err := s.Store.Months(ctx, id, now)
	if err != nil {
		s.failed(w, err)
		return
	}
	d.Monthly = monthlyOf(months)
	s.show(w, "repo.html", d)
}

func detailsOf(id int64, name string, document *format.Document, now time.Time) details {
	health := score.Of(document.Report)
	d := details{
		Name: nameOf(id, name), Commit: document.Commit[:12], Date: document.Time.UTC().Format(time.DateOnly), Old: now.Sub(document.Time) > oldAfter,
		Score: scoreText(health.Total()), Functions: countOf(health.Functions, "function"), Accepted: accepted(document.Report), Limits: ownLimitsOf(document.Report.Limits),
	}
	for _, rule := range score.Categories {
		if s, ok := health.Category(rule); ok {
			d.Categories = append(d.Categories, category{Rule: rule, Score: scoreText(s, ok), Low: low(s)})
		}
	}
	return d
}

func (d *details) addFiles(id int64, toFix []score.File, link func(file string, line int) string) {
	files := make([]file, 0, len(toFix))
	for i, f := range toFix {
		folder, base := path.Split(f.Name)
		files = append(files, file{
			Folder: folder, Base: base, To: fileLink(id, f.Name), Place: i + 1, Number: numberOnMap(i, f),
			Commits: f.Commits, Problems: len(f.Problems), Worst: worstOf(f.Problems), Groups: grouped(f.Problems, link),
		})
	}
	split := min(numbered, len(files))
	d.First, d.Rest, d.RestFrom = files[:split], files[split:], split+1
}

// over is how many times its limit a problem is.
func over(p format.Problem) float64 { return float64(p.Value) / float64(p.Limit) }

// furthest is the one that is furthest over its limit, or the first of those that are as bad.
func furthest(problems []format.Problem) format.Problem {
	return slices.MaxFunc(problems, func(a, b format.Problem) int { return cmp.Compare(over(a), over(b)) })
}

func worstOf(problems []format.Problem) *worst {
	p := furthest(problems)
	w := &worst{Text: fmt.Sprintf("%s %d", strings.ToLower(label(p.Rule)), p.Value)}
	if !format.ComparesPlaces(p.Rule) {
		w.Function = p.Places[0].FunctionName()
	}
	if w.Function == "" {
		w.Text = fmt.Sprintf("%s %d", label(p.Rule), p.Value)
	}
	return w
}

// low is for the scores that stand out. It is the same limit as for the stronger colours on the map of repos.
func low(score float64) bool { return band(score) >= 3 }

// grouped puts the problems of a function together. They come after each other in the report.
func grouped(problems []format.Problem, link func(file string, line int) string) []group {
	var groups []group
	for _, p := range problems {
		places := placesOf(p, link)
		if last := len(groups) - 1; last >= 0 && slices.Equal(groups[last].Places, places) {
			groups[last].Problems = append(groups[last].Problems, p)
			continue
		}
		groups = append(groups, group{places, []format.Problem{p}})
	}
	return groups
}

func placesOf(p format.Problem, link func(file string, line int) string) []place {
	var places []place
	for _, at := range p.Places {
		name := fmt.Sprintf("%s:%d-%d", at.File, at.FirstLine, at.LastLine)
		if !format.ComparesPlaces(p.Rule) {
			name = strings.TrimSpace(fmt.Sprintf("line %d %s", at.FirstLine, at.FunctionName()))
		}
		places = append(places, place{name, link(at.File, at.FirstLine), at.Accepted})
	}
	return places
}

// accepted counts the problems outside tests that someone accepted, as the lists leave them out.
func accepted(r *format.Report) int {
	n := 0
	for _, p := range r.Problems {
		is, _ := p.Accepted()
		if is && slices.ContainsFunc(p.Places, func(at format.Place) bool { return !score.IsTest(at.File) }) {
			n++
		}
	}
	return n
}

// linkTo gives what links to the code on GitHub, as it was in the commit. The server itself never goes there.
func linkTo(repo, commit string) func(file string, line int) string {
	return func(file string, line int) string {
		if !strings.Contains(repo, "/") { // it has no name, or isn't on GitHub
			return ""
		}
		parts := strings.Split(file, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		return fmt.Sprintf("https://github.com/%s/blob/%s/%s#L%d", repo, commit, strings.Join(parts, "/"), line)
	}
}

func nameOf(id int64, name string) string {
	if name == "" {
		return fmt.Sprintf("Repo %d, whose name another repo has now", id)
	}
	return name
}

// scoreText rounds the score, but only one without problems is 10.
func scoreText(score float64, ok bool) string {
	if !ok {
		return "–"
	}
	if score == 10 {
		return "10"
	}
	return strconv.FormatFloat(math.Min(score, 9.9), 'f', 1, 64)
}

// label is how a rule is written in a heading, such as File length.
func label(rule string) string {
	if rule == "" {
		return ""
	}
	return strings.ToUpper(rule[:1]) + strings.ReplaceAll(rule[1:], "-", " ")
}

func (s *Server) show(w http.ResponseWriter, page string, data any) {
	var b bytes.Buffer // so that an error isn't half a page
	if err := templates.ExecuteTemplate(&b, page, data); err != nil {
		s.failed(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	b.WriteTo(w) //nolint:errcheck // the one who asked has gone
}

func (s *Server) failed(w http.ResponseWriter, err error) {
	s.Log.Error("could not show a page", "error", err)
	http.Error(w, "The server could not show the page. Its log says why.", http.StatusInternalServerError)
}

func style(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, pages, "pages/style.css")
}

func font(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "max-age=86400") // without it, the text changes its look on every page
	http.ServeFileFS(w, r, pages, "pages/fonts/sora.woff2")
}

// guarded lets the pages run no scripts, and tells no other site where a link was.
func guarded(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		next(w, r)
	}
}
