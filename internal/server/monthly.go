package server

import (
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

// Where things are in the drawing of the months, in pixels from its top. The browser only stretches it to the sides.
const (
	monthBars   = 216 // for the longest bar above the line and the longest below it together
	monthText   = 20  // room for the number at the end of a bar
	monthHeight = monthBars + 2*monthText + 24
	barWidth    = 0.88 // of the room for a month
	widestBar   = 10   // in percent, for a repo with few months
)

// monthly shows how many problems came and went.
type monthly struct {
	Months     []month
	Line, When int // from the top
	Height     int
	New, Gone  int
}

type month struct {
	Name, Long       string // such as Dec and December 2026
	New, Gone        int
	None             bool // no report, so the next month has its changes
	X, Middle, Width float64
	NewY, NewHeight  int
	GoneHeight       int
	NewAt, GoneAt    int // where the numbers are
	Odd              bool
}

// monthlyOf compares each report with the one before. It gives nil if there is nothing to compare.
func monthlyOf(reports []store.Month) *monthly {
	if len(reports) < 2 {
		return nil
	}
	m := &monthly{}
	mostNew, mostGone := 0, 0
	for i, r := range reports[1:] {
		m.skipTo(reports[i].Time, r.Time)
		added, gone := score.Changes(reports[i].Problems, r.Problems)
		m.Months = append(m.Months, month{Name: r.Time.UTC().Format("Jan"), Long: r.Time.UTC().Format("January 2006"), New: added, Gone: gone})
		m.New, m.Gone = m.New+added, m.Gone+gone
		mostNew, mostGone = max(mostNew, added), max(mostGone, gone)
	}
	m.draw(mostNew, mostGone)
	return m
}

// skipTo adds the months without a report between two others.
func (m *monthly) skipTo(before, next time.Time) {
	before, next = before.UTC(), next.UTC()
	for t := time.Date(before.Year(), before.Month()+1, 1, 0, 0, 0, 0, time.UTC); t.Format(format.Month) < next.Format(format.Month); t = t.AddDate(0, 1, 0) {
		m.Months = append(m.Months, month{Name: t.Format("Jan"), Long: t.Format("January 2006"), None: true})
	}
}

func (m *monthly) draw(mostNew, mostGone int) {
	high := func(n int) int { return n * monthBars / max(1, mostNew+mostGone) }
	m.Line, m.Height = monthText+high(mostNew), monthHeight
	m.When = m.Line + high(mostGone) + monthText + 20
	room := 100 / float64(len(m.Months))
	for i := range m.Months {
		at := &m.Months[i]
		at.Middle, at.Width = tenth(room*(float64(i)+0.5)), tenth(min(widestBar, room*barWidth))
		at.X = tenth(at.Middle - at.Width/2)
		at.NewHeight, at.GoneHeight = high(at.New), high(at.Gone)
		at.NewY = m.Line - at.NewHeight
		at.NewAt, at.GoneAt = at.NewY-6, m.Line+at.GoneHeight+16
		at.Odd = (len(m.Months)-1-i)%2 == 1
	}
}
