// Package server serves KeyFordle over HTTP.
//
// The game page is Go, templ and Datastar. The server checks each guess and
// answers with the hints, so the page never holds the day's card before the
// game ends. The player's guesses live in the browser's localStorage; each
// request sends them, and the server replays the game from them.
package server

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/httpx"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/localday"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
	"github.com/dmikalova/keyforge-wordle/internal/game"
	"github.com/dmikalova/keyforge-wordle/internal/store"
	"github.com/dmikalova/keyforge-wordle/internal/web"
)

// Search limits. The page asks for the cap, so its dropdown can fill the
// window. The cap keeps one request from returning the whole pool.
const (
	defaultSearchLimit = 20
	maxSearchLimit     = 50
	// minQuery is the shortest search the page sends.
	minQuery = 2
)

// maxSignalBytes bounds a request's signals. A player with every day played
// sends about 50 bytes a day.
const maxSignalBytes = 1 << 20

// maxPlayed bounds the saved games one request may report.
const maxPlayed = 20000

// popularShown is how many of the most played days the page offers.
const popularShown = 5

// dateLayout is how a day is written in URLs and in SQL.
const dateLayout = game.DateLayout

// Store is the state the server reads and writes. *store.Store implements it.
type Store interface {
	ClaimDay(ctx context.Context, date string, candidates []string) (string, error)
	Day(ctx context.Context, date string) (store.Day, error)
	RecordFinish(ctx context.Context, date string, won bool, guesses int) (store.Day, error)
	PopularDays(ctx context.Context, limit int) ([]store.Day, error)
}

// Server wires the pool and the store to the routes.
type Server struct {
	pool  *cards.Pool
	store Store
	log   *slog.Logger
	now   func() time.Time
	// feedback posts the feedback form to Discord. It is never nil; a handler
	// without a webhook is the turned-off form.
	feedback *feedback.Handler
	// og draws the link preview of each day.
	og *dayPreviews
}

// Options configures a Server.
type Options struct {
	Pool   *cards.Pool
	Store  Store
	Logger *slog.Logger
	// Now is the clock. It defaults to time.Now; tests set it.
	Now func() time.Time
	// Feedback posts the feedback form. Nil turns the form off.
	Feedback *feedback.Handler
	// PreviewImages loads the images of the day previews. Nil gets them from
	// the public bucket; tests set it.
	PreviewImages kfpreview.Images
}

// New returns a Server.
func New(o Options) *Server {
	now := o.Now
	if now == nil {
		now = time.Now
	}

	log := o.Logger
	if log == nil {
		log = slog.Default()
	}

	fb := o.Feedback
	if fb == nil {
		fb = Feedback("", log, now)
	}

	return &Server{
		pool: o.Pool, store: o.Store, log: log, now: now, feedback: fb,
		og: newDayPreviews(o.PreviewImages),
	}
}

// Feedback returns the handler of the feedback form. It posts each message
// to the Discord webhook, with the day on the page. An empty webhook turns
// the form off: the page has no Feedback item, and a post gets 503.
func Feedback(webhook string, log *slog.Logger, now func() time.Time) *feedback.Handler {
	return feedback.New(feedback.Config{
		Site:     "keyfordle.keyforge.cards",
		Sender:   feedback.NewDiscord(webhook),
		Describe: feedback.Day("Day", "date", now),
		Logger:   log,
	})
}

