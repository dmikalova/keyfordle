package server

import (
	"context"
	"io/fs"
	"net/http"
	"strings"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-wordle/internal/web"
)

const (
	// ogCacheSize is how many day previews the server keeps. One is about
	// 50 KB.
	ogCacheSize = 64
	// ogTimeout bounds one render, the image fetch included.
	ogTimeout = 15 * time.Second
	// cacheImmutable is the header of a day preview: the day is in its path.
	cacheImmutable = "public, max-age=31536000, immutable"
	// cacheShort is the header of the fallback, so a crawler tries again.
	cacheShort = "public, max-age=300"
)

// dayPreviews draws the link preview of each day and keeps it.
type dayPreviews struct {
	images kfpreview.Images
	cache  *preview.Cache
}

func newDayPreviews(images kfpreview.Images) *dayPreviews {
	if images == nil {
		images = kfpreview.BucketImages(&http.Client{Timeout: ogTimeout})
	}

	return &dayPreviews{
		images: kfpreview.CachedImages(images),
		cache:  preview.NewCache(ogCacheSize),
	}
}

// draw returns the JPEG of a day: the KeyFordle look of keyforge-ui with
// the number and the date of the day.
func (d *dayPreviews) draw(ctx context.Context, day time.Time) ([]byte, bool, error) {
	return d.cache.Get(day.Format(dateLayout), func() ([]byte, bool, error) {
		app, _ := kfui.AppByID(kfui.KeyFordle)
		look := kfpreview.Looks[kfui.KeyFordle]
		look.Title = web.DayTitle(day)
		look.Subtitle = day.Format("Jan 2, 2006") + ". Guess the KeyForge card of the day."

		spec, err := kfpreview.Spec(ctx, app, look, d.images)
		if err != nil {
			return nil, false, err
		}

		img, err := preview.Render(spec, preview.OG)
		if err != nil {
			return nil, false, err
		}

		b, err := preview.JPEG(img, kfui.PreviewLimit)

		return b, err == nil, err
	})
}

// handleOGDay serves the link preview of a day: /og/d/YYYY-MM-DD.jpg. A
// later day is refused, as its page is. If the image cannot be drawn, the
// site preview goes out with a short cache. A preview never answers 500.
func (s *Server) handleOGDay(w http.ResponseWriter, r *http.Request) {
	date, ok := strings.CutSuffix(r.PathValue("file"), ".jpg")
	if !ok {
		http.NotFound(w, r)

		return
	}

	day, err := s.dayOf(r, date)
	if err != nil || date == "" {
		http.NotFound(w, r)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ogTimeout)
	defer cancel()

	b, _, err := s.og.draw(ctx, day)
	if err != nil {
		s.log.Warn("draw a day preview", "error", err, "day", date)

		b, err = fs.ReadFile(kfui.Previews(), "previews/"+kfui.KeyFordle+".jpg")
		if err != nil {
			http.Error(w, "no image", http.StatusServiceUnavailable)

			return
		}

		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", cacheShort)
		_, _ = w.Write(b)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", cacheImmutable)
	_, _ = w.Write(b)
}
