package server

import (
	"fmt"
	"math"

	"github.com/NissesSenap/pejla/internal/score"
)

// Files that are bad and busy are the ones to start with. These are guesses.
const (
	badBelow    = 4  // the score of a file
	busyFrom    = 26 // commits in 12 months, one every other week. A step on the map too
	goodFrom    = 7
	roundNumber = 10 // the radius of a circle with a number in it
	leastWide   = 30 // commits that there is always room for, so that a quiet repo looks quiet
)

// busy shows each file by how often it changes and how bad it is. All places are in percent.
type busy struct {
	Files          []busyFile
	Most           int // commits at the right edge
	Hidden         int
	CornerX        float64
	CornerY        float64
	CornerW        float64
	CornerH        float64
	Bad, Busy, Hot int // Hot is how many are both
}

type busyFile struct {
	Name, To, Score string
	Commits         int
	X, Y            float64
	R               float64 // in pixels
	Hot             bool
	Number          int // on the map, or 0
	NumberDown      int // from the middle of the circle, in pixels
}

// busyOf gives nil without files. They come with those that change most first, and the ones to point out must be last to be on top.
func busyOf(repo int64, files []score.Measured, toFix []score.File) *busy {
	if len(files) == 0 {
		return nil
	}
	b := &busy{Most: max(leastWide, files[0].Commits), Bad: badBelow, Busy: busyFrom}
	x := func(commits int) float64 { return tenth(100 * float64(commits) / float64(b.Most)) }
	y := func(score float64) float64 { return tenth(100 * (10 - score) / 9) }
	b.CornerX, b.CornerY = x(busyFrom), y(badBelow)
	b.CornerW, b.CornerH = tenth(100-b.CornerX), tenth(100-b.CornerY)
	var last []busyFile
	for i, s := range spotsOf(files, toFix) {
		f := busyFile{
			Name: s.Name, To: fileLink(repo, s.Name), Score: s.Score, Commits: s.Commits, X: x(s.Commits), Y: y(files[i].Score),
			R: tenth(min(12, 2+math.Sqrt(float64(s.Lines))/5)), Hot: isBad(files[i].Score) && s.Commits >= busyFrom, Number: s.Number,
		}
		if f.Number > 0 {
			f.R = max(f.R, roundNumber)
		}
		if f.Hot {
			b.Hot++
		}
		if f.Hot || f.Number > 0 {
			last = append(last, f)
		} else {
			b.Files = append(b.Files, f)
		}
	}
	shown := min(mostOnMap, len(b.Files))
	b.Hidden = len(b.Files) - shown
	keepApart(last)
	b.Files = append(b.Files[:shown], last...)
	return b
}

// keepApart moves a number up if it would be on top of another one, as files can have the same commits and score.
func keepApart(files []busyFile) {
	const wide, high, up = 5, 5, 17 // the first two in percent
	for i := range files {
		f := &files[i]
		f.NumberDown = 5 // to the middle of the text
		for _, other := range files[:i] {
			if other.Number > 0 && math.Abs(other.X-f.X) < wide && math.Abs(other.Y-f.Y) < high {
				f.NumberDown = min(f.NumberDown, other.NumberDown-up)
			}
		}
	}
}

// isBad goes by the score as it is shown, as 3.99 is shown as 4.0.
func isBad(score float64) bool { return tenth(score) < badBelow }

// shares says how much of the work is in bad files.
type shares struct {
	Bars    []shareBar
	Bands   []shareBand
	Few     string // the percent of the files that are bad
	Changes string // and of the changes that go there
}

type shareBar struct {
	Name  string
	Parts []sharePart
}

type sharePart struct {
	Level    int
	X, Width float64
	Text     string // the percent, if there is room
}

type shareBand struct {
	Name           string
	Files          int
	Share, Changes string // in percent
}

// roomForPercent is how wide a part must be to have its number in it, also on a phone.
const roomForPercent = 12

// sharesOf gives nil if nothing has changed. A commit counts once for each file in it.
func sharesOf(files []score.Measured) *shares {
	var count, commits [3]int
	for _, f := range files {
		band := 2
		if tenth(f.Score) < goodFrom {
			band = 1
		}
		if isBad(f.Score) {
			band = 0
		}
		count[band]++
		commits[band] += f.Commits
	}
	if commits[0]+commits[1]+commits[2] == 0 {
		return nil
	}
	s := &shares{Bars: []shareBar{{"Files", partsOf(count)}, {"Changes to files", partsOf(commits)}}}
	for i, name := range []string{"Below 4", "4–6.9", "7 or more"} {
		s.Bands = append(s.Bands, shareBand{name, count[i], percent(count[i], count), percent(commits[i], commits)})
	}
	s.Few, s.Changes = s.Bands[0].Share, s.Bands[0].Changes
	return s
}

func partsOf(of [3]int) []sharePart {
	var parts []sharePart
	at, total := 0, of[0]+of[1]+of[2]
	for i, n := range of {
		p := sharePart{Level: i, X: tenth(100 * float64(at) / float64(total)), Width: tenth(100 * float64(n) / float64(total))}
		if p.Width >= roomForPercent {
			p.Text = percent(n, of)
		}
		parts = append(parts, p)
		at += n
	}
	return parts
}

// percent says less than 1% for a few, as 0% would be none.
func percent(n int, of [3]int) string {
	whole := math.Round(100 * float64(n) / float64(of[0]+of[1]+of[2]))
	if n > 0 && whole == 0 {
		return "less than 1%"
	}
	return fmt.Sprintf("%.0f%%", whole)
}
