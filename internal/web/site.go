// Package web renders the pages and serves the embedded static files.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"slices"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/assets"
	"github.com/dmikalova/mklv-ui/layout"
)

//go:embed static
var embedded embed.FS

// Static is the static file tree: CSS, JS, fonts and images.
var Static = func() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return sub
}()

// CreditKFStats is the attribution that the MIT License of KFStats asks for.
var CreditKFStats = layout.Credit{
	Text: "KeyFordle was created by the KFStats contributors " +
		"(github.com/Valnor280/KFStats), MIT License",
	URL: "https://github.com/Valnor280/KFStats",
}

// storage are the localStorage keys of keyfordle.js. The About dialog lists
// them.
var storage = []layout.Entry{
	{Name: "keyfordle_<date>", Purpose: "your guesses of that day"},
	{Name: "keyfordle_completed_<date>", Purpose: "a mark that the day's totals count your game"},
}

// Site is the frame of every page: the header, the dialogs, the themes and
// the static files. kfui.Themes builds the themes. Its test fails on a theme
// below the contrast minimums, so a bad theme cannot get here.
var Site = func() *layout.Site {
	s, err := kfui.NewSite(kfui.Site{
		App:         kfui.KeyFordle,
		Static:      Static,
		Title:       "KeyFordle",
		Description: Description,
		Intro:       aboutText(),
		Credits: []layout.Credit{
			CreditKFStats,
			kfui.CreditMasterVault,
			kfui.CreditDatastar,
		},
		Storage:  storage,
		TZ:       true,
		Feedback: true,
		Help:     layout.Help{Title: "How to play", Content: howToPlay()},
		Random:   true,
		Shortcuts: []layout.Shortcut{
			{Keys: "← →", Text: "Go to the previous or the next day"},
		},
		Fonts:  []layout.Font{{Name: "font/TeutonFett-Regular.woff", Type: "font/woff"}},
		Styles: []string{"css/app.css"},
		// keyfordle.js sets the status hook of the calendar, so it comes
		// first.
		Scripts:  []string{"js/keyfordle.js", assets.Calendar},
		Datastar: true,
	})
	if err != nil {
		panic(err)
	}

	return s
}()

// WithFeedback returns a copy of Site with the feedback form on or off.
func WithFeedback(on bool) *layout.Site {
	s := *Site
	s.Feedback = on

	if !on {
		s.About.Privacy.Server = slices.DeleteFunc(
			slices.Clone(s.About.Privacy.Server),
			func(l string) bool { return l == kfui.ServerFeedback },
		)
	}

	return &s
}

// Asset returns the versioned URL of a static file.
func Asset(name string) string { return Site.Files.Asset(name) }

// StaticHandler serves the static files under /static/, with the mklv-ui
// assets and the themes.
func StaticHandler() http.Handler { return Site.Files.Handler() }

// FaviconHandler serves the favicon of the default theme at /favicon.svg.
func FaviconHandler() http.Handler { return Site.Files.File(Site.Theme.DefaultFavicon()) }

// OGHandler serves the link preview image of keyforge-ui at the old URL
// /og.jpg.
func OGHandler() http.Handler {
	a, _ := kfui.AppByID(kfui.KeyFordle)

	return Site.Files.File(a.PreviewFile())
}

// NotFoundHandler serves the 404 page in the page shell.
func NotFoundHandler(feedback bool) http.Handler {
	return layout.NotFoundHandler(WithFeedback(feedback))
}
