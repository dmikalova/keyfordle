package game

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
)

// card is Ancient Bear with the given changes.
//
//go:fix inline
func card(change func(c *cards.Card)) cards.Card {
	c := cards.Card{
		Name:      "Ancient Bear",
		House:     "Untamed",
		CardType:  "Creature",
		Rarity:    "Common",
		Power:     new("5"),
		Armor:     new("0"),
		Expansion: 341,
	}

	if change != nil {
		change(&c)
	}

	return c
}

func TestCompareIdentical(t *testing.T) {
	g := Compare(card(nil), card(nil))

	for _, m := range []string{
		g.HouseMatch, g.TypeMatch, g.RarityMatch, g.AmberMatch,
		g.PowerMatch, g.ArmorMatch, g.ExpansionMatch,
	} {
		if m != Exact {
			t.Errorf("an identical card has %q, want exact: %+v", m, g)
		}
	}

	for _, m := range g.NameMatches {
		if m != Correct {
			t.Errorf("name letters = %v, want all correct", g.NameMatches)
		}
	}
}

// TestCompareNames pins the Wordle coloring: "aab" against "abc" has a
// correct a, a second a that is absent (the target has one a) and a b that is
// present.
func TestCompareNames(t *testing.T) {
	g := Compare(
		card(func(c *cards.Card) { c.Name = "aab" }),
		card(func(c *cards.Card) { c.Name = "abc" }),
	)
	if want := []string{Correct, Absent, Present}; !slices.Equal(g.NameMatches, want) {
		t.Errorf("name letters = %v, want %v", g.NameMatches, want)
	}

	g = Compare(
		card(func(c *cards.Card) { c.Name = "ABC" }),
		card(func(c *cards.Card) { c.Name = "abc" }),
	)
	if want := []string{Correct, Correct, Correct}; !slices.Equal(g.NameMatches, want) {
		t.Errorf("case: name letters = %v, want %v", g.NameMatches, want)
	}
}

func TestCompareRarity(t *testing.T) {
	cases := []struct{ guessed, target, want string }{
		{"Rare", "Common", MoreRare},
		{"Common", "Special", LessRare},
		{"Mythic", "Common", None},
		{"Variant", "Evil Twin", None},
		{"", "Common", None},
	}

	for _, c := range cases {
		got := Compare(
			card(func(x *cards.Card) { x.Rarity = c.guessed }),
			card(func(x *cards.Card) { x.Rarity = c.target }),
		).RarityMatch
		if got != c.want {
			t.Errorf("rarity %q against %q = %q, want %q", c.guessed, c.target, got, c.want)
		}
	}
}

func TestCompareNumbers(t *testing.T) {
	g := Compare(
		card(func(c *cards.Card) { c.Amber, c.Power, c.Armor = 2, new("3"), new("1") }),
		card(func(c *cards.Card) { c.Amber, c.Power, c.Armor = 1, new("6"), new("1") }),
	)

	if g.AmberMatch != Higher || g.PowerMatch != Lower || g.ArmorMatch != Exact {
		t.Errorf(
			"numbers = %s %s %s, want higher lower exact",
			g.AmberMatch,
			g.PowerMatch,
			g.ArmorMatch,
		)
	}
}

func TestCompareNoPower(t *testing.T) {
	action := card(func(c *cards.Card) { c.CardType, c.Power, c.Armor = "Action", nil, nil })
	other := action
	other.Name = "Other"

	if got := Compare(action, other).PowerMatch; got != Exact {
		t.Errorf("no power against no power = %q, want exact", got)
	}

	if got := Compare(action, card(nil)).PowerMatch; got != None {
		t.Errorf("no power against 5 = %q, want none", got)
	}

	x := card(func(c *cards.Card) { c.Power = new("X") })
	if got := Compare(
		x,
		card(func(c *cards.Card) { c.Power = new("x") }),
	).PowerMatch; got != Exact {
		t.Errorf("X against x = %q, want exact", got)
	}

	if got := Compare(x, card(nil)).PowerMatch; got != None {
		t.Errorf("X against 5 = %q, want none", got)
	}

	if got := Compare(
		card(func(c *cards.Card) { c.Power = new("3*") }),
		card(nil),
	).PowerMatch; got != Lower {
		t.Errorf("3* against 5 = %q, want lower", got)
	}
}

