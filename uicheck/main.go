// Command uicheck plays KeyFordle in headless Chrome at a desk width and a
// phone width. It checks what the Go tests do not reach: the page is not
// blank, a won game and a lost game play to the end, the day's card stays out
// of the page until the game ends, a reload restores the game, the stats and
// the calendar open, the tz cookie picks the local day, and the phone layout
// has no horizontal scroll. Run it with `mage ui:check`.
//
// It reads the day's card from the database, because the page never has it
// before the game ends. Without -db it checks a deployed site and makes only
// one guess, so it adds no finished game to the totals.
// It is its own module, so the site's module does not depend on chromedp.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/jackc/pgx/v5"
)

// misses are cards that the checks guess wrong. The check skips the day's
// card.
var misses = []string{
	"Ancient Bear", "Bear Flute", "Ether Spider", "Troll", "Krump", "Punch",
	"Anger", "Dextre", "Lava Ball", "Fogbank",
}

// lossDay is the past day that the loss check plays.
const lossDay = "2019-06-01"

func main() {
	base := flag.String("base", "http://localhost:8080", "the URL of the site")
	out := flag.String("out", "tmp/ui", "the directory for the screenshots")
	db := flag.String(
		"db", "", "the database URL, to read the day's card; without it, check a deployed site",
	)
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}

	failed := false

	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 390, 844, true}, {"small", 360, 780, true}} {
		if !run(*base, *out, *db, w) {
			failed = true
		}
	}

	if failed {
		fmt.Println("FAILED")
		os.Exit(1)
	}

	fmt.Println("ALL UI CHECKS PASS")
}

// width is one screen size.
type width struct {
	name   string
	w, h   int64
	mobile bool
}

// checker runs the checks at one width.
type checker struct {
	ctx    context.Context
	base   string
	out    string
	db     string
	w      width
	failed bool
}

func run(base, out, db string, w width) bool {
	actx, cancel := chromedp.NewExecAllocator(
		context.Background(),
		chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancel()

	ctx, cancel := chromedp.NewContext(actx)
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	c := &checker{ctx: ctx, base: base, out: out, db: db, w: w}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if e.Type == "error" {
				for _, a := range e.Args {
					c.fail("console error", string(a.Value)+" "+a.Description)
				}
			}
		case *runtime.EventExceptionThrown:
			c.fail("exception", e.ExceptionDetails.Text+" "+exception(e.ExceptionDetails))
		}
	})

	c.must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(w.w, w.h, 2, w.mobile)))

	c.localToday()
	c.frame()

	if db == "" {
		c.live()

		return !c.failed
	}

	c.win()
	c.lose()
	c.stats()
	c.calendar()
	c.random()

	return !c.failed
}

func exception(d *runtime.ExceptionDetails) string {
	if d.Exception == nil {
		return ""
	}

	return d.Exception.Description
}

func (c *checker) fail(label, got string) {
	c.failed = true
	fmt.Printf("FAIL %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) expect(label string, ok bool, got string) {
	if !ok {
		c.fail(label, got)

		return
	}

	fmt.Printf("PASS %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) must(err error) {
	if err != nil {
		fmt.Printf("ERROR %s: %v\n", c.w.name, err)
		os.Exit(1)
	}
}

func (c *checker) wait(d time.Duration) { c.must(chromedp.Run(c.ctx, chromedp.Sleep(d))) }

func (c *checker) eval(js string) string {
	var s string
	c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &s)))

	return s
}

func (c *checker) open(path string) {
	c.must(chromedp.Run(c.ctx, chromedp.Navigate(c.base+path), chromedp.WaitReady("body")))
	c.wait(900 * time.Millisecond)
}

func (c *checker) shot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond), chromedp.FullScreenshot(&b, 80)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".jpg"), b, 0o600))
}

// jsClick clicks the first element that matches the selector.
func (c *checker) jsClick(sel string) bool {
	ok := c.eval(`(() => { const e = document.querySelector(` + strconv.Quote(sel) +
		`); if (!e) return 'missing'; e.click(); return 'ok' })()`)
	if ok != "ok" {
		c.fail("click "+sel, ok)

		return false
	}

	return true
}

func (c *checker) count(sel string) int {
	n, _ := strconv.Atoi(
		c.eval(`String(document.querySelectorAll(` + strconv.Quote(sel) + `).length)`),
	)

	return n
}

func (c *checker) text(sel string) string {
	return c.eval(`document.querySelector(` + strconv.Quote(sel) + `)?.innerText ?? ''`)
}

