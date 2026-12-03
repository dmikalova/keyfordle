package web

import (
	"fmt"
	"time"

	"github.com/dmikalova/keyforge-wordle/internal/game"
)

// CalendarView is one month of the day picker. Each cell is a day, and
// picking a day opens its game.
type CalendarView struct {
	Year  int
	Month time.Month
	// Selected is the day of the game on the page, or zero.
	Selected time.Time
	Today    time.Time
	// Weeks are the rows of the month, Sunday to Saturday.
	Weeks [][7]CalendarDay
	// Prev and Next are the URLs of the months either side, or empty at the
	// ends of the range.
	Prev, Next string
	Years      []int
}

// CalendarDay is one cell of the month.
type CalendarDay struct {
	Date time.Time
	// Blank cells are outside the month.
	Blank bool
	// Disabled days are before FirstDay or after today.
	Disabled bool
}

// ID is the day as YYYY-MM-DD.
func (d CalendarDay) ID() string { return d.Date.Format(game.DateLayout) }

// Months names the months for the month picker.
var Months = []time.Month{
	time.January, time.February, time.March, time.April, time.May, time.June,
	time.July, time.August, time.September, time.October, time.November, time.December,
}

// monthIndex counts months from year 0, so two months compare as integers.
func monthIndex(year int, month time.Month) int { return year*12 + int(month) - 1 }

// NewCalendar returns the picker for a month, clamped to the months that have
// games.
func NewCalendar(year int, month time.Month, selected, today time.Time) CalendarView {
	first := monthIndex(FirstDay.Year(), FirstDay.Month())
	last := monthIndex(today.Year(), today.Month())
	i := min(last, max(first, monthIndex(year, month)))
	year, month = i/12, time.Month(i%12+1)

	v := CalendarView{Year: year, Month: month, Selected: selected, Today: today}

	if i > first {
		v.Prev = CalendarURL(year, month-1, selected)
	}

	if i < last {
		v.Next = CalendarURL(year, month+1, selected)
	}

	for y := first / 12; y <= last/12; y++ {
		v.Years = append(v.Years, y)
	}

	day := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)

	var week [7]CalendarDay

	for d := range int(day.Weekday()) {
		week[d] = CalendarDay{Blank: true}
	}

	for ; day.Month() == month; day = day.AddDate(0, 0, 1) {
		wd := int(day.Weekday())
		week[wd] = CalendarDay{
			Date:     day,
			Disabled: day.Before(FirstDay) || day.After(today),
		}

		if wd == 6 {
			v.Weeks = append(v.Weeks, week)
			week = [7]CalendarDay{}
		}
	}

	if day.Weekday() != time.Sunday {
		for d := int(day.Weekday()); d < 7; d++ {
			week[d] = CalendarDay{Blank: true}
		}

		v.Weeks = append(v.Weeks, week)
	}

	return v
}

// CalendarFor returns the picker for the month of day, or of today when day
// is zero.
func CalendarFor(day, today time.Time) CalendarView {
	show := today
	if !day.IsZero() {
		show = day
	}

	return NewCalendar(show.Year(), show.Month(), day, today)
}

// CalendarURL is the address that returns a month of the picker. month may be
// 0 or 13; time.Date normalizes it.
func CalendarURL(year int, month time.Month, selected time.Time) string {
	t := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	u := "/calendar?month=" + t.Format("2006-01")

	if !selected.IsZero() {
		u += "&day=" + selected.Format(game.DateLayout)
	}

	return u
}

// ParseMonth reads a "2006-01" month. ok is false for anything else.
func ParseMonth(s string) (year int, month time.Month, ok bool) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return 0, 0, false
	}

	return t.Year(), t.Month(), true
}

func calendarGetExpr(u string) string { return "@get(" + js(u) + ")" }

// calendarPickExpr fetches the month that the month and year pickers name.
func calendarPickExpr(selected time.Time) string {
	day := ""
	if !selected.IsZero() {
		day = "&day=" + selected.Format(game.DateLayout)
	}

	return "@get('/calendar?month=' + document.getElementById('cal-year').value + '-' + " +
		"document.getElementById('cal-month').value + " + js(day) + ")"
}

// monthValue is a month as the month picker sends it: "01" to "12".
func monthValue(m time.Month) string { return fmt.Sprintf("%02d", int(m)) }

// dayLink is the address of a calendar day's game.
func dayLink(d CalendarDay, today time.Time) string { return DayURL(d.Date, today) }