// Handler returns the routed handler. Cross-origin protection rejects a POST
// whose Origin or Sec-Fetch-Site says it came from another site.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.handleHome)
	mux.HandleFunc("GET /d/{date}", s.handleDay)
	mux.HandleFunc("POST /guess", s.handleGuess)
	mux.HandleFunc("GET /search", s.handleSearch)
	// The month buttons of the calendar. The month depends on the tz cookie.
	months := layout.MonthHandler(
		func(r *http.Request) layout.CalendarHooks { return web.CalendarHooks(s.today(r)) },
		s.today,
	)
	mux.HandleFunc("GET /calendar", func(w http.ResponseWriter, r *http.Request) {
		varyByZone(w)
		months.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /stats", s.handleStats)
	mux.HandleFunc("POST /random", s.handleRandom)
	mux.HandleFunc("GET /random", s.handleRandomLink)
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.Handle("GET /robots.txt", robots.Handler(robots.Sitemap(web.Origin+sitemap.Path)))

	pages := sitemap.Handler(sitemap.Static(sitemap.URL{Loc: web.Origin + "/"}))
	mux.Handle("GET "+sitemap.Path, pages)
	mux.Handle("GET "+sitemap.PartPattern, pages)
	mux.Handle("GET /favicon.svg", web.FaviconHandler())
	mux.Handle("GET /og.jpg", web.OGHandler())
	mux.HandleFunc("GET /og/d/{file}", s.handleOGDay)
	mux.Handle("GET /static/", web.StaticHandler())
	// The React page served its images under /assets/.
	mux.HandleFunc("GET /assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(
			w,
			r,
			"/static/img/"+path.Base(r.PathValue("name")),
			http.StatusMovedPermanently,
		)
	})
	mux.HandleFunc("GET /api/decks/public/card_search/{$}", s.handleCardSearch)
	mux.HandleFunc("GET /api/decks/public/keyfordle_days/{$}", s.handlePopularDays)
	mux.HandleFunc("GET /api/feedback", s.handleFeedbackStatus)
	mux.Handle("POST /api/feedback", s.feedback)
	apiNotFound := func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "Not found")
	}
	mux.HandleFunc("GET /api/", apiNotFound)
	mux.HandleFunc("POST /api/", apiNotFound)
	// Every other path gets the 404 page in the page shell.
	mux.Handle("GET /", web.NotFoundHandler(s.feedback.Enabled()))

	// The upstream API paths end in a slash, so TrimSlash keeps /api/.
	h := httpx.Headers(httpx.TrimSlash(http.NewCrossOriginProtection().Handler(mux), "/api/"))

	return limit(compress.Wrap(h, compress.Default))
}

// handleHealth is liveness only. It does not touch the database, so a database
// outage does not make Cloud Run replace a healthy instance.
func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

// handleFeedbackStatus says whether the feedback form is on.
func (s *Server) handleFeedbackStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": s.feedback.Enabled()})
}

// errBadDay is the answer to a day outside FirstDay to today.
var errBadDay = errors.New("date must be a YYYY-MM-DD day from " +
	web.FirstDay.Format(dateLayout) + " to today")

// today is the player's date: the date in the zone that the tz cookie names,
// or the UTC date without the cookie. Upstream changed days at midnight UTC.
func (s *Server) today(r *http.Request) time.Time {
	return localday.Today(s.now(), localday.Zone(r))
}

// dayOf returns the day a request names, or the player's today when it names
// none. A day is open once it has started somewhere on Earth. A later day is
// refused, so no one can see a card before its day.
func (s *Server) dayOf(r *http.Request, requested string) (time.Time, error) {
	if requested == "" {
		return s.today(r), nil
	}

	day, err := time.Parse(dateLayout, requested)
	if err != nil || !localday.Playable(day, web.FirstDay, s.now()) {
		return time.Time{}, errBadDay
	}

	return day, nil
}

// claimDay returns the card of a day. A new day takes the pool's first
// candidate that no other day holds. Every day, past or present, picks from
// the whole pool.
func (s *Server) claimDay(ctx context.Context, day time.Time) (cards.Card, error) {
	name, err := s.store.ClaimDay(ctx, day.Format(dateLayout), s.pool.Candidates(day))
	if err != nil {
		return cards.Card{}, err
	}

	card, ok := s.pool.ByName(name)
	if !ok {
		return cards.Card{}, errors.New(
			"the stored card " + strconv.Quote(name) + " is not in the pool",
		)
	}

	return card, nil
}

// handleHome serves the game of the player's today. An old day link,
// /?date=YYYY-MM-DD, goes to the home page.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("date") {
		http.Redirect(w, r, "/", http.StatusMovedPermanently)

		return
	}

	s.servePage(w, r, s.today(r), "/")
}

