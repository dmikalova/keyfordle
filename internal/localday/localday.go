// Package localday finds a player's date from the tz cookie.
//
// The page script writes the browser's IANA time zone name, such as
// "America/Los_Angeles", to the tz cookie on Domain=keyforge.cards, so one
// cookie serves every keyforge.cards site. The server reads it to decide which
// date is today for that player. A missing, long or unknown name means UTC.
package localday

import (
	"net/http"
	"net/url"
	"sync"
	"time"
)

// CookieName is the cookie that holds the player's IANA time zone name.
const CookieName = "tz"

// maxNameLen bounds the zone name. The longest IANA name is about 30
// characters.
const maxNameLen = 64

// firstZone is UTC+14, the zone where each date starts first.
var firstZone = time.FixedZone("UTC+14", 14*60*60)

// zones caches the loaded zones by name. It holds only valid names, so its
// size is bounded by the time zone database.
var zones sync.Map

// Zone returns the zone that r's tz cookie names, or UTC.
func Zone(r *http.Request) *time.Location {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return time.UTC
	}

	return Parse(c.Value)
}

// Parse returns the zone that name names, or UTC when name is empty, longer
// than 64 characters or not in the time zone database. A percent-encoded name
// is decoded first.
func Parse(name string) *time.Location {
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}

	if name == "" || len(name) > maxNameLen || name == "Local" {
		return time.UTC
	}

	if loc, ok := zones.Load(name); ok {
		if l, ok := loc.(*time.Location); ok {
			return l
		}
	}

	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	zones.Store(name, loc)

	return loc
}

// Today returns the date in loc at now, as 00:00 UTC on that date. It is never
// after Latest(now).
func Today(now time.Time, loc *time.Location) time.Time {
	today, latest := dateOf(now.In(loc)), Latest(now)
	if today.After(latest) {
		return latest
	}

	return today
}

// Latest returns the latest date that has started somewhere on Earth: the
// date at UTC+14 at now, as 00:00 UTC on that date. A later date is in the
// future for every player.
func Latest(now time.Time) time.Time { return dateOf(now.In(firstZone)) }

// dateOf returns t's calendar date as 00:00 UTC on that date.
func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()

	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
