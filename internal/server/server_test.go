package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
	"github.com/dmikalova/keyforge-wordle/internal/server"
	"github.com/dmikalova/keyforge-wordle/internal/store"
)

// fakeStore keeps days in memory with the same rules as the SQL.
type fakeStore struct {
	mu   sync.Mutex
	days map[string]*store.Day
	fail error
}

func newFakeStore() *fakeStore { return &fakeStore{days: map[string]*store.Day{}} }

// ClaimDay stores the candidate the fewest days hold, earliest first, as the
// SQL does.
func (f *fakeStore) ClaimDay(_ context.Context, date string, candidates []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return "", f.fail
	}

	if d, ok := f.days[date]; ok {
		return d.CardName, nil
	}

	uses := map[string]int{}
	for _, d := range f.days {
		uses[d.CardName]++
	}

	best := candidates[0]
	for _, c := range candidates {
		if uses[c] < uses[best] {
			best = c
		}
	}

	day, _ := time.Parse("2006-01-02", date)
	f.days[date] = &store.Day{Date: day, CardName: best}

	return best, nil
}

func (f *fakeStore) Day(_ context.Context, date string) (store.Day, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return store.Day{}, f.fail
	}

	d, ok := f.days[date]
	if !ok {
		return store.Day{}, store.ErrNoDay
	}

	return *d, nil
}

func (f *fakeStore) RecordFinish(
	_ context.Context,
	date string,
	won bool,
	guesses int,
) (store.Day, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	d, ok := f.days[date]
	if !ok {
		return store.Day{}, store.ErrNoDay
	}

	d.GamesPlayed++
	d.TotalGuesses += guesses

	if won {
		d.Wins++
	} else {
		d.Losses++
	}

	return *d, nil
}

func (f *fakeStore) PopularDays(_ context.Context, limit int) ([]store.Day, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		return nil, f.fail
	}

	days := []store.Day{}

	for _, d := range f.days {
		if d.GamesPlayed > 0 {
			days = append(days, *d)
		}
	}

	slices.SortFunc(days, func(a, b store.Day) int {
		if a.GamesPlayed != b.GamesPlayed {
			return b.GamesPlayed - a.GamesPlayed
		}

		return b.Date.Compare(a.Date)
	})

	return days[:min(limit, len(days))], nil
}

var noon = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

// poolNames are the test pool, in name order.
var poolNames = []string{
	"Ancient Bear", "Bear Flute", "Ether Spider", "Krump", "Lava Ball",
	"Punch", "Troll", "Unicorn", "Zap",
}

func testPool(t *testing.T) *cards.Pool {
	t.Helper()

	houses := []string{"Untamed", "Brobnar", "Dis", "Shadows"}
	power := "3"

	var entries []cards.Entry

	for i, name := range poolNames {
		entries = append(entries, cards.Entry{
			Name:      name,
			House:     houses[i%len(houses)],
			CardType:  "Creature",
			Rarity:    "Common",
			Amber:     i % 3,
			Power:     &power,
			Expansion: 341,
			Traits:    []string{}})
	}

	pool, err := cards.New(entries)
	if err != nil {
		t.Fatal(err)
	}

	return pool
}

func newServer(t *testing.T, st *fakeStore) http.Handler {
	t.Helper()

	return newServerAt(t, st, nil, noon)
}

// newServerAt is a server with a feedback handler and the clock stopped at
// now. A nil handler turns the form off.
func newServerAt(t *testing.T, st *fakeStore, fb *feedback.Handler, now time.Time) http.Handler {
	t.Helper()

	return server.New(server.Options{
		Pool:     testPool(t),
		Store:    st,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:      func() time.Time { return now },
		Feedback: fb,
		PreviewImages: func(context.Context, string) (image.Image, error) {
			return image.NewRGBA(image.Rect(0, 0, 40, 40)), nil
		},
	}).Handler()
}