// noSideScroll checks that the page is no wider than the screen.
func (c *checker) noSideScroll(label string) {
	got := c.eval(`document.documentElement.scrollWidth + ' <= ' + window.innerWidth`)
	parts := strings.Split(got, " <= ")
	a, _ := strconv.Atoi(parts[0])
	b, _ := strconv.Atoi(parts[len(parts)-1])
	c.expect(label+": no horizontal scroll", a <= b, got)

	// The body hides what goes past the edge, so check the cells too.
	cut := c.eval(`[...document.querySelectorAll('.cell, .letter, .share-grid')]
		.filter(e => { const r = e.getBoundingClientRect(); return r.left < 0 || r.right > window.innerWidth })
		.map(e => e.className + ' ' + e.innerText.replace(/\s+/g, ' ')).join('; ')`)
	c.expect(label+": every cell is on the screen", cut == "", cut)
}

// shareGrid checks the squares of the finished game: one line per guess,
// and the same squares as the share text.
func (c *checker) shareGrid(label string, guesses int) {
	grid := c.eval(`document.querySelector('.share-grid')?.textContent ?? ''`)
	share := c.eval(`document.querySelector('.share')?.dataset.share ?? ''`)
	lines := strings.Split(grid, "\n")
	c.expect(
		label+": the share grid",
		grid != "" && len(lines) == guesses && strings.Contains(share, "\n\n"+grid+"\n\n"),
		grid,
	)
}

// guess types a card name, picks it from the results and submits it. With
// keys, it picks and submits with Enter, as a keyboard player does.
func (c *checker) guess(name string, keys bool) {
	before := c.count(".row:not(.empty)")
	c.eval(`(() => { document.getElementById("search").value = ""; return "" })()`)

	c.must(chromedp.Run(c.ctx,
		chromedp.Focus("#search", chromedp.ByQuery),
		chromedp.SendKeys("#search", name, chromedp.ByQuery),
	))
	c.waitFor(
		`[...document.querySelectorAll('#results .result-name')].some(e => e.textContent === ` +
			strconv.Quote(name) + `)`,
	)

	if keys {
		// The results come in name order, best match first. Move to the card
		// with the arrow keys, then Enter picks it and Enter submits it.
		at := c.eval(
			`String([...document.querySelectorAll('#results .result-name')].findIndex(e => e.textContent === ` +
				strconv.Quote(
					name,
				) + `))`,
		)
		c.eval(`(() => { const i = document.getElementById('search'); for (let k = 0; k < ` + at +
			`; k++) i.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowDown', bubbles: true})); return '' })()`)
		c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#search", "\r", chromedp.ByQuery)))
		c.wait(200 * time.Millisecond)
		c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#search", "\r", chromedp.ByQuery)))
	} else {
		c.eval(
			`(() => { [...document.querySelectorAll('#results .result')].find(b => b.querySelector('.result-name').textContent === ` +
				strconv.Quote(
					name,
				) + `)?.click(); return '' })()`,
		)
		c.waitFor(`!document.getElementById('submit').disabled`)
		c.jsClick("#submit")
	}

	c.waitFor(`document.querySelectorAll('.row:not(.empty)').length > ` + strconv.Itoa(before))
}

// waitFor waits up to 5 seconds for a JavaScript condition.
func (c *checker) waitFor(cond string) bool {
	for range 50 {
		if c.eval(`String(Boolean(`+cond+`))`) == "true" {
			return true
		}

		c.wait(100 * time.Millisecond)
	}

	c.fail("wait for", cond)

	return false
}

// answer reads a day's card from the database.
func (c *checker) answer(day string) string {
	conn, err := pgx.Connect(c.ctx, c.db)
	c.must(err)

	defer func() { _ = conn.Close(c.ctx) }()

	var name string
	c.must(conn.QueryRow(c.ctx,
		`SELECT card_name FROM keyforge_wordle.days WHERE date = $1`, day).Scan(&name))

	return name
}

// spoils reports whether the page holds the day's card.
func (c *checker) spoils(name string) bool {
	return c.eval(
		`String(document.documentElement.outerHTML.includes(`+strconv.Quote(name)+`))`,
	) == "true"
}

// clear forgets every saved game in this browser.
func (c *checker) clear() { c.eval(`(() => { localStorage.clear(); return '' })()`) }

// wrong returns n misses that are not the day's card.
func wrong(answer string, n int) []string {
	out := slices.DeleteFunc(slices.Clone(misses), func(s string) bool { return s == answer })

	return out[:n]
}

