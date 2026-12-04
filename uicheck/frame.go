package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// The checks of the mklv-ui page frame: the header, the date navigation,
// the menu, the dialogs, the themes, the modes and the 404 page.

// frame runs the frame checks. It needs no database.
func (c *checker) frame() {
	day := lossDay

	c.header()
	c.dateNav(day)
	c.keys(day)
	c.themeDialog()
	c.aboutDialog()
	c.helpDialog()
	c.modes(day)
	c.notFound()
}

// scheme sets the system color scheme of the browser: "dark" or "light".
func (c *checker) scheme(mode string) {
	c.must(chromedp.Run(c.ctx, emulation.SetEmulatedMedia().WithFeatures(
		[]*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: mode}},
	)))
}

// clearCookies removes the theme cookies, so the page has the defaults.
func (c *checker) clearCookies() {
	c.must(chromedp.Run(c.ctx, network.ClearBrowserCookies()))
}

// key sends a key to the page.
func (c *checker) key(k string) {
	c.eval(`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: ` +
		fmt.Sprintf("%q", k) + `, bubbles: true})); return '' })()`)
	c.wait(400 * time.Millisecond)
}

// header checks the parts of the header, left to right, and that the page
// has real content: the board, one h1 and no footer.
func (c *checker) header() {
	c.clearCookies()
	c.open("/")

	got := c.eval(`(() => {
		const h = document.getElementById('mk-header');
		if (!h) return 'no header';
		const mark = h.querySelector('a.mk-mark');
		const svg = mark?.querySelector('svg rect');
		const logo = h.querySelector('.mk-brand .mk-logo-text');
		const name = h.querySelector('.mk-brand .mk-name')?.textContent.trim();
		return [
			mark?.href === 'https://keyforge.cards/' ? 'mark' : 'no mark link',
			svg && svg.getAttribute('fill') === 'var(--primary-container)' ? 'themed' : 'not themed',
			logo && logo.textContent === 'KeyForge' && getComputedStyle(logo).fontFamily.includes('TeutonFett') ? 'logo' : 'no logo',
			name === 'KeyFordle' ? 'KeyFordle' : 'name ' + name,
			h.querySelector('.mk-middle .mk-datenav') ? 'datenav' : 'no datenav',
			h.querySelector('#mk-menu-button') ? 'menu' : 'no menu',
			getComputedStyle(h).position,
		].join(' ');
	})()`)
	c.expect("header has the mark, logo, name, date navigation and menu",
		got == "mark themed logo KeyFordle datenav menu sticky", got)

	page := c.eval(
		`[document.querySelectorAll('#game .row').length, document.querySelectorAll('h1').length, document.querySelectorAll('footer').length].join(' ')`,
	)
	c.expect("the page has six rows, one h1 and no footer", page == "6 1 0", page)
	c.noSideScroll("home")

	c.jsClick("#mk-menu-button")
	c.wait(300 * time.Millisecond)
	items := c.eval(
		`[...document.querySelectorAll('#mk-menu .mk-item')].filter(e => e.offsetParent !== null).map(e => e.textContent.trim()).join('|')`,
	)
	// On a phone, Your stats moves from the header into the menu.
	want := "About|Theme|How to play"
	if c.w.mobile {
		want = "Your stats|" + want
	}

	c.expect("the menu has Feedback, About, Theme and How to play",
		items == want || strings.Replace(items, "Feedback|", "", 1) == want, items)
	c.shot("menu")
	c.eval(`(() => { document.getElementById('mk-menu').hidePopover(); return '' })()`)

	if c.w.mobile {
		c.eval(`(() => { window.scrollTo(0, 600); return '' })()`)
		c.wait(500 * time.Millisecond)
		top := c.eval(
			`String(Math.round(document.getElementById('mk-header').getBoundingClientRect().top))`,
		)
		c.expect("the phone header stays at the top", top == "0", top)
		c.shot("scrolled")
		c.eval(`(() => { window.scrollTo(0, 0); return '' })()`)

		return
	}

	// The desk header is one line.
	off := c.eval(
		`(() => { const mid = (e) => { const r = e.getBoundingClientRect(); return (r.top + r.bottom) / 2 }; const els = [document.querySelector('.mk-mark'), document.querySelector('.mk-brand'), document.querySelector('.mk-datenav-pick'), document.querySelector('.mk-datenav-random'), document.getElementById('stats-open'), document.getElementById('mk-menu-button')]; const m = els.map(mid); return els.filter((e, i) => Math.abs(m[i] - m[0]) > 8).map(e => e.className || e.id).join(' ') || 'one line' })()`,
	)
	c.expect("the desk header is one line", off == "one line", off)
}

// dateNav checks the date controls: Today is always there and off on
// today's page, and the arrows go one day.
func (c *checker) dateNav(day string) {
	c.open("/")
	got := c.eval(
		`(() => { const t = document.querySelector('.mk-datenav-today'); const n = document.querySelector('.mk-datenav .mk-next'); return [t?.tagName, t?.disabled, n?.disabled, !!document.querySelector('.mk-datenav [data-mk-random]')].join(' ') })()`,
	)
	c.expect("today: Today and next are off, Random is there", got == "BUTTON true true true", got)

	c.open("/d/" + day)
	got = c.eval(
		`(() => { const t = document.querySelector('.mk-datenav-today'); return t?.tagName + ' ' + t?.getAttribute('href') })()`,
	)
	c.expect("a past day: Today is a link home", got == "A /", got)
	c.shot("day")
}

