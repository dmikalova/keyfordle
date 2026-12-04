package web

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
	"github.com/dmikalova/keyforge-wordle/internal/game"
)

// Origin is the scheme and host of the production site. The canonical link
// and the share image use it, so a Cloud Run host never leaks into a page.
const Origin = "https://keyfordle.keyforge.cards"

// FirstDay is KeyForge's release, the earliest day a player can pick.
var FirstDay = time.Date(2018, time.November, 15, 0, 0, 0, 0, time.UTC)

// PageView is the game page of one day.
type PageView struct {
	// Path is the routed path of the page: "/" or "/d/YYYY-MM-DD". The
	// canonical link is Origin and Path, without the query.
	Path string
	// Day is the day on the page. Today is the player's today.
	Day   time.Time
	Today time.Time
	// Feedback shows the feedback form.
	Feedback bool
	Game     GameView
	Stats    DayStats
	Popular  []PopularDay
	Cal      layout.Calendar
}

// Home reports whether the page is the home page, not a /d/ page.
func (v PageView) Home() bool { return v.Path == "/" }

// Nav is the date navigation of the page.
func (v PageView) Nav() layout.DateNav {
	return layout.DateNav{
		Label:       v.Label(),
		Prev:        v.Prev(),
		Next:        v.Next(),
		Today:       "/",
		IsToday:     v.IsToday(),
		Random:      "/random",
		RandomLabel: "Random day that you have not played",
		RandomAttrs: templ.Attributes{
			"data-on:click__prevent": "$played = keyfordle.played(); @post('/random')",
		},
		Calendar: v.Cal,
		Legend:   legend,
	}
}

// ID is the day as YYYY-MM-DD.
func (v PageView) ID() string { return v.Day.Format(game.DateLayout) }

// IsToday reports whether the page is the player's today.
func (v PageView) IsToday() bool { return v.Day.Equal(v.Today) }

// Prev is the previous day's URL, or empty on FirstDay.
func (v PageView) Prev() string {
	if !v.Day.After(FirstDay) {
		return ""
	}

	return DayURL(v.Day.AddDate(0, 0, -1), v.Today)
}

// Next is the next day's URL, or empty today.
func (v PageView) Next() string {
	if !v.Day.Before(v.Today) {
		return ""
	}

	return DayURL(v.Day.AddDate(0, 0, 1), v.Today)
}

// Label is the day on the day picker button, for example "Dec 1, 2026".
func (v PageView) Label() string { return v.Day.Format("Jan 2, 2006") }

// DayLine is the day under the navigation, for example "Tuesday, December 1,
// 2026 (a past day)".
func (v PageView) DayLine() string {
	s := v.Day.Format("Monday, January 2, 2006")
	if v.Day.Before(v.Today) {
		s += " (a past day)"
	}

	return s
}

// PageURL is the address of the day on the page: "/" for today.
func (v PageView) PageURL() string { return DayURL(v.Day, v.Today) }

// DayURL is the address of a day's game: "/" for today, else "/d/".
func DayURL(day, today time.Time) string {
	if day.Equal(today) {
		return "/"
	}

	return "/d/" + day.Format(game.DateLayout)
}

// DayStats are the totals of one day's finished games.
type DayStats struct {
	ID          string
	Today       bool
	GamesPlayed int
	Wins        int
	Losses      int
	WinRate     string
	AvgGuesses  string
}

// NewDayStats returns the totals for the page.
func NewDayStats(id string, today bool, played, wins, losses, guesses int) DayStats {
	s := DayStats{ID: id, Today: today, GamesPlayed: played, Wins: wins, Losses: losses}

	rate, avg := 0.0, 0.0
	if played > 0 {
		rate = float64(wins) / float64(played) * 100
		avg = float64(guesses) / float64(played)
	}

	s.WinRate = strconv.FormatFloat(rate, 'f', 1, 64) + "%"
	s.AvgGuesses = strconv.FormatFloat(avg, 'f', 1, 64)

	return s
}

// Title is the heading of the totals.
func (s DayStats) Title() string {
	if s.Today {
		return "Today's Statistics"
	}

	return "Statistics for this day"
}

// PopularDay is one of the most played days.
type PopularDay struct {
	URL     string
	Label   string
	Plays   int
	Current bool
}