// win plays today's game: two misses, then the day's card.
func (c *checker) win() {
	c.open("/")
	c.clear()
	c.open("/")

	day := c.eval(`document.getElementById('play').dataset.today`)
	answer := c.answer(day)

	c.expect("the page holds no answer", !c.spoils(answer), answer)

	for i, name := range wrong(answer, 2) {
		c.guess(name, i == 1)
	}

	c.expect("the misses hold no answer", !c.spoils(answer), answer)
	c.expect(
		"two rows",
		c.count(".row:not(.empty)") == 2,
		strconv.Itoa(c.count(".row:not(.empty)")),
	)
	c.expect("hint cells", c.count(".cell.hit, .cell.close, .cell.miss") == 14,
		strconv.Itoa(c.count(".cell.hit, .cell.close, .cell.miss")))

	c.guess(answer, false)

	c.waitFor(`document.querySelector('.result-box.won') !== null`)
	c.expect(
		"the win",
		strings.Contains(c.text(".result-box"), "Congratulations"),
		c.text(".result-title"),
	)
	c.expect(
		"the answer shows",
		strings.Contains(c.text(".result-box"), answer),
		c.text(".result-box strong"),
	)
	c.expect("tries", c.text(".tries") == "Guessed in 3/6 tries", c.text(".tries"))

	share := c.eval(`document.querySelector('.share').dataset.share`)
	c.expect(
		"share text",
		strings.HasPrefix(share, "KeyFordle ") && strings.Contains(share, "3/6 guesses"),
		share,
	)
	c.expect(
		"the day's totals show",
		c.eval(`String(document.getElementById('day-stats').hidden)`) == "false",
		c.text("#day-stats"),
	)
	c.expect(
		"the search is off",
		c.eval(`String(document.getElementById('search').disabled)`) == "true",
		"",
	)

	saved := c.eval(`localStorage.getItem('keyfordle_` + day + `') || ''`)
	c.expect("the saved game", strings.Contains(saved, `"gameWon":true`) &&
		strings.Contains(saved, `"targetCard":{`), saved[:min(len(saved), 120)])
	c.expect(
		"the count mark",
		c.eval(`localStorage.getItem('keyfordle_completed_`+day+`') || ''`) == "true",
		"",
	)

	c.shareGrid("won game", 3)
	c.noSideScroll("won game")
	c.shot("won")

	c.open("/")
	c.waitFor(`document.querySelector('.result-box.won') !== null`)
	c.expect("a reload restores the game", c.count(".row:not(.empty)") == 3,
		strconv.Itoa(c.count(".row:not(.empty)")))
	c.shareGrid("reloaded game", 3)

	c.jsClick(".thumb")
	c.waitFor(`document.querySelector('.mk-peek-dialog[open]') !== null`)
	c.expect(
		"the card view of a guess",
		c.eval(
			`document.querySelector('.mk-peek-dialog[open] .mk-card-image img')?.src ?? ''`,
		) != "",
		"",
	)
	c.jsClick(".mk-peek-dialog[open] [data-mk-close]")
}

// lose plays a past day: six misses, Continue, one more miss, then Show
// answer.
func (c *checker) lose() {
	c.open("/d/" + lossDay)
	c.eval(
		`(() => { localStorage.removeItem('keyfordle_` + lossDay + `'); localStorage.removeItem('keyfordle_completed_` + lossDay + `'); return '' })()`,
	)
	c.open("/d/" + lossDay)

	answer := c.answer(lossDay)
	names := wrong(answer, 7)

	for _, name := range names[:6] {
		c.guess(name, false)
	}

	c.waitFor(`document.querySelector('.out') !== null`)
	c.expect(
		"out of guesses",
		strings.Contains(c.text(".out"), "Out of guesses after 6 tries."),
		c.text(".out"),
	)
	c.expect("six misses hold no answer", !c.spoils(answer), answer)

	c.jsClick(".out button.primary")
	c.waitFor(`document.querySelectorAll('.row').length === 7`)
	c.expect("Continue adds a row", c.count(".row") == 7, strconv.Itoa(c.count(".row")))

	c.guess(names[6], false)
	c.expect("still guessing", strings.Contains(c.text(".out"), "Still guessing."), c.text(".out"))

	c.eval(
		`(() => { [...document.querySelectorAll('.out button')].find(b => b.textContent.includes('Show answer'))?.click(); return '' })()`,
	)
	c.waitFor(`document.querySelector('.result-box.lost') !== null`)
	c.expect(
		"the loss",
		strings.Contains(c.text(".result-box"), "Better luck tomorrow!"),
		c.text(".result-title"),
	)
	c.expect(
		"the shown answer",
		strings.Contains(c.text(".result-box"), answer),
		c.text(".result-box strong"),
	)
	c.expect("used", c.text(".tries") == "You used 7 guesses", c.text(".tries"))

	// The answer opens its card view after the game ends.
	c.jsClick(".answer-card")
	c.waitFor(`document.querySelector('.mk-peek-dialog[open]') !== null`)
	title := c.text(".mk-peek-dialog[open] .mk-card-title")
	c.expect("the card view of the answer", title == answer, title)
	c.shot("answer-card")
	c.jsClick(".mk-peek-dialog[open] [data-mk-close]")
	c.shareGrid("lost game", 7)
	c.noSideScroll("lost game")
	c.shot("lost")

	c.open("/d/" + lossDay)
	c.waitFor(`document.querySelector('.result-box.lost') !== null`)
	c.shareGrid("reloaded past day", 7)
}