func serve(h http.Handler, r *http.Request, tz string) *httptest.ResponseRecorder {
	if tz != "" {
		r.AddCookie(&http.Cookie{Name: "tz", Value: tz})
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func get(h http.Handler, path, tz string) *httptest.ResponseRecorder {
	return serve(h, httptest.NewRequest(http.MethodGet, path, nil), tz)
}

// send posts Datastar signals.
func send(t *testing.T, h http.Handler, path string, signals any) *httptest.ResponseRecorder {
	t.Helper()

	b, err := json.Marshal(signals)
	if err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Datastar-Request", "true")

	return serve(h, r, "")
}

// guess is the signals of one guess.
type guess struct {
	Date      string   `json:"date"`
	Guesses   []string `json:"guesses"`
	Pick      string   `json:"pick"`
	Continued bool     `json:"continued"`
	Revealed  bool     `json:"revealed"`
	Recorded  bool     `json:"recorded"`
	Rank      int      `json:"rank"`
}

// filledRows counts the guess rows with a card.
var filledRows = regexp.MustCompile(`class="row( fresh)?"`)

// allRows counts every guess row, filled or empty.
var allRows = regexp.MustCompile(`class="row( fresh| empty)?"`)

// answerOf opens a day's page, which claims the day, and returns its card.
func answerOf(t *testing.T, h http.Handler, st *fakeStore, date string) string {
	t.Helper()

	path := "/"
	if date != "2026-11-25" {
		path = "/d/" + date
	}

	if rec := get(h, path, ""); rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", path, rec.Code)
	}

	d, ok := st.days[date]
	if !ok {
		t.Fatalf("GET %s claimed no card", date)
	}

	return d.CardName
}

// missesFor returns the pool's names without the answer.
func missesFor(answer string) []string {
	return slices.DeleteFunc(slices.Clone(poolNames), func(s string) bool { return s == answer })
}

func TestPage(t *testing.T) {
	st := newFakeStore()
	h := newServer(t, st)

	rec := get(h, "/", "")
	body := rec.Body.String()
	answer := st.days["2026-11-25"].CardName

	if rec.Code != http.StatusOK || !strings.Contains(body, `data-today="2026-11-25"`) ||
		strings.Count(body, `class="row empty"`) != 6 {
		t.Fatalf("GET / = %d", rec.Code)
	}

	if strings.Contains(body, answer) {
		t.Errorf("the page holds the day's card %q", answer)
	}

	if rec.Header().Get("Cache-Control") != "no-cache" ||
		!slices.Contains(rec.Header().Values("Vary"), "Cookie") {
		t.Errorf("headers = %v", rec.Header())
	}

	if !strings.Contains(body, "A new card comes at midnight, your local time.") {
		t.Error("the help text does not name local midnight")
	}

	if !strings.Contains(body, `<a class="mk-mark" href="https://keyforge.cards"`) ||
		!strings.Contains(body, `fill="var(--primary-container)"`) {
		t.Error("the header key does not use the theme colors")
	}

	// The shared frame: the name, the date controls with Today off, the
	// rules in the Help dialog, the KFStats credit, and no footer.
	for _, want := range []string{
		`<span class="mk-name">KeyFordle</span>`,
		`<nav class="mk-datenav"`,
		`<button type="button" class="mk-datenav-today" disabled`,
		`data-mk-random`,
		`<dialog id="mk-help"`,
		"KeyFordle was created by the KFStats contributors (github.com/Valnor280/KFStats), " +
			"MIT License",
		`<script src="/static/mklv-ui/js/tz.js?v=`,
		`src="/static/js/keyfordle.js?v=`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page has no %s", want)
		}
	}

	if strings.Contains(body, "<footer") || strings.Contains(body, `src=""`) {
		t.Error("the page has a footer or an empty image")
	}

	// keyfordle.js waits for the page, so it loads with defer.
	if !regexp.MustCompile(`src="/static/js/keyfordle\.js\?v=[0-9a-f]+" defer`).MatchString(body) {
		t.Error("keyfordle.js is not deferred")
	}

	// A second load reads the stored card.
	st.days["2026-11-25"].CardName = "Bear Flute"
	get(h, "/", "")

	if len(st.days) != 1 || st.days["2026-11-25"].CardName != "Bear Flute" {
		t.Errorf("days = %v", st.days)
	}

	past := get(h, "/d/2019-06-01", "")
	if past.Code != http.StatusOK || !bytes.Contains(past.Body.Bytes(), []byte("(a past day)")) ||
		!bytes.Contains(past.Body.Bytes(), []byte(`<a class="mk-datenav-today" href="/"`)) ||
		!bytes.Contains(past.Body.Bytes(), []byte("<title>KeyFordle for Jun 1, 2019 - ")) ||
		!bytes.Contains(past.Body.Bytes(), []byte("Saturday, June 1, 2019 in KeyFordle")) {
		t.Errorf("a past day = %d", past.Code)
	}

	// A bad day, or a day that has not started anywhere, gets the 404 page.
	// At noon UTC the 26th has started at UTC+14.
	for _, date := range []string{"2018-11-14", "2026-11-27", "2019-13-01", "yesterday"} {
		if rec := get(h, "/d/"+date, ""); rec.Code != http.StatusNotFound ||
			!bytes.Contains(rec.Body.Bytes(), []byte("Page not found")) {
			t.Errorf("/d/%s = %d, want the 404 page", date, rec.Code)
		}
	}

	// An old day link goes to the home page.
	for _, date := range []string{"2019-06-01", "yesterday", ""} {
		rec := get(h, "/?date="+date, "")
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/" {
			t.Errorf(
				"?date=%s = %d %s, want a redirect to /",
				date,
				rec.Code,
				rec.Header().Get("Location"),
			)
		}
	}

	if rec := get(h, "/d/2026-11-26", ""); rec.Code != http.StatusOK {
		t.Errorf("/d/2026-11-26 = %d, want 200", rec.Code)
	}

	if rec := get(h, "/d/2018-11-15", ""); rec.Code != http.StatusOK ||
		!bytes.Contains(
			rec.Body.Bytes(),
			[]byte(`<button type="button" class="mk-icon-btn mk-prev" disabled`),
		) {
		t.Errorf("the first day = %d, want no previous arrow", rec.Code)
	}
}

