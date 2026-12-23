package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"loopcast/internal/hls"
	"loopcast/internal/library"
)

func captureLog(t *testing.T) *bytes.Buffer {
	old, b := slog.Default(), &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(b, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return b
}

func count(v *viewers) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.m)
}

func TestViewersAreLoggedOnce(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		var v viewers
		loop := &hls.Loop{ID: "abcdefgh", Name: "Fire"}
		fetch := func(port int, seq uint64) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = fmt.Sprintf("10.0.0.7:%d", port) // players open new connections
			v.saw(r, loop, seq)
		}
		seq := uint64(1000)
		for range 90 * 60 / 4 { // 90 minutes
			fetch(int(seq), seq)
			fetch(int(seq), seq) // the same one again, such as for another range
			seq++
			time.Sleep(4 * time.Second)
		}
		seq += 3 // missed some
		fetch(1, seq)
		time.Sleep(time.Minute)
		synctest.Wait()
		if n := count(&v); n != 0 {
			t.Error("still remembers the player")
		}
	})
	got := log.String()
	for text, n := range map[string]int{"a player started": 1, "still fetching": 1, "a player stopped": 1, "from=10.0.0.7": 3, "after=1h30m0s skipped_segments=3": 1} {
		if strings.Count(got, text) != n {
			t.Errorf("want %q %d times in:\n%s", text, n, got)
		}
	}
}

func TestViewersAreLimited(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		var v viewers
		for i := range 2 * maxViewers {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = fmt.Sprintf("[fd00::%x]:1", i)
			v.saw(r, &hls.Loop{ID: "abcdefgh"}, 1)
		}
		if n := count(&v); n != maxViewers {
			t.Errorf("remembers %d players", n)
		}
		time.Sleep(time.Minute)
	})
}

// The page asks every few seconds, so a lasting problem must not flood the log.
func TestProblemsAreLoggedWhenTheyChange(t *testing.T) {
	log := captureLog(t)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var problem error
	s := &Server{Lib: lib, Backend: &fakeTV{}, MediaURL: func(context.Context) (string, error) { return "http://10.0.0.2:8098", problem }}
	ask := func() {
		s.Admin().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/state", nil))
	}
	ask()
	problem = errors.New("no network")
	ask()
	ask()
	ask()
	problem = nil
	ask()
	ask()
	if got := log.String(); strings.Count(got, "no network") != 1 || strings.Count(got, "solved") != 1 || strings.Count(got, "\n") != 2 {
		t.Errorf("got:\n%s", got)
	}
}
