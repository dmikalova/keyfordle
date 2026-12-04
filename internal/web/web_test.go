package web

import (
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
	"github.com/dmikalova/keyforge-wordle/internal/game"
)

func day(s string) time.Time {
	d, _ := time.Parse(game.DateLayout, s)

	return d
}

func TestDayNav(t *testing.T) {
	today := day("2026-11-25")

	v := PageView{Day: today, Today: today}
	if v.Next() != "" || v.Prev() != "/d/2026-11-24" || v.PageURL() != "/" ||
		v.DayLine() != "Wednesday, November 25, 2026" {
		t.Errorf(
			"today: next %q prev %q url %q line %q",
			v.Next(),
			v.Prev(),
			v.PageURL(),
			v.DayLine(),
		)
	}

	v.Day = day("2026-11-24")
	if v.Next() != "/" || v.DayLine() != "Tuesday, November 24, 2026 (a past day)" {
		t.Errorf("yesterday: next %q line %q", v.Next(), v.DayLine())
	}

	v.Day = FirstDay
	if v.Prev() != "" {
		t.Errorf("the first day has a previous day: %q", v.Prev())
	}
}

func TestCells(t *testing.T) {
	cases := map[string][2]string{
		game.Exact:    {"hit", "check"},
		game.MoreRare: {"close", "up"},
		game.Earlier:  {"close", "down"},
		game.Later:    {"close", "up"},
		game.Lower:    {"close", "down"},
		game.None:     {"miss", ""},
	}

	for match, want := range cases {
		if c := cell("X", "v", match); c.Class != want[0] || c.Icon != want[1] {
			t.Errorf("%s = %s %s, want %v", match, c.Class, c.Icon, want)
		}
	}

	if SetName(341) != "CotA" || SetName(1) != "1" || SetName(0) != "—" {
		t.Error("set names")
	}
}

func TestGameView(t *testing.T) {
	var entries []cards.Entry
	for _, n := range []string{"Card A", "Card B"} {
		entries = append(entries, cards.Entry{Name: n, Amber: 1})
	}

	pool, err := cards.New(entries)
	if err != nil {
		t.Fatal(err)
	}

	target, _ := pool.ByName("Card B")

	st := game.Replay(pool, target, []string{"Card A"}, false, false)

	v := NewGameView(&st, target, day("2026-11-25"), 0, true)
	if len(v.Rows) != game.MaxGuesses || !v.Rows[0].Fresh || !v.Rows[1].Empty || v.Answer != "" {
		t.Errorf("one miss = %+v", v)
	}

	if l := v.Rows[0].Letters[4]; l.Char != " " || l.Label != "space, character 5" {
		t.Errorf("a space = %+v", l)
	}

	st = game.Replay(pool, target, []string{"Card A", "Card B"}, false, false)

	v = NewGameView(&st, target, day("2026-11-25"), 2, false)
	if v.Answer != "Card B" || v.Tries() != "Guessed in 2/6 tries" ||
		!strings.Contains(v.Share, "2nd") || v.Grid == "" || !strings.Contains(v.Share, v.Grid) {
		t.Errorf("a win = %+v", v)
	}
}

func TestStatsBars(t *testing.T) {
	v := StatsView{
		Stats:     game.PlayerStats{Distribution: [game.MaxGuesses]int{1, 4, 2}, WinRate: 66.6},
		Highlight: 2,
	}

	bars := v.Bars()
	if bars[1].Width != "width: 100%" || !bars[1].Mark || bars[0].Width != "width: 25%" ||
		v.WinPercent() != 67 {
		t.Errorf("bars = %+v", bars)
	}
}

func TestResultView(t *testing.T) {
	dash := "-"
	r := NewResultView(cards.Card{Name: "X", Expansion: 999, Power: &dash})

	if r.Set != "Set 999" || r.Power != "" || r.Amber != "0" {
		t.Errorf("result = %+v", r)
	}
}

func TestNewDayStats(t *testing.T) {
	s := NewDayStats("2026-11-25", true, 4, 3, 1, 10)
	if s.WinRate != "75.0%" || s.AvgGuesses != "2.5" || s.Title() != "Today's Statistics" {
		t.Errorf("stats = %+v", s)
	}
}
