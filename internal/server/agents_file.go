package server

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
)

type fileQuestion struct {
	Repo     string `json:"repo" jsonschema:"the name from list_repos, such as acme/shop"`
	File     string `json:"file" jsonschema:"the path from the root of the repo"`
	Category string `json:"category,omitempty" jsonschema:"only this kind of problem"`
	paging
}

type fileAnswer struct {
	Repo string `json:"repo"`
	File string `json:"file"`
	source
	Score     float64       `json:"score" jsonschema:"for the file by itself, so it can't be compared with the score of a repo"`
	Lines     int           `json:"lines" jsonschema:"up to the end of the last function or problem"`
	Commits   int           `json:"commits" jsonschema:"in the last 12 months"`
	Functions []functionRow `json:"functions_that_change_most" jsonschema:"at most five"`
	Others    int           `json:"other_functions" jsonschema:"how many more functions the file has"`
	Together  []otherFile   `json:"changes_together_with" jsonschema:"at most ten files that often change in the same commit. They may need the same change"`
	Link      string        `json:"link,omitempty" jsonschema:"to the code. All links are missing if the repo isn't on GitHub"`
	Page      string        `json:"page" jsonschema:"for people"`
	rows
	Problems []problemRow `json:"problems" jsonschema:"those that nobody accepted come first, and then those furthest over the limit"`
}

type functionRow struct {
	Function   string `json:"function"`
	Commits    int    `json:"commits"`
	Complexity int    `json:"complexity,omitempty"`
	Link       string `json:"link,omitempty"`
}

type otherFile struct {
	File    string `json:"file"`
	Commits int    `json:"commits" jsonschema:"that changed both"`
	Percent int    `json:"percent" jsonschema:"of the commits to the one that changed least"`
}

type problemRow struct {
	Category string     `json:"category"`
	Value    int        `json:"value" jsonschema:"lines, percent for similar, or how many"`
	Limit    int        `json:"limit" jsonschema:"the first value that is a problem"`
	Accepted bool       `json:"accepted" jsonschema:"someone has accepted it with a comment in the code, which has the reason"`
	Places   []placeRow `json:"places" jsonschema:"one, or for copies and similar functions all of them, also in other files"`
}

type placeRow struct {
	File     string `json:"file"`
	Function string `json:"function,omitempty"`
	First    int    `json:"first_line"`
	Last     int    `json:"last_line"`
	See      int    `json:"see_line,omitempty" jsonschema:"the line in it that the problem is about"`
	Link     string `json:"link,omitempty"`
}

func noFile(name string) error {
	return question{fmt.Sprintf("pejla has not measured a file %q in the latest report. Tests and files without functions or problems are left out", name)}
}

func measuredIn(document *format.Document, file string, now time.Time) bool {
	return slices.ContainsFunc(score.Files(document, now), func(f score.Measured) bool { return f.Name == file })
}

func (a agents) getFile(ctx context.Context, q fileQuestion) (fileAnswer, error) {
	latest, err := a.latestOf(ctx, q.Repo)
	if err != nil {
		return fileAnswer{}, err
	}
	document, link := latest.Document, latest.link()
	files := score.Files(document, time.Now())
	at := slices.IndexFunc(files, func(f score.Measured) bool { return f.Name == q.File })
	if at < 0 {
		return fileAnswer{}, noFile(q.File)
	}
	problems := problemsIn(document.Report, q.File)
	asked, err := onlyRule(&format.Report{Functions: functionsIn(document.Report, q.File), Problems: problems}, q.Category)
	if err != nil {
		return fileAnswer{}, err
	}
	page, about, err := pageOf(worstFirst(asked.Problems), func(p format.Problem) string {
		return fmt.Sprint(p.Rule, p.Value, p.Places[0].File, p.Places[0].FirstLine)
	}, q.paging)
	if err != nil {
		return fileAnswer{}, err
	}
	answer := fileAnswer{
		Repo: latest.Name, File: q.File, source: sourceOf(document.Commit, document.Time), Score: *shown(score.OfFile(problems), true), Lines: files[at].Lines, Commits: files[at].Commits,
		Functions: []functionRow{}, Together: togetherWith(document, q.File), Link: link(q.File, 1), Page: a.filePage(latest.ID, q.File), rows: about, Problems: []problemRow{},
	}
	answer.addFunctions(document.Report, link)
	for _, p := range page {
		answer.Problems = append(answer.Problems, problemRowOf(p, link))
	}
	return answer, nil
}

func (f *fileAnswer) addFunctions(report *format.Report, link func(file string, line int) string) {
	shown := functionsOf(report, f.File, link)
	if shown == nil { // none of them changed
		f.Others = len(functionsIn(report, f.File))
		return
	}
	f.Others = shown.Rest
	for _, s := range shown.Top {
		f.Functions = append(f.Functions, functionRow{s.Name, s.Commits, s.Complexity, s.Link})
	}
}

// worstFirst has accepted ones last.
func worstFirst(problems []format.Problem) []format.Problem {
	last := func(p format.Problem) int {
		if is, _ := p.Accepted(); is {
			return 1
		}
		return 0
	}
	sorted := slices.Clone(problems)
	slices.SortStableFunc(sorted, func(a, b format.Problem) int { return cmp.Or(last(a)-last(b), cmp.Compare(over(b), over(a))) })
	return sorted
}

func problemRowOf(p format.Problem, link func(file string, line int) string) problemRow {
	is, _ := p.Accepted()
	row := problemRow{Category: p.Rule, Value: p.Value, Limit: p.Limit, Accepted: is}
	for _, at := range p.Places {
		row.Places = append(row.Places, placeRow{at.File, at.FunctionName(), at.FirstLine, at.LastLine, at.Line, link(at.File, at.FirstLine)})
	}
	return row
}

// togetherWith gives the files that belong together with this one, by the same guess as for the graph.
func togetherWith(document *format.Document, file string) []otherFile {
	others := []otherFile{}
	for _, pair := range pairsOf(document) {
		if len(others) == mostNames {
			break
		}
		if pair.One == file {
			others = append(others, otherFile{pair.Other, pair.Commits, pair.Part})
		} else if pair.Other == file {
			others = append(others, otherFile{pair.One, pair.Commits, pair.Part})
		}
	}
	return others
}