func TestPageFailures(t *testing.T) {
	st := newFakeStore()
	h := newServer(t, st)

	st.days["2026-11-25"] = &store.Day{CardName: "Removed From The Pool"}

	if rec := get(h, "/", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("a stored card missing from the pool = %d", rec.Code)
	}

	st.fail = errors.New("database down")

	if rec := get(h, "/d/2020-01-01", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("the store down = %d", rec.Code)
	}
}

// TestGuessWin plays today: a miss, a refused repeat, then the card. The card
// stays out of every answer until the game ends, and the totals count the
// game once.
func TestGuessWin(t *testing.T) {
	st := newFakeStore()
	h := newServer(t, st)
	answer := answerOf(t, h, st, "2026-11-25")
	miss := missesFor(answer)[0]

	rec := send(t, h, "/guess", guess{Date: "2026-11-25", Pick: miss})
	body := rec.Body.String()

	if rec.Code != http.StatusOK || len(filledRows.FindAllString(body, -1)) != 1 ||
		!strings.Contains(body, `class="row fresh"`) {
		t.Fatalf("a miss = %d %s", rec.Code, body)
	}

	if strings.Contains(body, answer) || !strings.Contains(body, `"targetCard":null`) {
		t.Errorf("a miss shows the card %q: %s", answer, body)
	}

	if !strings.Contains(body, `"guesses":["`+miss+`"]`) {
		t.Errorf("a miss does not save the guess: %s", body)
	}

	rec = send(t, h, "/guess", guess{Date: "2026-11-25", Guesses: []string{miss}, Pick: miss})
	if !bytes.Contains(rec.Body.Bytes(), []byte("You already guessed this card!")) {
		t.Errorf("a repeat = %s", rec.Body.String())
	}

	rec = send(t, h, "/guess", guess{Date: "2026-11-25", Guesses: []string{miss}, Pick: "Nope"})
	if !bytes.Contains(rec.Body.Bytes(), []byte("Pick a card from the list.")) {
		t.Errorf("an unknown card = %s", rec.Body.String())
	}

	rec = send(t, h, "/guess", guess{Date: "2026-11-25", Guesses: []string{miss}, Pick: answer})
	body = rec.Body.String()

	for _, want := range []string{
		"Congratulations! You found it!", "Guessed in 2/6 tries", `"recorded":true`,
		`"rank":1`, "Today&#39;s Statistics", `"gameWon":true`, "I was the 1st to finish!",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("a win lacks %q: %s", want, body)
		}
	}

	if d := st.days["2026-11-25"]; d.GamesPlayed != 1 || d.Wins != 1 || d.TotalGuesses != 2 {
		t.Errorf("the totals after a win = %+v", d)
	}

	// A reload replays the game and counts nothing again.
	rec = send(
		t,
		h,
		"/guess",
		guess{Date: "2026-11-25", Guesses: []string{miss, answer}, Recorded: true, Rank: 1},
	)
	if !bytes.Contains(rec.Body.Bytes(), []byte("Congratulations")) ||
		st.days["2026-11-25"].GamesPlayed != 1 {
		t.Errorf("a replay = %s, totals %+v", rec.Body.String(), st.days["2026-11-25"])
	}

	// A replay without the count mark does not count either: only a guess
	// that ends the game does.
	send(t, h, "/guess", guess{Date: "2026-11-25", Guesses: []string{miss, answer}})

	if st.days["2026-11-25"].GamesPlayed != 1 {
		t.Errorf("a replay counted: %+v", st.days["2026-11-25"])
	}

	// A guess after the win is refused.
	rec = send(
		t,
		h,
		"/guess",
		guess{Date: "2026-11-25", Guesses: []string{miss, answer}, Pick: missesFor(answer)[1]},
	)
	if len(filledRows.FindAllString(rec.Body.String(), -1)) != 2 {
		t.Errorf("a guess after the win = %s", rec.Body.String())
	}
}