// stats opens Your stats after the two games.
func (c *checker) stats() {
	c.jsClick("#stats-open")
	c.waitFor(`document.getElementById('mystats').open`)

	got := c.text(".my-numbers")
	c.expect("your stats", strings.HasPrefix(c.text(".my-numbers dd"), "2"), got)
	c.shot("stats")
	c.jsClick("#mystats [data-mk-close]")
}

// calendar opens the day picker and checks the played days' colors.
func (c *checker) calendar() {
	c.open("/d/" + lossDay)
	c.jsClick(".mk-datenav-pick")
	c.wait(300 * time.Millisecond)
	c.expect(
		"the calendar opens",
		c.eval(
			`String(document.getElementById('mk-calendar-pop').matches(':popover-open'))`,
		) == "true",
		"",
	)
	c.expect(
		"the lost day is marked",
		c.count(`.mk-day[data-status="lost"]`) >= 1,
		strconv.Itoa(c.count(`.mk-day[data-status="lost"]`)),
	)
	c.expect("the calendar has the legend", c.count(".mk-cal-legend .mk-swatch") == 3,
		strconv.Itoa(c.count(".mk-cal-legend .mk-swatch")))

	// The month buttons load the month before, with the status colors.
	c.jsClick(`#mk-calendar [data-mk-cal-month]`)
	c.waitFor(`document.querySelector('.mk-cal-title').textContent === 'May 2019'`)
	c.noSideScroll("calendar")
	c.shot("calendar")

	// ← goes to the day before, and → comes back.
	c.eval(`(() => { document.getElementById('mk-calendar-pop').hidePopover(); return '' })()`)
	c.eval(
		`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowLeft', bubbles: true})); return '' })()`,
	)
	c.wait(1500 * time.Millisecond)
	got := c.eval(`location.pathname`)
	c.expect("← goes to the day before", got == "/d/2019-05-31", got)
}

// live checks a deployed site with one guess, which ends no game.
func (c *checker) live() {
	c.open("/")
	c.clear()
	c.open("/")

	c.expect("six empty rows", c.count(".row.empty") == 6, strconv.Itoa(c.count(".row.empty")))
	c.noSideScroll("/")
	c.shot("live")

	c.guess(misses[0], false)
	c.expect("a guess round-trips", c.count(".row:not(.empty)") == 1 || c.count(".result-box") == 1,
		strconv.Itoa(c.count(".row:not(.empty)")))
	c.shot("live-guess")
	c.clear()

	c.open("/d/" + lossDay)
	c.expect(
		"a past day",
		strings.Contains(c.text(".day-line"), "(a past day)"),
		c.text(".day-line"),
	)

	c.random()
}

// random clicks Random in the date navigation: it goes to a past day.
func (c *checker) random() {
	c.open("/")
	c.jsClick("[data-mk-random]")
	c.wait(2 * time.Second)

	u := c.eval(`location.pathname`)
	c.expect("random day URL", strings.HasPrefix(u, "/d/"), u)
	c.expect("the random day has a board", c.count(".row") >= 6, strconv.Itoa(c.count(".row")))
}

// localToday checks that the tz cookie picks the day.
func (c *checker) localToday() {
	// The two zones are 25 hours apart, so at any time at least one of them
	// is on another day than UTC, and the check cannot pass by chance.
	days := map[string]string{}

	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		c.must(chromedp.Run(c.ctx, emulation.SetTimezoneOverride(zone)))

		c.open("/")
		c.wait(1500 * time.Millisecond)

		got := c.eval(`(document.cookie.match(/(?:^|; )tz=([^;]*)/) || [])[1] || ''`)
		c.expect("the tz cookie "+zone, got == zone, got)

		local := c.eval(`new Date().toLocaleDateString('en-CA')`)
		served := c.eval(`document.getElementById('play')?.dataset.today ?? ''`)
		c.expect("/ shows the local day in "+zone, served == local, served+" vs "+local)

		days[zone] = served
	}

	c.expect(
		"the two zones are on two days",
		days["Pacific/Kiritimati"] != days["Pacific/Pago_Pago"],
		fmt.Sprint(days),
	)

	c.must(chromedp.Run(c.ctx, emulation.SetTimezoneOverride("")))
}
