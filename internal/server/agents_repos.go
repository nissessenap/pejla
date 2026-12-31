package server

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/NissesSenap/pejla/internal/store"
)

// The orders that repos can be listed in.
const (
	byFocus = "focus"
	byScore = "lowest_score"
	byDrop  = "largest_drop"
)

type reposQuestion struct {
	Order string `json:"order,omitempty" jsonschema:"focus has first the repos where bad code changes most, as that is where it costs most. lowest_score has the least healthy first, and largest_drop those that got worse most in 12 months"`
	paging
}

type reposAnswer struct {
	rows
	Repos []repoRow `json:"repos"`
}

type repoRow struct {
	Repo string `json:"repo"`
	source
	Score     *float64       `json:"score,omitempty" jsonschema:"missing if there are no functions"`
	Worst     *categoryScore `json:"worst,omitempty" jsonschema:"the category with the lowest score. Missing if there are no problems"`
	Functions int            `json:"functions"`
	Change    *difference    `json:"change,omitempty" jsonschema:"missing if there are fewer than two scores from the last 12 months"`
	Start     []string       `json:"start_with" jsonschema:"at most three files to fix first. Empty if no file with problems has changed in the last 12 months"`
	OwnLimits bool           `json:"own_limits" jsonschema:"the repo has changed pejla's limits, which also changes its score"`
	Page      string         `json:"page" jsonschema:"for people"`
}

// difference is how a score differs from the first one in the last 12 months.
type difference struct {
	Score float64 `json:"score" jsonschema:"the difference, so below 0 is worse"`
	Since string  `json:"since"`
	Then  int     `json:"functions_then" jsonschema:"how many functions the repo had. If it was few, the difference says little"`
	// Other says that the numbers can't be fully compared.
	Other bool `json:"measured_differently" jsonschema:"pejla's version or the limits were not the same then, so all of the difference may not be from the code"`
}

// changeOf gives nil if there is nothing to compare, as repoTrend does.
func changeOf(history []store.Point) *difference {
	t := repoTrend(history)
	if t == nil {
		return nil
	}
	with := scored(history)
	first, last := shown(with[0].Health.Total()), shown(with[len(with)-1].Health.Total())
	return &difference{Score: tenth(*last - *first), Since: with[0].Time.UTC().Format(time.DateOnly), Then: with[0].Health.Functions, Other: t.Mixed || t.OtherLimits}
}

func (a agents) listRepos(ctx context.Context, q reposQuestion) (reposAnswer, error) {
	now := time.Now()
	repos, err := a.Store.Repos(ctx, now)
	if err != nil {
		return reposAnswer{}, err
	}
	history, err := a.Store.History(ctx, store.AllRepos, now, mostOnFirstPage)
	if err != nil {
		return reposAnswer{}, err
	}
	all := []repoRow{}
	for _, r := range repos {
		if r.Name == "" { // another repo has it now, so there is no way to ask about this one
			continue
		}
		all = append(all, repoRow{
			Repo: r.Name, source: sourceOf(r.Commit, r.Time), Score: shown(r.Health.Total()), Worst: worstCategory(r.Health), Functions: r.Health.Functions,
			Change: changeOf(history[r.ID]), Start: r.Start, OwnLimits: len(ownLimitsOf(r.Limits)) > 0, Page: a.repoPage(r.ID),
		})
	}
	sortRepos(all, q.Order)
	page, about, err := pageOf(all, func(r repoRow) string { return r.Repo }, q.paging)
	return reposAnswer{about, page}, err
}

// sortRepos keeps the order of the first page for those that are equal. Repos without the number come last.
func sortRepos(repos []repoRow, order string) {
	number := func(repoRow) float64 { return 0 }
	switch order {
	case byScore:
		number = func(r repoRow) float64 {
			if r.Score == nil {
				return math.Inf(1)
			}
			return *r.Score
		}
	case byDrop:
		number = func(r repoRow) float64 {
			if r.Change == nil {
				return math.Inf(1)
			}
			return r.Change.Score
		}
	}
	slices.SortStableFunc(repos, func(a, b repoRow) int { return cmp.Compare(number(a), number(b)) })
}