// TestGuessLoss plays a past day: six misses, Continue, a seventh miss, then
// Show answer.
func TestGuessLoss(t *testing.T) {
	st := newFakeStore()
	h := newServer(t, st)
	answer := answerOf(t, h, st, "2019-06-01")
	misses := missesFor(answer)

	rec := send(t, h, "/guess", guess{Date: "2019-06-01", Guesses: misses[:5], Pick: misses[5]})
	body := rec.Body.String()

	if !strings.Contains(body, "Out of guesses after 6 tries.") || strings.Contains(body, answer) ||
		!strings.Contains(body, `"recorded":true`) {
		t.Errorf("six misses = %s", body)
	}

	if d := st.days["2019-06-01"]; d.GamesPlayed != 1 || d.Losses != 1 || d.TotalGuesses != 6 {
		t.Errorf("the totals after a loss = %+v", d)
	}

	rec = send(
		t,
		h,
		"/guess",
		guess{Date: "2019-06-01", Guesses: misses[:6], Continued: true, Recorded: true},
	)
	if body := rec.Body.String(); len(allRows.FindAllString(body, -1)) != 7 ||
		!strings.Contains(body, "Still guessing.") {
		t.Errorf("Continue = %s", body)
	}

	rec = send(t, h, "/guess", guess{
		Date: "2019-06-01", Guesses: misses[:6], Pick: misses[6], Continued: true, Recorded: true,
	})
	if body := rec.Body.String(); len(filledRows.FindAllString(body, -1)) != 7 ||
		strings.Contains(body, answer) {
		t.Errorf("a seventh miss = %s", body)
	}

	if st.days["2019-06-01"].GamesPlayed != 1 {
		t.Errorf("a miss after the loss counted: %+v", st.days["2019-06-01"])
	}

	rec = send(t, h, "/guess", guess{
		Date: "2019-06-01", Guesses: misses[:7], Continued: true, Revealed: true, Recorded: true,
	})
	body = rec.Body.String()

	for _, want := range []string{"Better luck tomorrow!", answer, "You used 7 guesses", "Failed"} {
		if !strings.Contains(body, want) {
			t.Errorf("Show answer lacks %q: %s", want, body)
		}
	}

	// Show answer before six misses does nothing.
	rec = send(t, h, "/guess", guess{Date: "2019-06-01", Guesses: misses[:1], Revealed: true})
	if bytes.Contains(rec.Body.Bytes(), []byte(answer)) {
		t.Errorf("an early Show answer shows the card: %s", rec.Body.String())
	}
}