// handleDay serves the game of /d/YYYY-MM-DD. A bad day, or a day that has
// not started anywhere, gets the 404 page.
func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	date := r.PathValue("date")

	day, err := s.dayOf(r, date)
	if err != nil {
		web.NotFoundHandler(s.feedback.Enabled()).ServeHTTP(w, r)

		return
	}

	s.servePage(w, r, day, "/d/"+day.Format(dateLayout))
}

// servePage serves the game of a day. The page shows an empty board. The
// page script sends the saved guesses, and the guess route fills the board.
func (s *Server) servePage(w http.ResponseWriter, r *http.Request, day time.Time, path string) {
	ctx := r.Context()

	target, err := s.claimDay(ctx, day)
	if err != nil {
		s.fail(w, "claim the day", err)

		return
	}

	today := s.today(r)
	st := game.State{}

	v := web.PageView{
		Path:     path,
		Day:      day,
		Today:    today,
		Feedback: s.feedback.Enabled(),
		Game:     web.NewGameView(&st, target, day, 0, false),
		Stats:    s.dayStats(ctx, day, today),
		Popular:  s.popular(ctx, day, today),
		Cal:      web.CalendarFor(day, today),
	}

	// The page depends on the tz cookie and on the day's totals.
	w.Header().Set("Cache-Control", "no-cache")
	varyByZone(w)
	s.render(w, r, web.GamePage(v))
}

// dayStats returns a day's totals. A failure is logged, and the page shows
// no totals.
func (s *Server) dayStats(ctx context.Context, day, today time.Time) web.DayStats {
	id := day.Format(dateLayout)

	d, err := s.store.Day(ctx, id)
	if err != nil {
		if !errors.Is(err, store.ErrNoDay) {
			s.log.Error("day stats", "error", err)
		}

		return web.NewDayStats(id, day.Equal(today), 0, 0, 0, 0)
	}

	return web.NewDayStats(id, day.Equal(today), d.GamesPlayed, d.Wins, d.Losses, d.TotalGuesses)
}

// popular returns the most played days, up to today. A failure is logged, and
// the page shows none.
func (s *Server) popular(ctx context.Context, day, today time.Time) []web.PopularDay {
	days, err := s.store.PopularDays(ctx, popularDaysLimit)
	if err != nil {
		s.log.Error("popular days", "error", err)

		return nil
	}

	var out []web.PopularDay

	for _, d := range days {
		date := time.Date(d.Date.Year(), d.Date.Month(), d.Date.Day(), 0, 0, 0, 0, time.UTC)
		if date.After(today) || len(out) == popularShown {
			continue
		}

		out = append(out, web.PopularDay{
			URL:     web.DayURL(date, today),
			Label:   date.Format("Jan 2, 2006"),
			Plays:   d.GamesPlayed,
			Current: date.Equal(day),
		})
	}

	return out
}

// guessSignals are the signals a guess sends: the day, the saved game and
// the picked card.
type guessSignals struct {
	Date      string   `json:"date"`
	Guesses   []string `json:"guesses"`
	Pick      string   `json:"pick"`
	Continued bool     `json:"continued"`
	Revealed  bool     `json:"revealed"`
	Recorded  bool     `json:"recorded"`
	Rank      int      `json:"rank"`
}

// guessMessages are the answers to a refused guess.
var guessMessages = map[error]string{
	game.ErrRepeat:      "You already guessed this card!",
	game.ErrUnknownCard: "Pick a card from the list.",
}

