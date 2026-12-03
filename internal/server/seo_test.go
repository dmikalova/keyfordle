package server_test

import (
	"encoding/xml"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/robots"
)

func TestRobots(t *testing.T) {
	h := newServer(t, newFakeStore())

	rec := get(h, "/robots.txt", "")

	if rec.Code != http.StatusOK {
		t.Errorf("GET /robots.txt = %d, want 200", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}

	body := rec.Body.String()
	if !strings.HasPrefix(body, robots.Public) {
		t.Errorf("body = %q, want the public policy", body)
	}

	if !strings.HasSuffix(body, "\nSitemap: https://keyfordle.keyforge.cards/sitemap.xml\n") {
		t.Errorf("body = %q, want the Sitemap line", body)
	}
}

func TestSitemap(t *testing.T) {
	h := newServer(t, newFakeStore())

	rec := get(h, "/sitemap.xml", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sitemap.xml = %d, want 200", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/xml") {
		t.Errorf("Content-Type = %q, want application/xml", got)
	}

	var set struct {
		XMLName xml.Name `xml:"urlset"`
		URLs    []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}

	if err := xml.Unmarshal(rec.Body.Bytes(), &set); err != nil {
		t.Fatalf("parse the sitemap: %v", err)
	}

	var locs []string

	for _, u := range set.URLs {
		locs = append(locs, u.Loc)

		if u.LastMod != "" {
			t.Errorf("%s has lastmod %q; the site knows no real date", u.Loc, u.LastMod)
		}
	}

	if want := []string{"https://keyfordle.keyforge.cards/"}; !slices.Equal(locs, want) {
		t.Errorf("sitemap URLs = %q, want %q", locs, want)
	}
}

var canonicalRE = regexp.MustCompile(`<link rel="canonical" href="([^"]*)">`)

var ogURLRE = regexp.MustCompile(`<meta property="og:url" content="([^"]*)">`)

func TestCanonical(t *testing.T) {
	h := newServer(t, newFakeStore())

	cases := []struct{ path, want string }{
		{"/", "https://keyfordle.keyforge.cards/"},
		{"/?utm_source=x&fbclid=y", "https://keyfordle.keyforge.cards/"},
		{"/?date=2026-11-20", "https://keyfordle.keyforge.cards/?date=2026-11-20"},
		{
			"/?utm_source=x&date=2026-11-20&theme=dark",
			"https://keyfordle.keyforge.cards/?date=2026-11-20",
		},
		// A date link to today stays on its own URL.
		{"/?date=2026-11-25", "https://keyfordle.keyforge.cards/?date=2026-11-25"},
	}

	for _, c := range cases {
		rec := get(h, c.path, "")
		body := rec.Body.String()

		m := canonicalRE.FindStringSubmatch(body)
		if rec.Code != http.StatusOK || m == nil {
			t.Errorf("GET %s = %d, no canonical link", c.path, rec.Code)

			continue
		}

		if got := strings.ReplaceAll(m[1], "&amp;", "&"); got != c.want {
			t.Errorf("GET %s canonical = %q, want %q", c.path, got, c.want)
		}

		if og := ogURLRE.FindStringSubmatch(body); og == nil || og[1] != m[1] {
			t.Errorf("GET %s og:url = %q, want the canonical %q", c.path, og, m[1])
		}

		if strings.Contains(body, "example.com") {
			t.Errorf("GET %s leaks the request host", c.path)
		}
	}

	if rec := get(h, "/anything", ""); canonicalRE.MatchString(rec.Body.String()) {
		t.Error("the 404 page has a canonical link")
	}
}