func TestCompareExpansion(t *testing.T) {
	cases := []struct {
		guessed, target int
		want            string
	}{
		{341, 928, Earlier},
		{964, 928, Later},
		{928, 928, Exact},
		{0, 928, None},
	}

	for _, c := range cases {
		got := Compare(
			card(func(x *cards.Card) { x.Expansion = c.guessed }),
			card(func(x *cards.Card) { x.Expansion = c.target }),
		).ExpansionMatch
		if got != c.want {
			t.Errorf("set %d against %d = %q, want %q", c.guessed, c.target, got, c.want)
		}
	}
}

func TestRank(t *testing.T) {
	cases := map[int]string{
		1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th",
		21: "21st", 22: "22nd", 101: "101st", 111: "111th", 112: "112th",
	}

	for n, want := range cases {
		if got := Rank(n); got != want {
			t.Errorf("Rank(%d) = %q, want %q", n, got, want)
		}
	}
}

func testPool(t *testing.T) *cards.Pool {
	t.Helper()

	var entries []cards.Entry
	for _, name := range []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "Target"} {
		entries = append(entries, cards.Entry{Card: card(func(c *cards.Card) { c.Name = name })})
	}

	p, err := cards.New(entries)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestReplay(t *testing.T) {
	p := testPool(t)
	target, _ := p.ByName("Target")

	st := Replay(p, target, []string{"A1", "nope", "A1", "Target", "A2"}, true, true)
	if len(st.Guesses) != 2 || !st.Won || st.Continued || st.Revealed || !st.Finished() ||
		!st.Shown() {
		t.Errorf("a win = %+v", st)
	}

	// Continue and Show answer count only after six misses.
	early := Replay(p, target, []string{"A1"}, true, true)
	if early.Continued || early.Revealed || early.Finished() {
		t.Errorf("an early continue = %+v", early)
	}

	six := []string{"A1", "A2", "A3", "A4", "A5", "A6"}

	lost := Replay(p, target, six, false, false)
	if !lost.Finished() || !lost.OutOfGuesses() || lost.Shown() || lost.Rows() != MaxGuesses {
		t.Errorf("six misses = %+v", lost)
	}

	if err := lost.Apply(p, target, "A7"); err != ErrOver {
		t.Errorf("a guess after six misses = %v, want ErrOver", err)
	}

	cont := Replay(p, target, six, true, false)
	if cont.Finished() || cont.Rows() != 7 {
		t.Errorf("continued: finished %v rows %d", cont.Finished(), cont.Rows())
	}

	if err := cont.Apply(p, target, "A1"); err != ErrRepeat {
		t.Errorf("a repeat = %v, want ErrRepeat", err)
	}

	if err := cont.Apply(p, target, "Bogus"); err != ErrUnknownCard {
		t.Errorf("an unknown card = %v, want ErrUnknownCard", err)
	}

	if err := cont.Apply(p, target, "Target"); err != nil || !cont.Won || cont.Rows() != 7 {
		t.Errorf("a late win = %v %+v", err, cont)
	}

	shown := Replay(p, target, six, false, true)
	if !shown.Finished() || !shown.Shown() || shown.OutOfGuesses() {
		t.Errorf("shown = %+v", shown)
	}

	if s := shown.Save(
		"2026-11-26",
		target,
		0,
	); s.TargetCard == nil || !s.GameFinished ||
		s.GameWon {
		t.Errorf("a shown game saves %+v", s)
	}

	if s := lost.Save("2026-11-26", target, 3); s.TargetCard != nil || s.PlayerRank != 3 {
		t.Errorf("a lost game saves the card before it is shown: %+v", s)
	}
}

