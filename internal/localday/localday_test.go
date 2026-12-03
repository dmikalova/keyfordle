package localday_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-wordle/internal/localday"
)

func request(cookie string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: localday.CookieName, Value: cookie})
	}

	return r
}

func TestZone(t *testing.T) {
	cases := []struct {
		cookie string
		want   string
	}{
		{"", "UTC"},
		{"Pacific/Kiritimati", "Pacific/Kiritimati"},
		{"Pacific/Pago_Pago", "Pacific/Pago_Pago"},
		{"America/Los_Angeles", "America/Los_Angeles"},
		{"America%2FLos_Angeles", "America/Los_Angeles"},
		{"Etc/GMT+5", "Etc/GMT+5"},
		{"Not/A_Zone", "UTC"},
		{"Local", "UTC"},
		{"../../etc/passwd", "UTC"},
		{"%zz", "UTC"},
		{"America/" + strings.Repeat("x", 60), "UTC"},
	}

	for _, c := range cases {
		if got := localday.Zone(request(c.cookie)).String(); got != c.want {
			t.Errorf("Zone(tz=%q) = %s, want %s", c.cookie, got, c.want)
		}
	}
}

func date(t *testing.T, s string) time.Time {
	t.Helper()

	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func TestToday(t *testing.T) {
	// 11:00 UTC on 2026-11-25 is 01:00 on the 26th at UTC+14 and 00:00 on the
	// 25th at UTC-11.
	at := time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)

	cases := []struct {
		zone string
		now  time.Time
		want string
	}{
		{"UTC", at, "2026-11-25"},
		{"Pacific/Kiritimati", at, "2026-11-26"},
		{"Pacific/Pago_Pago", at, "2026-11-25"},
		{"Pacific/Pago_Pago", at.Add(-time.Second), "2026-11-24"},
		{"Pacific/Kiritimati", at.Add(-time.Hour - time.Second), "2026-11-25"},
		{"Pacific/Kiritimati", at.Add(-time.Hour), "2026-11-26"},
	}

	for _, c := range cases {
		loc := localday.Parse(c.zone)
		if got := localday.Today(c.now, loc); !got.Equal(date(t, c.want)) {
			t.Errorf("Today(%s, %s) = %s, want %s", c.now, c.zone, got, c.want)
		}
	}

	// No real zone is ahead of UTC+14, so a made-up zone further ahead is
	// held to the UTC+14 date.
	ahead := time.FixedZone("UTC+15", 15*60*60)
	if got := localday.Today(time.Date(2026, 11, 25, 9, 30, 0, 0, time.UTC), ahead); !got.Equal(
		date(t, "2026-11-25"),
	) {
		t.Errorf("Today at UTC+15 = %s, want the UTC+14 date 2026-11-25", got)
	}
}

// TestLatest pins the UTC+14 boundary: a date starts there at 10:00 UTC the
// day before.
func TestLatest(t *testing.T) {
	before := localday.Latest(time.Date(2026, 11, 25, 9, 59, 59, 0, time.UTC))
	if !before.Equal(date(t, "2026-11-25")) {
		t.Errorf("Latest before 10:00 UTC = %s, want 2026-11-25", before)
	}

	at := localday.Latest(time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))
	if !at.Equal(date(t, "2026-11-26")) {
		t.Errorf("Latest at 10:00 UTC = %s, want 2026-11-26", at)
	}
}