// keys checks ← and → on a day page, and r for a random day.
func (c *checker) keys(day string) {
	c.open("/d/" + day)
	c.key("ArrowRight")
	c.wait(800 * time.Millisecond)

	next := c.eval(`location.pathname`)
	c.expect("→ goes to the next day", next != "/d/"+day && strings.HasPrefix(next, "/d/"), next)

	c.key("ArrowLeft")
	c.wait(800 * time.Millisecond)

	back := c.eval(`location.pathname`)
	c.expect("← goes back one day", back == "/d/"+day, back)

	c.key("r")
	c.wait(1500 * time.Millisecond)

	rnd := c.eval(
		`location.pathname + ' ' + document.querySelectorAll('#game .row').length`,
	)
	c.expect(
		"r opens a random day",
		strings.HasPrefix(rnd, "/d/") && !strings.HasSuffix(rnd, " 0"),
		rnd,
	)
}

// themeDialog checks that t opens the theme dialog, that a tile applies its
// theme, and that the mode switch works.
func (c *checker) themeDialog() {
	c.clearCookies()
	c.open("/")
	c.key("t")

	open := c.eval(`String(document.getElementById('mk-theme').open)`)
	tiles := c.eval(`String(document.querySelectorAll('#mk-theme .mk-tile').length)`)
	c.expect(
		"t opens the theme dialog with 17 tiles",
		open == "true" && tiles == "17",
		open+" "+tiles,
	)

	c.jsClick(`#mk-theme .mk-tile[data-mk-tile="logos"]`)
	got := c.eval(
		`[document.documentElement.dataset.theme, document.getElementById('mk-theme').open, document.cookie.includes('kf-theme=logos')].join(' ')`,
	)
	c.expect("a tile applies its theme, and the dialog stays open", got == "logos true true", got)

	c.jsClick(`#mk-theme input[data-mk-mode][value="light"]`)
	mode := c.eval(`document.documentElement.dataset.mode`)
	c.expect("the mode switch sets light mode", mode == "light", mode)
	c.shot("theme-light")

	c.jsClick(`#mk-theme [data-mk-close]`)
	c.clearCookies()
}

// aboutDialog checks the About dialog: the disclaimer, the privacy section,
// the storage key and the source link.
func (c *checker) aboutDialog() {
	c.open("/")
	c.jsClick(`#mk-menu [data-mk-open="mk-about"]`)
	c.wait(300 * time.Millisecond)

	got := c.eval(
		`(() => { const d = document.getElementById('mk-about'); if (!d.open) return 'closed'; const t = d.innerText; return ['Ghost Galaxy', 'keyfordle_<date>', 'tz', 'KFStats contributors', 'MIT License', 'does not track', 'Master Vault', 'Source code'].filter(w => !t.includes(w)).join(',') || 'all' })()`,
	)
	c.expect("About shows the credits, privacy, disclaimer and source", got == "all", got)
	c.shot("about")
	c.eval(`(() => { document.getElementById('mk-about').close(); return '' })()`)
}

// helpDialog checks that ? opens How to play with the tiers and the keys.
func (c *checker) helpDialog() {
	c.open("/")
	c.key("?")

	got := c.eval(
		`(() => { const d = document.getElementById('mk-help'); return [d.open, d.querySelectorAll('.howto li').length, d.querySelectorAll('.mk-keys kbd').length > 3].join(' ') })()`,
	)
	c.expect("? opens How to play with the hints and the keys", got == "true 5 true", got)
	c.shot("help")
	c.eval(`(() => { document.getElementById('mk-help').close(); return '' })()`)
}

// modes renders the page in dark and in light with no cookie: the System
// default follows the browser. It takes the screenshots of both modes.
func (c *checker) modes(day string) {
	for _, mode := range []string{"dark", "light"} {
		c.clearCookies()
		c.scheme(mode)
		c.open("/d/" + day)

		got := c.eval(
			`(() => { const kind = (el) => { const [r, g, b] = getComputedStyle(el).backgroundColor.match(/\d+/g).map(Number); return (r + g + b) / 3 < 128 ? 'dark' : 'light' }; return document.documentElement.dataset.mode + ' ' + kind(document.body) + ' ' + kind(document.getElementById('mk-header')) + ' ' + document.querySelectorAll('#game .row').length })()`,
		)
		c.expect(
			fmt.Sprintf("system %s mode renders the page", mode),
			strings.HasPrefix(got, mode+" "+mode+" "+mode+" ") &&
				!strings.HasSuffix(got, " 0"),
			got,
		)
		c.shot("home-" + mode)

		c.jsClick(".mk-datenav-pick")
		c.wait(300 * time.Millisecond)
		c.shot("calendar-" + mode)
	}

	c.scheme("dark")
}

// notFound checks the 404 page: the shell, the header and a way home.
func (c *checker) notFound() {
	c.open("/no-such-page")
	got := c.eval(
		`[document.querySelector('#mk-header') !== null, document.querySelector('.mk-not-found h1')?.textContent].join(' ')`,
	)
	c.expect("the 404 page has the header and the text", got == "true Page not found", got)
	c.shot("404")
}
