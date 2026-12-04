package web

import (
	"time"

	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-wordle/internal/game"
)

// CalendarHooks are the parts of the mklv-ui day picker that are KeyFordle's:
// the days from FirstDay to today, the day pages, and the /calendar route.
func CalendarHooks(today time.Time) layout.CalendarHooks {
	return layout.CalendarHooks{
		First:    FirstDay,
		Last:     today,
		DayURL:   func(day time.Time) string { return DayURL(day, today) },
		MonthURL: CalendarURL,
	}
}

// CalendarFor returns the picker for the month of day, or of today when day
// is zero.
func CalendarFor(day, today time.Time) layout.Calendar {
	return layout.CalendarFor(day, today, CalendarHooks(today))
}

// CalendarURL is the address that returns a month of the picker. month may be
// 0 or 13: it is normalized.
func CalendarURL(year int, month time.Month, selected time.Time) string {
	u := "/calendar?month=" + layout.MonthParam(year, month)

	if !selected.IsZero() {
		u += "&day=" + selected.Format(game.DateLayout)
	}

	return u
}

// legend tells what the colors of the calendar mean.
var legend = []layout.Legend{
	{Status: "won", Label: "found"},
	{Status: "lost", Label: "missed"},
	{Status: "playing", Label: "in progress"},
}