// handleGuess replays the saved game, adds the picked card, and answers with
// the board. Without a pick it only replays, as on a page load, Continue and
// Show answer. The day's totals count a game once, when the guess that ends
// it comes and the browser has not counted it before.
func (s *Server) handleGuess(w http.ResponseWriter, r *http.Request) {
	var in guessSignals

	r.Body = http.MaxBytesReader(w, r.Body, maxSignalBytes)
	if err := datastar.ReadSignals(r, &in); err != nil || len(in.Guesses) > game.MaxReplay {
		http.Error(w, "bad request", http.StatusBadRequest)

		return
	}

	day, err := s.dayOf(r, in.Date)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	ctx := r.Context()

	target, err := s.claimDay(ctx, day)
	if err != nil {
		s.fail(w, "claim the day to guess", err)

		return
	}

	st := game.Replay(s.pool, target, in.Guesses, in.Continued, in.Revealed)
	wasFinished := st.Finished()

	var message string

	fresh := false

	if in.Pick != "" {
		err := st.Apply(s.pool, target, in.Pick)
		fresh = err == nil
		message = guessMessages[err]
	}

	sse := datastar.NewSSE(w, r)
	rank, recorded := in.Rank, in.Recorded

	if fresh && !wasFinished && st.Finished() && !recorded {
		d, err := s.store.RecordFinish(ctx, day.Format(dateLayout), st.Won, len(st.Guesses))
		if err != nil {
			s.log.Error("record a finished game", "error", err)
		} else {
			rank, recorded = d.GamesPlayed, true
			s.patch(sse, web.Stats(web.NewDayStats(
				day.Format(dateLayout), day.Equal(s.today(r)),
				d.GamesPlayed, d.Wins, d.Losses, d.TotalGuesses,
			)))
		}
	}

	gv := web.NewGameView(&st, target, day, rank, fresh)
	gv.Message = message
	s.patch(sse, web.Game(gv))

	names := make([]string, len(st.Guesses))
	for i, g := range st.Guesses {
		names[i] = g.Card.Name
	}

	signals := map[string]any{
		"guesses":   names,
		"pick":      "",
		"recorded":  recorded,
		"rank":      rank,
		"continued": st.Continued,
		"revealed":  st.Revealed,
		"_save":     st.Save(day.Format(dateLayout), target, rank),
		"_finished": st.Finished(),
		"_open":     false,
	}

	if fresh {
		signals["query"] = ""
	}

	if err := sse.MarshalAndPatchSignals(signals); err != nil {
		s.log.Warn("patch the signals", "error", err)
	}
}

// searchSignals are the signals the search sends.
type searchSignals struct {
	Query   string   `json:"query"`
	Guesses []string `json:"guesses"`
}

// handleSearch answers the search box with the cards whose names match,
// without the cards the game already has.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var in searchSignals
	if err := datastar.ReadSignals(r, &in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)

		return
	}

	var out []web.ResultView

	if len([]rune(strings.TrimSpace(in.Query))) >= minQuery {
		for _, c := range s.pool.Search(in.Query, maxSearchLimit) {
			if !slices.Contains(in.Guesses, c.Name) {
				out = append(out, web.NewResultView(c))
			}
		}
	}

	s.patch(datastar.NewSSE(w, r), web.Results(out))
}

// playedSignals are the signals that Your stats and Random day send: the
// day on the page and every game saved in the browser.
type playedSignals struct {
	Date   string        `json:"date"`
	Played []game.Played `json:"played"`
}

func (s *Server) readPlayed(w http.ResponseWriter, r *http.Request) (playedSignals, bool) {
	var in playedSignals

	r.Body = http.MaxBytesReader(w, r.Body, maxSignalBytes)
	if err := datastar.ReadSignals(r, &in); err != nil || len(in.Played) > maxPlayed {
		http.Error(w, "bad request", http.StatusBadRequest)

		return in, false
	}

	return in, true
}

// handleStats opens the player's own results.
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readPlayed(w, r)
	if !ok {
		return
	}

	v := web.StatsView{Stats: game.Stats(in.Played, s.today(r).Format(dateLayout))}

	for _, p := range in.Played {
		if p.Date == in.Date && p.Status() == game.StatusWon {
			v.Highlight = p.Guesses
		}
	}

	sse := datastar.NewSSE(w, r)
	s.patch(sse, web.StatsBody(v))

	if err := sse.MarshalAndPatchSignals(map[string]any{"played": []game.Played{}}); err != nil {
		s.log.Warn("patch the signals", "error", err)
	}

	// mklvUI.open closes the other dialogs and the menu first.
	if err := sse.ExecuteScript(`mklvUI.open("mystats")`); err != nil {
		s.log.Warn("open the stats", "error", err)
	}
}

