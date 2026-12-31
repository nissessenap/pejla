package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
)

type repoQuestion struct {
	Repo     string `json:"repo" jsonschema:"the name from list_repos, which is the one on GitHub, such as acme/shop"`
	Folder   string `json:"folder,omitempty" jsonschema:"only files in this folder, such as internal/server. Paths start at the root of the repo"`
	Category string `json:"category,omitempty" jsonschema:"only this kind of problem. The order is then also by those only"`
	paging
}

type repoAnswer struct {
	Repo string `json:"repo"`
	source
	Whole    *wholeRepo `json:"whole_repo,omitempty" jsonschema:"missing if you asked for only a folder or a category"`
	Page     string     `json:"page" jsonschema:"for people"`
	Problems int        `json:"problems" jsonschema:"in all of the files, also those on other pages"`
	rows
	Files []fileRow `json:"files" jsonschema:"those with something to fix. First is where bad code changes most"`
}

type wholeRepo struct {
	Score      *float64        `json:"score,omitempty" jsonschema:"missing if there are no functions"`
	Functions  int             `json:"functions"`
	Categories []categoryScore `json:"categories" jsonschema:"those that pejla measures in this repo's languages"`
	OwnLimits  []repoLimit     `json:"own_limits,omitempty" jsonschema:"limits that the repo has changed. Higher ones give a better score without better code"`
	Accepted   int             `json:"accepted_problems" jsonschema:"problems in the whole repo that someone accepted with a comment. They are not in the files, but lower the score"`
}

type categoryScore struct {
	Category string   `json:"category"`
	Score    *float64 `json:"score"`
}

type repoLimit struct {
	Category string `json:"category"`
	Limit    int    `json:"limit"`
	Defaults string `json:"pejla_default"`
}

type fileRow struct {
	File     string   `json:"file"`
	Commits  int      `json:"commits" jsonschema:"in the last 12 months"`
	Problems int      `json:"problems" jsonschema:"that nobody accepted. A copy, or a group of similar functions, is one problem, in the one of its files that changes most"`
	Copies   []string `json:"copies_in,omitempty" jsonschema:"other files with the same or similar code. If they have no other problems, they are only named here"`
	Worst    worstRow `json:"worst"`
}

type worstRow struct {
	Category string `json:"category"`
	Function string `json:"function,omitempty"`
	Value    int    `json:"value"`
	Limit    int    `json:"limit"`
}

func (a agents) getRepo(ctx context.Context, q repoQuestion) (repoAnswer, error) {
	latest, err := a.latestOf(ctx, q.Repo)
	if err != nil {
		return repoAnswer{}, err
	}
	now := time.Now()
	document, err := part(latest.Document, q.Folder, q.Category, now)
	if err != nil {
		return repoAnswer{}, err
	}
	all := score.ToFix(document, now)
	files, about, err := pageOf(all, func(f score.File) string { return f.Name }, q.paging)
	if err != nil {
		return repoAnswer{}, err
	}
	answer := repoAnswer{
		Repo: latest.Name, source: sourceOf(latest.Document.Commit, latest.Document.Time), Page: a.repoPage(latest.ID), rows: about, Files: []fileRow{},
	}
	if q.Folder == "" && q.Category == "" {
		answer.Whole = wholeOf(latest.Document.Report)
	}
	for _, f := range all {
		answer.Problems += len(f.Problems)
	}
	for _, f := range files {
		answer.Files = append(answer.Files, fileRowOf(f))
	}
	return answer, nil
}

func wholeOf(report *format.Report) *wholeRepo {
	health := score.Of(report)
	whole := &wholeRepo{Score: shown(health.Total()), Functions: health.Functions, Categories: categoriesOf(health), Accepted: accepted(report)}
	for _, l := range ownLimitsOf(report.Limits) {
		whole.OwnLimits = append(whole.OwnLimits, repoLimit{l.Rule, l.Value, l.Defaults})
	}
	return whole
}

func fileRowOf(f score.File) fileRow {
	p := furthest(f.Problems)
	row := fileRow{File: f.Name, Commits: f.Commits, Problems: len(f.Problems), Worst: worstRow{Category: p.Rule, Value: p.Value, Limit: p.Limit}}
	if !format.ComparesPlaces(p.Rule) {
		row.Worst.Function = p.Places[0].FunctionName()
	}
	for _, p := range f.Problems {
		for _, at := range p.Places {
			if at.File != f.Name && !score.IsTest(at.File) && !slices.Contains(row.Copies, at.File) {
				row.Copies = append(row.Copies, at.File)
			}
		}
	}
	return row
}

// part gives a report with only the problems that were asked for, and that nobody accepted. For a copy, that is the places in the
// folder. It is an error if no measured file is in the folder, as an empty list would look healthy.
func part(document *format.Document, folder, rule string, now time.Time) (*format.Document, error) {
	inside := strings.TrimSuffix(strings.TrimPrefix(folder, "./"), "/") + "/"
	if inside == "/" || inside == "./" {
		inside = ""
	}
	if inside != "" && !slices.ContainsFunc(score.Files(document, now), func(f score.Measured) bool { return strings.HasPrefix(f.Name, inside) }) {
		return nil, question{fmt.Sprintf("there is no folder %q with code that pejla measured in the latest report. Tests are left out", folder)}
	}
	report := *document.Report
	report.Problems = nil
	for _, p := range onlyRule(document.Report.Problems, rule) {
		if is, _ := p.Accepted(); is {
			continue
		}
		p.Places = slices.DeleteFunc(slices.Clone(p.Places), func(at format.Place) bool { return !strings.HasPrefix(at.File, inside) })
		if len(p.Places) > 0 {
			report.Problems = append(report.Problems, p)
		}
	}
	some := *document
	some.Report = &report
	return &some, nil
}

func categoriesOf(health score.Health) []categoryScore {
	all := []categoryScore{}
	for _, rule := range score.Categories {
		if s := shown(health.Category(rule)); s != nil {
			all = append(all, categoryScore{rule, s})
		}
	}
	return all
}

// worstCategory gives nil if there are no problems.
func worstCategory(health score.Health) *categoryScore {
	rule := health.Worst()
	if s := shown(health.Category(rule)); s != nil {
		return &categoryScore{rule, s}
	}
	return nil
}