func TestGuessRefusals(t *testing.T) {
	h := newServer(t, newFakeStore())

	if rec := send(
		t,
		h,
		"/guess",
		guess{Date: "2026-11-27", Pick: "Krump"},
	); rec.Code != http.StatusBadRequest {
		t.Errorf("a future day = %d", rec.Code)
	}

	long := make([]string, 201)
	for i := range long {
		long[i] = "Krump"
	}

	if rec := send(
		t,
		h,
		"/guess",
		guess{Date: "2026-11-25", Guesses: long},
	); rec.Code != http.StatusBadRequest {
		t.Errorf("201 guesses = %d", rec.Code)
	}

	r := httptest.NewRequest(http.MethodPost, "/guess", strings.NewReader(`{"date":`))
	r.Header.Set("Content-Type", "application/json")

	if rec := serve(h, r, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d", rec.Code)
	}

	r = httptest.NewRequest(http.MethodPost, "/guess", strings.NewReader(`{"date":"2026-11-25"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")

	if rec := serve(h, r, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a cross-origin guess = %d, want 403", rec.Code)
	}
}

func TestSearch(t *testing.T) {
	h := newServer(t, newFakeStore())

	search := func(signals string) string {
		return get(h, "/search?datastar="+url.QueryEscape(signals), "").Body.String()
	}

	body := search(`{"query":"bear","guesses":["Bear Flute"]}`)
	if !strings.Contains(body, "Ancient Bear") || strings.Contains(body, "Bear Flute") {
		t.Errorf("search without the guessed card = %s", body)
	}

	if body := search(`{"query":"b","guesses":[]}`); strings.Contains(body, "result-name") {
		t.Errorf("a one-letter search = %s", body)
	}

	if rec := get(
		h,
		"/search",
		"",
	); rec.Code != http.StatusOK ||
		bytes.Contains(rec.Body.Bytes(), []byte("result-name")) {
		t.Errorf("a search without signals = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlayerStatsAndRandomDay(t *testing.T) {
	h := newServer(t, newFakeStore())

	played := []map[string]any{
		{"date": "2026-11-24", "guesses": 2, "won": true},
		{"date": "2026-11-25", "guesses": 6, "won": false},
	}

	rec := send(t, h, "/stats", map[string]any{"date": "2026-11-24", "played": played})
	body := rec.Body.String()

	for _, want := range []string{
		"Guesses per win", `<dd>2</dd><dt>Played</dt>`, `<dd>50</dd><dt>Win %</dt>`,
		"bar mark", `mklvUI.open("mystats")`, `"played":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("stats lacks %q: %s", want, body)
		}
	}

	// Random goes to a past day that the player has not played.
	rec = send(t, h, "/random", map[string]any{"date": "2026-11-25", "played": played})
	if body := rec.Body.String(); !strings.Contains(body, "/d/") ||
		strings.Contains(body, "2026-11-24") || strings.Contains(body, "2026-11-25") {
		t.Errorf("random day = %s", body)
	}

	// Without the page script, the Random link goes to a past day.
	for range 20 {
		rec = get(h, "/random", "")

		loc := rec.Header().Get("Location")
		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/d/") ||
			loc >= "/d/2026-11-25" {
			t.Fatalf("GET /random = %d %q, want a past day", rec.Code, loc)
		}
	}
}

