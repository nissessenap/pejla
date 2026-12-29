package server

import (
	"fmt"
	"testing"

	"github.com/NissesSenap/pejla/internal/score"
)

func TestBusyOf(t *testing.T) {
	if busyOf(7, nil, nil) != nil {
		t.Error("a graph without files")
	}
	files := []score.Measured{
		{Name: "hot.go", Commits: 52, Score: 1, Lines: 100}, {Name: "good.go", Commits: 40, Score: 10}, {Name: "at-the-limits.go", Commits: 26, Score: 3.94},
		{Name: "not-bad.go", Commits: 26, Score: 3.99}, {Name: "quiet.go", Commits: 25, Score: 1},
	}
	b := busyOf(7, files, []score.File{{Name: "quiet.go", Commits: 25}})
	got := fmt.Sprintf("%d hot, up to %d, corner %g %g %g %g", b.Hot, b.Most, b.CornerX, b.CornerY, b.CornerW, b.CornerH)
	for _, f := range b.Files {
		got += fmt.Sprintf("\n%s %s at %g %g, hot %t, number %d", f.Name, f.Score, f.X, f.Y, f.Hot, f.Number)
	}
	// Those to point out are last, so that they are on top.
	if want := `2 hot, up to 52, corner 50 66.7 50 33.3
good.go 10 at 76.9 0, hot false, number 0
not-bad.go 4.0 at 50 66.8, hot false, number 0
hot.go 1.0 at 100 100, hot true, number 0
at-the-limits.go 3.9 at 50 67.3, hot true, number 0
quiet.go 1.0 at 48.1 100, hot false, number 1`; got != want {
		t.Errorf("got %s", got)
	}
	if quiet := busyOf(7, files[4:], nil); quiet.Most != leastWide || quiet.Hot != 0 {
		t.Errorf("got %+v", quiet)
	}
}

func TestNumbersApart(t *testing.T) {
	files := []busyFile{{Number: 3, X: 13, Y: 87}, {X: 13, Y: 87}, {Number: 4, X: 13, Y: 86}, {Number: 1, X: 14, Y: 86}, {Number: 2, X: 50, Y: 86}}
	keepApart(files)
	if files[0].NumberDown != 5 || files[2].NumberDown != -12 || files[3].NumberDown != -29 || files[4].NumberDown != 5 {
		t.Errorf("got %+v", files)
	}
}

func TestBusyOfTooManyFiles(t *testing.T) {
	files := []score.Measured{}
	for i := range mostOnMap + 2 {
		files = append(files, score.Measured{Name: fmt.Sprint(i), Commits: 1, Score: 10})
	}
	b := busyOf(7, files, []score.File{{Name: fmt.Sprint(mostOnMap + 1), Commits: 1}})
	if last := b.Files[len(b.Files)-1]; b.Hidden != 1 || last.Number != 1 {
		t.Errorf("%d hidden, and the last is %+v", b.Hidden, last)
	}
}

func TestSharesOf(t *testing.T) {
	if sharesOf(nil) != nil || sharesOf([]score.Measured{{Score: 3}}) != nil {
		t.Error("shares of no changes")
	}
	files := []score.Measured{{Score: 3.9, Commits: 30}, {Score: 4, Commits: 10}, {Score: 6.9, Commits: 0}}
	for range 247 {
		files = append(files, score.Measured{Score: 7})
	}
	s := sharesOf(files)
	got := ""
	for i, b := range s.Bands {
		got += fmt.Sprintf("%s: %d files %s %s, %+v\n", b.Name, b.Files, b.Share, b.Changes, s.Bars[1].Parts[i])
	}
	if want := `Below 4: 1 files less than 1% 75%, {Level:0 X:0 Width:75 Text:75%}
4–6.9: 2 files 1% 25%, {Level:1 X:75 Width:25 Text:25%}
7 or more: 247 files 99% 0%, {Level:2 X:100 Width:0 Text:}
`; got != want {
		t.Errorf("got %s", got)
	}
}
