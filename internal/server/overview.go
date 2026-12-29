package server

import (
	"fmt"
	"math"

	"github.com/NissesSenap/pejla/internal/bubbles"
	"github.com/NissesSenap/pejla/internal/store"
)

// largeLetter is the width of a letter in the names of repos, as this map is shown smaller than that of files.
const largeLetter = 19

// overview shows all repos as circles, inside those of their owners.
type overview struct {
	frame
	Owners, Repos []repoSpot
	Legend        []string
	Hidden        int
}

type repoSpot struct {
	spot
	Score     string
	Functions int
	OwnLimits bool
}

// bands is how far the score is from 10, in tenths. The names are in the same order.
var (
	bands     = scale{Lowest: []int{1, 11, 31, 51, 71}}
	bandNames = []string{"10", "9–9.9", "7–8.9", "5–6.9", "3–4.9", "Below 3"}
)

// overviewOf gives nil if there are fewer than two repos with a score, as there is nothing to compare.
func overviewOf(repos []store.Repo) *overview {
	o := &overview{Legend: bandNames}
	var files []bubbles.File
	byName := map[string]store.Repo{}
	for _, r := range repos {
		if _, ok := r.Health.Total(); !ok {
			continue
		}
		if len(files) == mostOnMap {
			o.Hidden++
			continue
		}
		name := nameOf(r.ID, r.Name)
		files, byName[name] = append(files, bubbles.File{Path: name, Size: r.Health.Functions}), r
	}
	if len(files) < 2 {
		return nil
	}
	root := bubbles.Draw(files, mapSize/2)
	o.frame = frameOf(root)
	for b := range root.All() {
		s := repoSpot{spot: spot{Circle: rounded(b.Circle), Name: b.Path}}
		if len(b.Inside) > 0 {
			s.label(b.Y-b.R, largeLetter)
			o.Owners = append(o.Owners, s)
			continue
		}
		r := byName[b.Path]
		s.OwnLimits = len(ownLimitsOf(r.Limits)) > 0
		s.To, s.Functions = fmt.Sprintf("/repos/%d", r.ID), r.Health.Functions
		total, ok := r.Health.Total()
		s.Score, s.Level = scoreText(total, ok), band(total)
		s.label(b.Y, largeLetter)
		o.Repos = append(o.Repos, s)
	}
	return o
}

// band goes by the score as it is shown, so that the colour fits the number.
func band(score float64) int {
	if score == 10 {
		return 0
	}
	return bands.level(max(1, 100-int(math.Round(10*score))))
}