func TestCalendar(t *testing.T) {
	h := newServer(t, newFakeStore())

	rec := get(h, "/calendar?month=2019-06&day=2019-06-01", "")
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, `id="mk-calendar"`) ||
		!strings.Contains(body, `href="/d/2019-06-01"`) ||
		!slices.Contains(rec.Header().Values("Vary"), "Cookie") {
		t.Errorf("calendar = %d %s", rec.Code, body)
	}
}

// todayOf reads the player's today from a page.
var todayOf = regexp.MustCompile(`data-today="([0-9-]+)"`)

// TestLocalDay pins the player's today: the date in the zone that the tz
// cookie names, or the UTC date without a valid cookie.
func TestLocalDay(t *testing.T) {
	// 11:00 UTC on 2026-11-25 is 01:00 on the 26th in Kiritimati (UTC+14)
	// and 00:00 on the 25th in Pago Pago (UTC-11).
	at := time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		tz   string
		now  time.Time
		want string
	}{
		{"no cookie", "", at, "2026-11-25"},
		{"zone ahead", "Pacific/Kiritimati", at, "2026-11-26"},
		{"zone behind", "Pacific/Pago_Pago", at, "2026-11-25"},
		{
			"zone behind before its midnight",
			"Pacific/Pago_Pago",
			at.Add(-time.Second),
			"2026-11-24",
		},
		{"invalid zone", "Mars/Olympus_Mons", at, "2026-11-25"},
		{"zone name too long", "Pacific/" + strings.Repeat("K", 60), at, "2026-11-25"},
	}

	for _, c := range cases {
		st := newFakeStore()
		h := newServerAt(t, st, nil, c.now)

		rec := get(h, "/", c.tz)
		if m := todayOf.FindStringSubmatch(rec.Body.String()); m == nil || m[1] != c.want {
			t.Errorf("%s: today = %v, want %s", c.name, m, c.want)
		}

		if _, ok := st.days[c.want]; !ok {
			t.Errorf("%s: the card of %s was not claimed", c.name, c.want)
		}
	}
}

// TestLocalDayKeepsTheCard pins that a date's card does not depend on the
// zone that asks for it.
func TestLocalDayKeepsTheCard(t *testing.T) {
	at := time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)

	ahead := newFakeStore()
	get(newServerAt(t, ahead, nil, at), "/", "Pacific/Kiritimati")

	byDate := newFakeStore()
	get(newServerAt(t, byDate, nil, at), "/d/2026-11-26", "")

	if ahead.days["2026-11-26"].CardName != byDate.days["2026-11-26"].CardName {
		t.Errorf("Kiritimati's today = %q, the 26th by date = %q",
			ahead.days["2026-11-26"].CardName, byDate.days["2026-11-26"].CardName)
	}
}

// TestFutureBoundary pins the future rule: a day opens when it starts at
// UTC+14, at 10:00 UTC the day before. Every zone may open it by date.
func TestFutureBoundary(t *testing.T) {
	cases := []struct {
		now  time.Time
		code int
	}{
		{time.Date(2026, 11, 25, 9, 59, 59, 0, time.UTC), http.StatusNotFound},
		{time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC), http.StatusOK},
	}

	for _, c := range cases {
		for _, tz := range []string{"", "Pacific/Pago_Pago", "Pacific/Kiritimati"} {
			h := newServerAt(t, newFakeStore(), nil, c.now)

			if rec := get(h, "/d/2026-11-26", tz); rec.Code != c.code {
				t.Errorf("at %s with tz %q: the 26th = %d, want %d", c.now, tz, rec.Code, c.code)
			}
		}
	}
}

