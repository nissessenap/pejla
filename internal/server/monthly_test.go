package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/store"
)

// in gives the report of a month, with a problem in each of those functions.
func in(month time.Month, functions ...string) store.Month {
	m := store.Month{Time: time.Date(2026, month, 28, 0, 0, 0, 0, time.UTC)}
	for _, f := range functions {
		m.Problems = append(m.Problems, format.Problem{Rule: format.Length, Places: []format.Place{{File: "a.go", Function: &f}}})
	}
	return m
}

func TestMonthlyOf(t *testing.T) {
	if monthlyOf(nil) != nil || monthlyOf([]store.Month{in(1, "a")}) != nil {
		t.Error("compared with nothing")
	}
	m := monthlyOf([]store.Month{in(8, "a"), in(9, "a", "b", "c", "d"), in(11, "a"), in(12, "a")})
	got := fmt.Sprintf("%d new, %d gone", m.New, m.Gone)
	for _, at := range m.Months {
		got += fmt.Sprintf("\n%s: %d new %d high from %d, %d gone %d high, none %t, odd %t", at.Long, at.New, at.NewHeight, at.NewY, at.Gone, at.GoneHeight, at.None, at.Odd)
	}
	if want := `3 new, 3 gone
September 2026: 3 new 108 high from 20, 0 gone 0 high, none false, odd true
October 2026: 0 new 0 high from 128, 0 gone 0 high, none true, odd false
November 2026: 0 new 0 high from 128, 3 gone 108 high, none false, odd true
December 2026: 0 new 0 high from 128, 0 gone 0 high, none false, odd false`; got != want {
		t.Errorf("got %s", got)
	}
	if last := m.Months[3]; last.Middle != 87.5 || last.Width != widestBar || last.X != 82.5 {
		t.Errorf("got %+v", last)
	}
}

func TestMonthlyWithGapAfterFirst(t *testing.T) {
	got := ""
	for _, at := range monthlyOf([]store.Month{in(9), in(12, "a")}).Months {
		got += fmt.Sprintf("%s %d %t, ", at.Name, at.New, at.None)
	}
	if got != "Oct 0 true, Nov 0 true, Dec 1 false, " {
		t.Errorf("got %s", got)
	}
}

func TestMonthlyOverNewYear(t *testing.T) {
	first, last := in(11), in(1)
	last.Time = last.Time.AddDate(1, 0, 0)
	m := monthlyOf([]store.Month{in(10), first, last})
	if len(m.Months) != 3 || m.Months[1].Long != "December 2026" || !m.Months[1].None || m.Months[2].Name != "Jan" {
		t.Errorf("got %+v", m.Months)
	}
}
