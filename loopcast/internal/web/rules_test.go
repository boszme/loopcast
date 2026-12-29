package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loopcast/internal/hls"
	"loopcast/internal/library"
)

func newLib(t *testing.T) *library.Library {
	t.Helper()
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// A web page that someone on the LAN visits must not be able to delete loops.
func TestOtherSitesCannotChangeAnything(t *testing.T) {
	r := httptest.NewRequest(http.MethodDelete, "/api/loops/abcdefgh", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	(&Server{Lib: newLib(t)}).Admin().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("status %d, want 403", w.Code)
	}
}

func TestUploadLimit(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/loops?name=a.mp4", strings.NewReader("more than ten bytes"))
	(&Server{Lib: newLib(t), MaxUpload: 10}).Admin().ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", w.Code)
	}
}

// The media port is open to the LAN: readable by the Cast receiver, without secrets.
func TestMediaPort(t *testing.T) {
	lib := newLib(t)
	work, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Add(work, &hls.Loop{ID: "abcdefgh", LoopTicks: 48000, Segments: []float64{1}}, "", ""); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	// Its files are missing, so this fails with an error that holds their path.
	(&Server{Lib: lib}).Media().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/hls/abcdefgh/seg/0.m4s", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, string(filepath.Separator)) || strings.Contains(body, os.ErrNotExist.Error()) {
		t.Errorf("the error tells the LAN too much: %q", body)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("allowed origin %q, but the Cast receiver is on another one", got)
	}
}