func TestCardSearch(t *testing.T) {
	h := newServer(t, newFakeStore())

	rec := get(h, "/api/decks/public/card_search/?search=bear&limit=1", "")

	var body struct {
		Results []cards.Card `json:"results"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Results) != 1 {
		t.Errorf("card_search = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPopularDays(t *testing.T) {
	st := newFakeStore()
	h := newServer(t, st)

	plays := map[string]int{"2019-01-01": 1, "2020-01-01": 3, "2021-01-01": 2, "2022-01-01": 0}
	for date, n := range plays {
		d, _ := time.Parse("2006-01-02", date)
		st.days[date] = &store.Day{Date: d, CardName: "Krump", GamesPlayed: n}
	}

	rec := get(h, "/api/decks/public/keyfordle_days/", "")

	var body struct {
		Days []map[string]any `json:"days"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("keyfordle_days = %d %s", rec.Code, rec.Body.String())
	}

	var got []string

	for _, d := range body.Days {
		date, _ := d["date"].(string)
		got = append(got, date)

		if _, ok := d["card_of_the_day"]; ok {
			t.Errorf("popular day %v names its card", d["date"])
		}
	}

	if want := []string{"2020-01-01", "2021-01-01", "2019-01-01"}; !slices.Equal(got, want) {
		t.Errorf("popular days = %v, want %v", got, want)
	}

	if page := get(
		h,
		"/d/2020-01-01",
		"",
	).Body.String(); !strings.Contains(
		page,
		"Jan 1, 2020 · 3",
	) ||
		!strings.Contains(page, `class="chip current"`) {
		t.Error("the page does not list the most played days")
	}

	st.fail = errors.New("down")

	if rec := get(
		h,
		"/api/decks/public/keyfordle_days/",
		"",
	); rec.Code != http.StatusInternalServerError {
		t.Errorf("keyfordle_days with the store down = %d", rec.Code)
	}
}

func TestRoutes(t *testing.T) {
	h := newServer(t, newFakeStore())

	cases := []struct {
		path     string
		code     int
		location string
	}{
		{"/health", http.StatusOK, ""},
		{"/favicon.svg", http.StatusOK, ""},
		{"/og.jpg", http.StatusOK, ""},
		{"/static/js/keyfordle.js", http.StatusOK, ""},
		{"/assets/Aember.png", http.StatusMovedPermanently, "/static/img/Aember.png"},
		{"/api/nope/", http.StatusNotFound, ""},
		// The React page's API routes that held or counted the day's card.
		{"/api/decks/public/daily_card/", http.StatusNotFound, ""},
		{"/api/decks/public/keyfordle_stats/", http.StatusNotFound, ""},
		{"/anything", http.StatusNotFound, ""},
		{"/static/mklv-ui/js/tz.js", http.StatusOK, ""},
		{"/static/mklv-ui/js/calendar.js", http.StatusOK, ""},
		{"/sitemap.xml", http.StatusOK, ""},
		// A trailing slash goes to the path without it, but not under /api/.
		{"/d/2019-06-01/", http.StatusMovedPermanently, "/d/2019-06-01"},
		{"/d/2019-06-01", http.StatusOK, ""},
		{"/api/decks/public/card_search/?search=bear", http.StatusOK, ""},
	}

	for _, c := range cases {
		rec := get(h, c.path, "")
		if rec.Code != c.code || rec.Header().Get("Location") != c.location {
			t.Errorf(
				"%s = %d %q, want %d %q",
				c.path,
				rec.Code,
				rec.Header().Get("Location"),
				c.code,
				c.location,
			)
		}
	}

	if rec := serve(
		h,
		httptest.NewRequest(http.MethodPost, "/", nil),
		"",
	); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d, want 405", rec.Code)
	}
}

