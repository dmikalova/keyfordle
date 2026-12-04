package web

import (
	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/layout"
)

// Description is the description of the home page.
const Description = "Guess the KeyForge card of the day! A Wordle-style game for KeyForge cards."

// homeTitle is the title of the home page.
const homeTitle = "KeyFordle - Daily Card Guessing Game"

// ogAlt describes the link preview image.
const ogAlt = "KeyFordle: guess the KeyForge card of the day, with letter tiles and " +
	"four KeyForge cards"

// frame returns the part of the page shell that the game page gives: the
// title, the canonical path, the link preview, the date navigation and the
// stats action.
func frame(v PageView) layout.Page {
	p := layout.Page{
		FullTitle:   homeTitle,
		Description: Description,
		Path:        v.Path,
		OG: layout.OG{
			Title:    homeTitle,
			Image:    Origin + "/og.jpg",
			ImageAlt: ogAlt,
		},
		Middle:   layout.DateNavBar(v.Nav()),
		Actions:  []layout.Action{statsAction()},
		Feedback: templ.Attributes{"data-date": v.ID()},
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