// GameView is the play area: the choice after six misses, the result and
// the guess rows.
type GameView struct {
	Rows         []RowView
	OutOfGuesses bool
	Continued    bool
	Shown        bool
	Won          bool
	// Answer is the day's card, set only once the page shows it.
	Answer string
	// AnswerCard is the card view of the day's card, set only once the page
	// shows it.
	AnswerCard *kfui.Card
	Count      int
	Share      string
	// Grid is the squares of Share, one line per guess. The page shows it
	// with the result.
	Grid string
	// Message is a refused guess, such as a repeat.
	Message string
}

// Tries is the line under the result.
func (g GameView) Tries() string {
	if !g.Won {
		return fmt.Sprintf("You used %d guesses", g.Count)
	}

	if g.Count > game.MaxGuesses {
		return fmt.Sprintf(
			"Guessed in %d tries, after continuing past %d",
			g.Count,
			game.MaxGuesses,
		)
	}

	return fmt.Sprintf("Guessed in %d/%d tries", g.Count, game.MaxGuesses)
}

// RowView is one guess row, or an empty row.
type RowView struct {
	Empty bool
	// Fresh marks the guess that this response added, so it flips in.
	Fresh   bool
	Name    string
	Image   string
	Letters []LetterView
	// Card is the card view of the guess.
	Card  kfui.Card
	Cells []CellView
}

// LetterView is one letter of a guessed name.
type LetterView struct {
	Char  string
	Class string
	Label string
	Pos   int
}

// CellView is one compared attribute.
type CellView struct {
	Label string
	Value string
	// Class is "hit", "close" or "miss", or "" in an empty row.
	Class string
	// Icon is "check", "up", "down" or "".
	Icon string
}

// cellLabels are the attributes in the order of the page.
var cellLabels = []string{"House", "Type", "Rarity", "Set", "Amber", "Power", "Armor"}

// NewGameView returns the play area for a game. fresh is true when the last
// guess is new in this response.
func NewGameView(st *game.State, target cards.Card, day time.Time, rank int, fresh bool) GameView {
	v := GameView{
		OutOfGuesses: st.OutOfGuesses(),
		Continued:    st.Continued,
		Shown:        st.Shown(),
		Won:          st.Won,
		Count:        len(st.Guesses),
	}

	if v.Shown {
		v.Answer = target.Name
		ac := PeekCard(target)
		v.AnswerCard = &ac
		v.Share = st.ShareText(day, rank)
		v.Grid = st.ShareGrid()
	}

	for i := range st.Rows() {
		if i >= len(st.Guesses) {
			r := RowView{Empty: true}
			for _, l := range cellLabels {
				r.Cells = append(r.Cells, CellView{Label: l, Value: "—"})
			}

			v.Rows = append(v.Rows, r)

			continue
		}

		v.Rows = append(v.Rows, newRow(st.Guesses[i], fresh && i == len(st.Guesses)-1))
	}

	return v
}

func newRow(g game.Guess, fresh bool) RowView {
	c := g.Card
	r := RowView{Fresh: fresh, Name: c.Name, Image: c.Image, Card: PeekCard(c)}

	for i, ch := range []rune(c.Name) {
		m := game.Absent
		if i < len(g.NameMatches) {
			m = g.NameMatches[i]
		}

		char, label := string(ch), string(ch)
		if ch == ' ' {
			char, label = " ", "space"
		}

		r.Letters = append(r.Letters, LetterView{
			Char:  char,
			Class: m,
			Label: fmt.Sprintf("%s, character %d", label, i+1),
			Pos:   i + 1,
		})
	}

	r.Cells = []CellView{
		cell("House", orDash(c.House), g.HouseMatch),
		cell("Type", orDash(c.CardType), g.TypeMatch),
		cell("Rarity", orDash(c.Rarity), g.RarityMatch),
		cell("Set", SetName(c.Expansion), g.ExpansionMatch),
		cell("Amber", strconv.Itoa(c.Amber), g.AmberMatch),
		cell("Power", orDash(deref(c.Power)), g.PowerMatch),
		cell("Armor", orDash(deref(c.Armor)), g.ArmorMatch),
	}

	return r
}