func TestFeedback(t *testing.T) {
	var (
		posts int
		sent  string
	)

	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++

		b, _ := io.ReadAll(r.Body)
		sent = string(b)

		w.WriteHeader(http.StatusNoContent)
	}))
	defer discord.Close()

	post := func(origin string) *http.Request {
		r := httptest.NewRequest(
			http.MethodPost,
			"/api/feedback",
			strings.NewReader(`{"message":"hi","date":"2026-11-24"}`),
		)
		r.Header.Set("Content-Type", "application/json")

		if origin != "" {
			r.Header.Set("Origin", origin)
		}

		return r
	}

	off := newServer(t, newFakeStore())

	if rec := get(
		off,
		"/api/feedback",
		"",
	); !bytes.Contains(
		rec.Body.Bytes(),
		[]byte(`"enabled":false`),
	) {
		t.Errorf("status without a webhook = %s", rec.Body.String())
	}

	if rec := serve(off, post(""), ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST without a webhook = %d, want 503", rec.Code)
	}

	if bytes.Contains(get(off, "/", "").Body.Bytes(), []byte(`data-mk-open="mk-feedback"`)) {
		t.Error("the page shows the feedback item without a webhook")
	}

	on := newServerAt(t, newFakeStore(), server.Feedback(discord.URL, nil, nil), noon)

	page := get(on, "/d/2026-11-24", "").Body.Bytes()
	if !bytes.Contains(page, []byte(`data-mk-open="mk-feedback"`)) ||
		!bytes.Contains(page, []byte(`data-date="2026-11-24"`)) {
		t.Error("the page has no feedback item with the day")
	}

	if rec := serve(on, post("https://evil.example"), ""); rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin POST = %d, want 403", rec.Code)
	}

	if rec := serve(on, post(""), ""); rec.Code != http.StatusNoContent || posts != 1 ||
		!strings.Contains(sent, "2026-11-24") {
		t.Errorf(
			"POST = %d with %d posts %s, want 204 and 1 post with the day",
			rec.Code,
			posts,
			sent,
		)
	}
}

// TestLinkPreview checks that a page points at the versioned KeyFordle
// preview of keyforge-ui, and that the old /og.jpg serves the same image.
func TestLinkPreview(t *testing.T) {
	h := newServer(t, newFakeStore())

	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))

	// The home page points at the preview of today, a day page at its own.
	want := `<meta property="og:image" content="https://keyfordle.keyforge.cards/og/d/2026-11-25.jpg">`
	if !bytes.Contains(page.Body.Bytes(), []byte(want)) {
		t.Errorf("the page has no %q", want)
	}

	img := httptest.NewRecorder()
	h.ServeHTTP(img, httptest.NewRequest(http.MethodGet, "/og.jpg", nil))

	if img.Code != http.StatusOK || img.Header().Get("Content-Type") != "image/jpeg" ||
		img.Body.Len() < 10_000 {
		t.Errorf(
			"/og.jpg: %d %s %d bytes",
			img.Code,
			img.Header().Get("Content-Type"),
			img.Body.Len(),
		)
	}
}

// TestDayPreview checks the preview of a day: a JPEG with a long cache, and
// a 404 for a day that has not started or a bad path.
func TestDayPreview(t *testing.T) {
	h := newServer(t, newFakeStore())

	for path, code := range map[string]int{
		"/og/d/2026-11-25.jpg": http.StatusOK,
		"/og/d/2026-11-20.jpg": http.StatusOK,
		"/og/d/2027-01-01.jpg": http.StatusNotFound,
		"/og/d/2026-11-25.png": http.StatusNotFound,
		"/og/d/nope.jpg":       http.StatusNotFound,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))

		if w.Code != code {
			t.Errorf("%s: %d, want %d", path, w.Code, code)

			continue
		}

		if code == http.StatusOK && (w.Header().Get("Content-Type") != "image/jpeg" ||
			!strings.Contains(w.Header().Get("Cache-Control"), "immutable")) {
			t.Errorf(
				"%s: %s %s",
				path,
				w.Header().Get("Content-Type"),
				w.Header().Get("Cache-Control"),
			)
		}
	}
}
