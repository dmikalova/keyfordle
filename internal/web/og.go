package web

import (
	"strconv"
	"time"

	"github.com/dmikalova/keyforge-wordle/internal/game"
)

// DayNumber is the number of a day: FirstDay is #1.
func DayNumber(day time.Time) int {
	return int(day.Sub(FirstDay).Hours()/24) + 1
}

// OGDayPath is the path of the link preview of a day: a JPEG with the
// number, the date and a face-down card. The day is in the path, so the
// image of a day never changes.
func OGDayPath(day time.Time) string {
	return "/og/d/" + day.Format(game.DateLayout) + ".jpg"
}

// DayTitle is the large title of the preview of a day, such as
// "KeyFordle #42".
func DayTitle(day time.Time) string {
	return "KeyFordle #" + strconv.Itoa(DayNumber(day))
}