// cell colors one attribute. A set that is earlier points down, and a
// rarer guess points up, as upstream drew them.
func cell(label, value, match string) CellView {
	c := CellView{Label: label, Value: value, Class: "miss"}

	switch match {
	case game.Exact:
		c.Class, c.Icon = "hit", "check"
	case game.Higher, game.MoreRare, game.Later:
		c.Class, c.Icon = "close", "up"
	case game.Lower, game.LessRare, game.Earlier:
		c.Class, c.Icon = "close", "down"
	}

	return c
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}

	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// SetName is a set's short name, or its ID when the page has no name for it.
func SetName(id int) string {
	if id == 0 {
		return "—"
	}

	if n, ok := game.Expansions[id]; ok {
		return n
	}

	return strconv.Itoa(id)
}

// ResultView is one search result.
type ResultView struct {
	Name   string
	Image  string
	House  string
	Type   string
	Rarity string
	Set    string
	Amber  string
	Power  string
	Armor  string
}

// NewResultView returns a search result. Power and armor show only when the
// card has them.
func NewResultView(c cards.Card) ResultView {
	r := ResultView{
		Name:   c.Name,
		Image:  c.Image,
		House:  c.House,
		Type:   c.CardType,
		Rarity: c.Rarity,
		Amber:  strconv.Itoa(c.Amber),
	}

	if c.Expansion != 0 {
		r.Set = SetName(c.Expansion)
		if _, ok := game.Expansions[c.Expansion]; !ok {
			r.Set = "Set " + r.Set
		}
	}

	if p := deref(c.Power); p != "" && p != "-" {
		r.Power = p
	}

	if a := deref(c.Armor); a != "" && a != "-" {
		r.Armor = a
	}

	return r
}

// StatsView is the player's own results.
type StatsView struct {
	Stats game.PlayerStats
	// Highlight is the guess count of the shown day's win, or 0.
	Highlight int
}

// Bars are the guess distribution, with each bar's width in percent of the
// largest.
func (v StatsView) Bars() []BarView {
	most := 1
	for _, n := range v.Stats.Distribution {
		most = max(most, n)
	}

	out := make([]BarView, len(v.Stats.Distribution))
	for i, n := range v.Stats.Distribution {
		out[i] = BarView{
			Guesses: i + 1,
			Count:   n,
			Width:   fmt.Sprintf("width: %d%%", n*100/most),
			Mark:    v.Highlight == i+1,
		}
	}

	return out
}

// BarView is one bar of the guess distribution.
type BarView struct {
	Guesses int
	Count   int
	Width   string
	Mark    bool
}

// WinPercent is the win rate, rounded.
func (v StatsView) WinPercent() int { return int(v.Stats.WinRate + 0.5) }

// stateExpr is the expression of the page's starting signals.
func stateExpr(v PageView) string { return "keyfordle.state(" + js(v.ID()) + ")" }

// js returns v as a JavaScript literal.
func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}

	return string(b)
}

// pickExpr picks a search result.
func pickExpr(name string) string { return "$pick = " + js(name) + "; $query = " + js(name) }

// ImageMissing is the picture of a card whose image is not uploaded yet.
const ImageMissing = "/static/img/image-missing.svg"

// imageOr is a card's image, or ImageMissing when it has none.
func imageOr(src string) string {
	if src == "" {
		return ImageMissing
	}

	return src
}

// letterDelay staggers the flip of a new guess's letters.
func letterDelay(pos int) string { return fmt.Sprintf("animation-delay: %dms", (pos-1)*50) }

// PeekSections are the sections of the card view of a guess and of the
// answer: the image, the name, the line and the gallery link. The page
// shows the answer's view only after the game ends.
const PeekSections = kfui.Compact

// PeekCard is a card for the card view of mklv-ui peek. The gallery finds a
// card by its title, so the title is the ID.
func PeekCard(c cards.Card) kfui.Card {
	return kfui.Card{
		ID:     c.Name,
		Title:  c.Name,
		Image:  imageOr(c.Image),
		House:  c.House,
		Type:   c.CardType,
		Rarity: c.Rarity,
		Text:   c.CardText,
	}
}

// peekID is the element ID of the card view template of guess row i.
func peekID(i int) string { return "peek-" + strconv.Itoa(i) }
