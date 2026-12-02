package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPagesAreCompressed checks that the page is sent with brotli.
func TestPagesAreCompressed(t *testing.T) {
	h := newServer(t, newFakeStore())

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Encoding", "gzip, deflate, br")

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" {
		t.Errorf("got %d %v", w.Code, w.Header())
	}
}
