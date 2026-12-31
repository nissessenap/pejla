package server

import (
	"context"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

type historyQuestion struct {
	Repo  string `json:"repo" jsonschema:"the name from list_repos, such as acme/shop"`
	File  string `json:"file,omitempty" jsonschema:"only this file. The path starts at the root of the repo"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most how many points to get. For a file there are never more than 60"`
}

type historyAnswer struct {
	Repo string `json:"repo"`
	File string `json:"file,omitempty"`
	source
	Reports int            `json:"reports" jsonschema:"how many the repo has sent for commits from the last 12 months. The points are some of them, spread evenly over the time, always with the first and the last"`
	Other   bool           `json:"measured_differently" jsonschema:"pejla's version or the limits were not the same for the first and the last point, so all of the difference may not be from the code"`
	Points  []historyPoint `json:"points" jsonschema:"the oldest first"`
	Months  []monthRow     `json:"problems_by_month,omitempty" jsonschema:"only for a repo. A month without a report is left out, and the next one has its changes"`
	Page    string         `json:"page" jsonschema:"for people"`
}

type historyPoint struct {
	source
	Score      *float64           `json:"score,omitempty"`
	Functions  int                `json:"functions,omitempty" jsonschema:"only for a repo"`
	Lines      int                `json:"lines,omitempty" jsonschema:"only for a file. Up to the end of its last function or problem"`
	Categories map[string]float64 `json:"categories,omitempty" jsonschema:"only for a repo"`
}

type monthRow struct {
	Month string `json:"month"`
	New   int    `json:"new" jsonschema:"problems in all code but tests, also accepted ones. If a function or file got a new name, its problems count as both new and gone"`
	Gone  int    `json:"gone"`
}

func (a agents) getHistory(ctx context.Context, q historyQuestion) (historyAnswer, error) {
	latest, err := a.latestOf(ctx, q.Repo)
	if err != nil {
		return historyAnswer{}, err
	}
	now := time.Now()
	every, err := a.Store.History(ctx, latest.ID, now, store.All)
	if err != nil {
		return historyAnswer{}, err
	}
	answer := historyAnswer{
		Repo: latest.Name, File: q.File, source: sourceOf(latest.Document.Commit, latest.Document.Time), Reports: len(every[latest.ID]),
		Points: []historyPoint{}, Page: a.repoPage(latest.ID),
	}
	asked := points{latest.ID, now, max(2, q.Limit)} // the first and the last are always there
	if q.File != "" {
		if !measuredIn(latest.Document, q.File, now) {
			return historyAnswer{}, noFile(q.File)
		}
		answer.Page = a.filePage(latest.ID, q.File)
		err = a.fileHistory(ctx, asked, &answer)
	} else {
		err = a.repoHistory(ctx, asked, &answer)
	}
	return answer, err
}

// points says which ones to get from the store.
type points struct {
	Repo int64
	Now  time.Time
	Most int
}

func (a agents) repoHistory(ctx context.Context, asked points, answer *historyAnswer) error {
	history, err := a.Store.History(ctx, asked.Repo, asked.Now, asked.Most)
	if err != nil {
		return err
	}
	all := history[asked.Repo]
	for _, p := range all {
		point := historyPoint{source: sourceOf(p.Commit, p.Time), Score: shown(p.Health.Total()), Functions: p.Health.Functions, Categories: map[string]float64{}}
		for _, c := range categoriesOf(p.Health) {
			point.Categories[c.Category] = *c.Score
		}
		answer.Points = append(answer.Points, point)
	}
	if len(all) > 0 {
		first, last := all[0], all[len(all)-1]
		answer.Other = otherVersion(first.Linters, last.Linters) || otherLimits(first.Limits, last.Limits)
	}
	reports, err := a.Store.Months(ctx, asked.Repo, asked.Now)
	if err != nil {
		return err
	}
	for i := 1; i < len(reports); i++ {
		added, gone := score.Changes(reports[i-1].Problems, reports[i].Problems)
		answer.Months = append(answer.Months, monthRow{reports[i].Time.UTC().Format(format.Month), added, gone})
	}
	return nil
}

func (a agents) fileHistory(ctx context.Context, asked points, answer *historyAnswer) error {
	all, err := a.Store.FileHistory(ctx, store.File{Repo: asked.Repo, Name: answer.File}, asked.Now, asked.Most)
	if err != nil {
		return err
	}
	for _, p := range all {
		answer.Points = append(answer.Points, historyPoint{source: sourceOf(p.Commit, p.Time), Score: shown(score.OfFile(p.Problems), true), Lines: p.Lines})
	}
	if len(all) > 0 {
		first, last := all[0], all[len(all)-1]
		answer.Other = otherVersion(first.Linters, last.Linters) || otherLimits(limitsFor(answer.File, first.Limits), limitsFor(answer.File, last.Limits))
	}
	return nil
}
