package web

import (
	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-wordle/internal/game"
)

// Description is the description of the home page.
const Description = "Guess the KeyForge card of the day! A Wordle-style game for KeyForge cards."

// homeTitle is the title of the home page.
const homeTitle = "KeyFordle - Daily Card Guessing Game"

// ogImage is the link preview of the site: the KeyFordle preview of
// keyforge-ui. A page points at the preview of its day (OGDayPath), with the
// same size and type.
var ogImage = func() layout.OG {
	a, _ := kfui.AppByID(kfui.KeyFordle)
	o := a.OG()
	o.Title = homeTitle

	return o
}()

// frame returns the part of the page shell that the game page gives: the
// title, the canonical path, the link preview, the date navigation and the
// stats action.
func frame(v PageView) layout.Page {
	p := layout.Page{
		FullTitle:   homeTitle,
		Description: Description,
		Path:        v.Path,
		OG:          dayOG(v),
		Middle:      layout.DateNavBar(v.Nav()),
		Actions:     []layout.Action{statsAction()},
		Feedback:    templ.Attributes{"data-date": v.ID()},
	}

	// A first visit has no tz cookie, so the server made today's page for UTC.
	// tz.js loads the home page again at once if the local day is another day.
	if v.Home() {
		p.TZDay = v.Today.Format(game.DateLayout)
	}

	// A day page has its own title and description, with the date.
	if !v.Home() {
		long := v.Day.Format("Monday, January 2, 2006")
		p.FullTitle = "KeyFordle for " + v.Label() + " - Daily Card Guessing Game"
		p.Description = "Guess the KeyForge card of " + long +
			" in KeyFordle, a Wordle-style game for KeyForge cards."
		p.OG.Title = "KeyFordle for " + v.Label()
	}

	return p
}

// statsAction opens the player's own results.
func statsAction() layout.Action {
	return layout.Action{
		ID:     "stats-open",
		ItemID: "stats-item",
		Label:  "Your stats",
		Icon:   statsIcon(),
		Attrs: templ.Attributes{
			"data-on:click": "$played = keyfordle.played(); @post('/stats')",
		},
	}
}

// dayOG is the link preview of the page of a day: its number, its date and
// a face-down card, so the preview gives no card away.
func dayOG(v PageView) layout.OG {
	o := ogImage
	o.Image = Origin + OGDayPath(v.Day)
	o.ImageAlt = DayTitle(
		v.Day,
	) + ", " + v.Label() + ": a face-down card with clues for house, power and set"

	return o
}
