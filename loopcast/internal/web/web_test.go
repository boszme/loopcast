package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"loopcast/internal/hls"
	"loopcast/internal/keeper"
	"loopcast/internal/library"
	"loopcast/internal/target"
)

// Uploads a clip that must be re-encoded and follows the job as the page does.
func TestUploadReportsProgress(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs ffmpeg")
	}
	src := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=30:d=30",
		"-c:v", "mpeg4", "-q:v", "5", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := (&Server{Lib: lib, MaxUpload: 1 << 30}).Admin()
	upload := func(body *os.File) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/loops?name=clip.mp4", body))
		return w.Code
	}
	follow := func() (steps []string, partial bool, failed string) {
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/job", nil))
			var j struct {
				Name, Step, Error string
				Done              float64
			}
			if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
				t.Fatal(err)
			}
			if j.Name == "" {
				return steps, partial, j.Error
			}
			if len(steps) == 0 || steps[len(steps)-1] != j.Step {
				steps = append(steps, j.Step)
			}
			partial = partial || j.Done > 0 && j.Done < 1
		}
		t.Fatal("the job never finished")
		return
	}

	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if code := upload(f); code != http.StatusAccepted {
		t.Fatal(code)
	}
	steps, partial, failed := follow()
	if failed != "" || !partial || !strings.Contains(strings.Join(steps, "|"), "Converting the video") {
		t.Errorf("steps %q, partial progress %v, error %q", steps, partial, failed)
	}
	if loops, err := lib.List(); err != nil || len(loops) != 1 || loops[0].Name != "clip" || loops[0].Source != "clip.mp4" {
		t.Errorf("loops %v, error %v", loops, err)
	}

	bad, err := os.Open("web.go")
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	upload(bad)
	if _, _, failed := follow(); failed == "" {
		t.Error("a file that isn't a video reported no error")
	}
}

func TestMissingMediaURL(t *testing.T) {
	dir := t.TempDir()
	lib, err := library.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	work, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Add(work, &hls.Loop{ID: "abcdefgh", LoopTicks: 48000, Segments: []float64{1}}, "", ""); err != nil {
		t.Fatal(err)
	}
	for media, want := range map[string]string{"": "", "http://10.0.0.2:8098/": "http://10.0.0.2:8098/hls/abcdefgh/live.m3u8"} {
		s := &Server{Lib: lib}
		if media != "" {
			s.MediaURL = func(context.Context) (string, error) { return media, nil }
		}
		w := httptest.NewRecorder()
		s.Admin().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/state", nil))
		var got struct {
			Loops   []struct{ URL string }
			Warning string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Loops) != 1 || got.Loops[0].URL != want || strings.Contains(got.Warning, "LOOPCAST_MEDIA_URL") != (media == "") {
			t.Errorf("media URL %q gave %+v", media, got)
		}
	}
}

type fakeTV struct{ calls []string }

func (f *fakeTV) Devices(context.Context) ([]target.Device, error) {
	return []target.Device{{ID: "media_player.tv", Kind: "chromecast"}}, nil
}

func (f *fakeTV) Play(_ context.Context, d target.Device, url, title string) error {
	f.calls = append(f.calls, "play "+d.ID+" "+url+" "+title)
	return nil
}

func (f *fakeTV) Stop(_ context.Context, d target.Device) error {
	f.calls = append(f.calls, "stop "+d.ID)
	return nil
}

func TestPlayAndStop(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Add(work, &hls.Loop{ID: "abcdefgh", Name: "Fire", LoopTicks: 48000, Segments: []float64{1}}, "", ""); err != nil {
		t.Fatal(err)
	}
	tv := &fakeTV{}
	s := &Server{Lib: lib, Backend: tv, MediaURL: func(context.Context) (string, error) { return "http://10.0.0.2:8098", nil }}
	if s.Keeper, err = keeper.Open(lib.StateFile(), 15*time.Minute, tv, s.Stream); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path, body string
		code       int
	}{
		{"/api/play", `{"device":"media_player.tv","loop":"abcdefgh"}`, http.StatusNoContent},
		{"/api/play", `{"device":"media_player.tv","loop":"nosuchloop"}`, http.StatusBadGateway},
		{"/api/play", `{"device":"media_player.other","loop":"abcdefgh"}`, http.StatusNotFound},
		{"/api/stop", `{"device":"media_player.tv"}`, http.StatusNoContent},
	} {
		w := httptest.NewRecorder()
		s.Admin().ServeHTTP(w, httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body)))
		if w.Code != c.code {
			t.Errorf("%s %s: %d %s, want %d", c.path, c.body, w.Code, w.Body, c.code)
		}
	}
	want := "play media_player.tv http://10.0.0.2:8098/hls/abcdefgh/live.m3u8 Fire|stop media_player.tv"
	if got := strings.Join(tv.calls, "|"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
