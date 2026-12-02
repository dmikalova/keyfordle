package feedback

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandlerPostsToDiscord(t *testing.T) {
	var got map[string]any

	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discord.Close()

	h := New(discord.URL, nil)
	body := `{"message":"Hi @everyone\nline two",` +
		`"page":"https://keyfordle.keyforge.cards/?date=2024-02-03","date":"2024-02-03"}`
	req := httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}

	content, _ := got["content"].(string)
	for _, want := range []string{
		"**keyfordle.keyforge.cards feedback**",
		"> Hi @everyone\n> line two",
		"Page: <https://keyfordle.keyforge.cards/?date=2024-02-03>",
		"Day: 2024-02-03",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("content = %q, want %q in it", content, want)
		}
	}

	if m, _ := got["allowed_mentions"].(map[string]any); m == nil {
		t.Errorf("no allowed_mentions: %v", got)
	}
}

func TestHandlerDropsForeignPagesAndBadDays(t *testing.T) {
	var got map[string]any

	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discord.Close()

	h := New(discord.URL, nil)
	h.now = func() time.Time { return time.Date(2026, 11, 30, 23, 0, 0, 0, time.FixedZone("x", -8*3600)) }

	body := `{"message":"hi","page":"https://evil.example/","date":"not a day"}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(body)))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}

	content, _ := got["content"].(string)
	if strings.Contains(content, "evil") || !strings.Contains(content, "Day: 2026-12-01") {
		t.Errorf("content = %q", content)
	}

	// The tz cookie makes today the player's date.
	req := httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "tz", Value: "America/Los_Angeles"})

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	content, _ = got["content"].(string)
	if rec.Code != http.StatusNoContent || !strings.Contains(content, "Day: 2026-11-30") {
		t.Errorf("with tz: %d content = %q", rec.Code, content)
	}
}

func TestHandlerChecksTheMessageAndTheRate(t *testing.T) {
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discord.Close()

	h := New(discord.URL, nil)
	now := time.Unix(0, 0)
	h.now = func() time.Time { return now }

	send := func(msg string) int {
		body, _ := json.Marshal(map[string]string{"message": msg})
		req := httptest.NewRequest(http.MethodPost, "/api/feedback", bytes.NewReader(body))
		req.RemoteAddr = "192.0.2.1:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		return rec.Code
	}

	if code := send("  "); code != http.StatusBadRequest {
		t.Errorf("empty message = %d", code)
	}

	if code := send(strings.Repeat("a", MaxMessage+1)); code != http.StatusBadRequest {
		t.Errorf("long message = %d", code)
	}

	for i := range perWindow {
		if code := send("ok"); code != http.StatusNoContent {
			t.Fatalf("message %d = %d", i, code)
		}
	}

	if code := send("one more"); code != http.StatusTooManyRequests {
		t.Errorf("over the limit = %d", code)
	}

	now = now.Add(window)
	if code := send("later"); code != http.StatusNoContent {
		t.Errorf("after the window = %d", code)
	}
}

func TestHandlerReportsDiscordFailure(t *testing.T) {
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer discord.Close()

	h := New(discord.URL, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(
		rec,
		httptest.NewRequest(
			http.MethodPost,
			"/api/feedback",
			strings.NewReader(`{"message":"hi"}`),
		),
	)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestHandlerOff(t *testing.T) {
	h := New("  ", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(`{}`)))

	if h.Enabled() || rec.Code != http.StatusServiceUnavailable {
		t.Errorf("enabled %t, status %d", h.Enabled(), rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == "" {
		t.Errorf("body = %q, %v", rec.Body, err)
	}

	var nilHandler *Handler
	if nilHandler.Enabled() {
		t.Error("a nil handler is enabled")
	}
}