func TestShareText(t *testing.T) {
	p := testPool(t)
	target, _ := p.ByName("Target")
	day := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

	won := Replay(p, target, []string{"A1", "Target"}, false, false)

	want := "KeyFordle November 26, 2026 Solved 🎉\n2/6 guesses\nI was the 3rd to finish!\n\n" +
		"🟩🟩🟩🟩🟩🟩🟩\n🟩🟩🟩🟩🟩🟩🟩\n\nPlay at: https://keyfordle.keyforge.cards"
	if got := won.ShareText(day, 3); got != want {
		t.Errorf("share = %q, want %q", got, want)
	}

	// The page shows the grid, so it must be the squares that Share copies.
	if got := won.ShareGrid(); got != "🟩🟩🟩🟩🟩🟩🟩\n🟩🟩🟩🟩🟩🟩🟩" {
		t.Errorf("grid = %q", got)
	}

	late := Replay(p, target, []string{"A1", "A2", "A3", "A4", "A5", "A6", "Target"}, true, false)
	if got := late.ShareText(
		day,
		0,
	); !strings.Contains(
		got,
		"Solved after continuing 🎉\n7 guesses (6 allowed)\n\n",
	) {
		t.Errorf("a late win shares %q", got)
	}

	lost := Replay(p, target, []string{"A1", "A2", "A3", "A4", "A5", "A6"}, false, true)
	if got := lost.ShareText(day, 0); !strings.Contains(got, "Failed 😔\n6/6 guesses\n") {
		t.Errorf("a loss shares %q", got)
	}

	for _, s := range []State{won, late, lost} {
		grid := s.ShareGrid()
		if strings.Count(grid, "\n") != len(s.Guesses)-1 ||
			!strings.Contains(s.ShareText(day, 0), "\n\n"+grid+"\n\nPlay at:") {
			t.Errorf("the share text does not hold the grid %q", grid)
		}
	}
}

func TestPlayedStatus(t *testing.T) {
	cases := []struct {
		p    Played
		want string
	}{
		{Played{Guesses: 3, Won: true}, StatusWon},
		{Played{Guesses: 6}, StatusLost},
		{Played{Guesses: 2}, StatusPlaying},
		// A find after continuing counts as lost.
		{Played{Guesses: 8, Won: true}, StatusLost},
		{Played{}, ""},
	}

	for _, c := range cases {
		if got := c.p.Status(); got != c.want {
			t.Errorf("%+v = %q, want %q", c.p, got, c.want)
		}
	}
}

func TestStats(t *testing.T) {
	stats := Stats([]Played{
		{"2026-11-20", 2, true},
		{"2026-11-21", 3, true},
		{"2026-11-22", 3, true},
		{"2026-11-23", 6, false},
		{"2026-11-24", 4, true},
		{"2026-11-25", 1, true},
		{"2026-11-26", 2, false},
	}, "2026-11-26")

	if stats.Played != 6 || stats.Wins != 5 || stats.MaxStreak != 3 {
		t.Errorf("stats = %+v", stats)
	}

	// Today is not finished, so the streak runs back from yesterday.
	if stats.CurrentStreak != 2 {
		t.Errorf("current streak = %d, want 2", stats.CurrentStreak)
	}

	if want := [MaxGuesses]int{1, 1, 2, 1, 0, 0}; stats.Distribution != want {
		t.Errorf("distribution = %v, want %v", stats.Distribution, want)
	}

	ended := Stats([]Played{{"2026-11-25", 2, true}, {"2026-11-26", 6, false}}, "2026-11-26")
	if ended.CurrentStreak != 0 || ended.MaxStreak != 1 {
		t.Errorf("a finished today ends the streak: %+v", ended)
	}

	if none := Stats(
		nil,
		"2026-11-26",
	); none.Played != 0 || none.WinRate != 0 ||
		none.MaxStreak != 0 {
		t.Errorf("no games = %+v", none)
	}

	if bad := Stats([]Played{{"yesterday", 2, true}}, "2026-11-26"); bad.Played != 0 {
		t.Errorf("a bad date counts: %+v", bad)
	}
}

func TestRandomDay(t *testing.T) {
	day := func(s string) time.Time {
		d, _ := time.Parse(DateLayout, s)

		return d
	}

	first, last := day("2020-01-01"), day("2020-01-05")
	played := []Played{{"2020-01-02", 2, true}, {"2020-01-04", 6, false}}
	rng := rand.New(rand.NewPCG(1, 2))
	seen := map[string]bool{}

	for range 200 {
		seen[RandomDay(first, last, first, played, rng).Format(DateLayout)] = true
	}

	if len(seen) != 2 || !seen["2020-01-03"] || !seen["2020-01-05"] {
		t.Errorf("random days = %v, want 2020-01-03 and 2020-01-05", seen)
	}

	var all []Played
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		all = append(all, Played{d.Format(DateLayout), 1, true})
	}

	for range 50 {
		if got := RandomDay(
			first,
			last,
			day("2020-01-03"),
			all,
			rng,
		); got.Equal(
			day("2020-01-03"),
		) {
			t.Fatal("with every day played, the random day was the current day")
		}
	}

	if got := RandomDay(first, first, first, nil, rng); !got.Equal(first) {
		t.Errorf("one day = %s, want %s", got, first)
	}
}