// handleRandom goes to a random day the player has not played.
func (s *Server) handleRandom(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readPlayed(w, r)
	if !ok {
		return
	}

	today := s.today(r)

	current, err := time.Parse(dateLayout, in.Date)
	if err != nil {
		current = today
	}

	day := game.RandomDay(web.FirstDay, today.AddDate(0, 0, -1), current, in.Played, newRNG())

	if err := datastar.NewSSE(w, r).Redirect(web.DayURL(day, today)); err != nil {
		s.log.Warn("go to a random day", "error", err)
	}
}

// handleRandomLink is the Random link without the page script: a random past
// day. With the script, the link posts the saved games to /random instead.
func (s *Server) handleRandomLink(w http.ResponseWriter, r *http.Request) {
	today := s.today(r)
	day := game.RandomDay(web.FirstDay, today.AddDate(0, 0, -1), today, nil, newRNG())

	varyByZone(w)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, web.DayURL(day, today), http.StatusSeeOther)
}

func (s *Server) handleCardSearch(w http.ResponseWriter, r *http.Request) {
	n := defaultSearchLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if l, err := strconv.Atoi(v); err == nil && l > 0 {
			n = min(l, maxSearchLimit)
		}
	}

	results := s.pool.Search(r.URL.Query().Get("search"), n)
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// popularDaysLimit is how many days the popular-days list returns.
const popularDaysLimit = 10

// popularDay is one day in the popular-days list. It leaves out the day's
// card, so the list spoils no day a player has not played.
type popularDay struct {
	Date           string  `json:"date"`
	GamesPlayed    int     `json:"games_played"`
	Wins           int     `json:"wins"`
	Losses         int     `json:"losses"`
	TotalGuesses   int     `json:"total_guesses"`
	WinRate        float64 `json:"win_rate"`
	AverageGuesses float64 `json:"average_guesses"`
}

// handlePopularDays lists the most played days, as upstream's API did.
func (s *Server) handlePopularDays(w http.ResponseWriter, r *http.Request) {
	days, err := s.store.PopularDays(r.Context(), popularDaysLimit)
	if err != nil {
		s.log.Error("popular days", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to get popular days")

		return
	}

	out := make([]popularDay, len(days))

	for i, d := range days {
		out[i] = popularDay{
			Date:         d.Date.Format(dateLayout),
			GamesPlayed:  d.GamesPlayed,
			Wins:         d.Wins,
			Losses:       d.Losses,
			TotalGuesses: d.TotalGuesses,
		}

		if d.GamesPlayed > 0 {
			out[i].WinRate = float64(d.Wins) / float64(d.GamesPlayed) * 100
			out[i].AverageGuesses = float64(d.TotalGuesses) / float64(d.GamesPlayed)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"days": out})
}

// varyByZone marks a response that depends on the tz cookie, so no cache
// gives one player's day to another.
func varyByZone(w http.ResponseWriter) { w.Header().Add("Vary", "Cookie") }

func (s *Server) patch(sse *datastar.ServerSentEventGenerator, c templ.Component) {
	if err := sse.PatchElementTempl(c); err != nil {
		s.log.Warn("patch an element", "error", err)
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

func (s *Server) fail(w http.ResponseWriter, what string, err error) {
	s.log.Error(what, "error", err)
	http.Error(w, "Something went wrong. Try again in a moment.", http.StatusInternalServerError)
}

// newRNG returns a generator seeded from crypto/rand.
func newRNG() *rand.Rand {
	var seed [16]byte

	_, _ = cryptorand.Read(seed[:]) // crypto/rand.Read never fails.

	return rand.New(
		rand.NewPCG(binary.LittleEndian.Uint64(seed[:8]), binary.LittleEndian.Uint64(seed[8:])),
	)
}

// writeJSON writes v. API answers are never cached.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
