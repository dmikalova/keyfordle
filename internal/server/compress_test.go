package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/keyfordle/internal/server"
)

// TestPagesAreCompressed checks that the page is sent with brotli.
func TestPagesAreCompressed(t *testing.T) {
	page := "<!doctype html>" + strings.Repeat("<p>KeyFordle</p>", 200)
	h := server.New(server.Options{
		Store: newFakeStore(),
		Site: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, page)
		}),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}).Handler()

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Encoding", "gzip, deflate, br")

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" {
		t.Errorf("got %d %v", w.Code, w.Header())
	}
}
