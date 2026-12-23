package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/jpeg"
	"io"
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
	"loopcast/internal/starter"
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
	w := httptest.NewRecorder()
	s.Admin().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if !strings.Contains(w.Body.String(), `"resume_minutes":15`) {
		t.Errorf("the page isn't told about resuming: %s", w.Body)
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

type serve []byte

func (b serve) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func TestAddStarter(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs ffmpeg")
	}
	src := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=640x360:r=30:d=6",
		"-c:v", "libx264", "-g", "60", "-pix_fmt", "yuv420p", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	video, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = serve(video)
	defer func() { http.DefaultClient.Transport = old }()

	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(video)
	good := starter.Clip{ID: "fire", Name: "Fire", URL: "https://example.com/fire.mp4", Bytes: int64(len(video)), SHA256: hex.EncodeToString(sum[:])}
	bad := good
	bad.ID, bad.SHA256 = "bad", strings.Repeat("0", 64)
	s := &Server{Lib: lib, Starter: []starter.Clip{good, bad}}
	h := s.Admin()
	call := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	add := func(id string) (failed string) {
		if w := call(http.MethodPost, "/api/starter/"+id); w.Code != http.StatusAccepted {
			t.Fatal(w.Code, w.Body)
		}
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			s.mu.Lock()
			job, failed := s.job, s.jobErr
			s.mu.Unlock()
			if job == "" {
				return failed
			}
		}
		t.Fatal("the job never finished")
		return
	}
	if w := call(http.MethodPost, "/api/starter/nosuch"); w.Code != http.StatusNotFound {
		t.Errorf("an unknown clip: %d", w.Code)
	}
	if failed := add("bad"); !strings.Contains(failed, "not the expected") {
		t.Errorf("a wrong checksum: %q", failed)
	}
	// The page shows the error on the card of this clip.
	if w := call(http.MethodGet, "/api/job"); !strings.Contains(w.Body.String(), `"starter":"bad"`) {
		t.Errorf("the job doesn't name its clip: %s", w.Body)
	}
	if failed := add("fire"); failed != "" {
		t.Fatal(failed)
	}
	loops, err := lib.List()
	if err != nil || len(loops) != 1 || loops[0].Starter != "fire" || loops[0].Source != "Fire.mp4" {
		t.Fatalf("loops %v, error %v", loops, err)
	}
	poster := func() {
		t.Helper()
		w := call(http.MethodGet, "/api/loops/"+loops[0].ID+"/poster")
		if p, err := jpeg.DecodeConfig(w.Body); err != nil || p.Width != 640 || p.Height != 360 {
			t.Errorf("poster: %d, %v, %v", w.Code, p, err)
		}
	}
	poster()
	// Loops from older versions get theirs at startup.
	dir, err := lib.Path(loops[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "poster.jpg")); err != nil {
		t.Fatal(err)
	}
	s.MakePosters(t.Context())
	poster()
}

// The page and Home Assistant must show the same logo.
func TestIconIsTheApps(t *testing.T) {
	app, err := os.ReadFile("../../icon.png")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	(&Server{}).Admin().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/icon.png", nil))
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), app) {
		t.Errorf("status %d; copy loopcast/icon.png to internal/web", w.Code)
	}
}

func TestIntegrationKey(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from, key, auth, method, path string
		allowed                       bool
	}{
		{"172.30.32.2", "k", "", "GET", "/api/state", true},
		{"172.30.32.1", "k", "", "GET", "/api/state", false},
		{"172.30.32.1", "k", "Bearer k", "GET", "/api/state", true},
		{"172.30.32.1", "k", "Bearer k", "POST", "/api/play", true},
		{"172.30.32.1", "k", "Bearer k", "POST", "/api/stop", true},
		{"172.30.32.1", "k", "Bearer wrong", "GET", "/api/state", false},
		{"172.30.32.1", "", "Bearer ", "GET", "/api/state", false},
		{"172.30.32.1", "k", "Bearer k", "DELETE", "/api/loops/abcdefgh", false},
		{"172.30.32.1", "k", "Bearer k", "POST", "/api/loops", false},
		{"172.30.32.1", "k", "Bearer k", "GET", "/", false},
	} {
		s := &Server{Lib: lib, AllowFrom: "172.30.32.2", Key: c.key}
		r := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		r.RemoteAddr = c.from + ":1234"
		if c.auth != "" {
			r.Header.Set("Authorization", c.auth)
		}
		w := httptest.NewRecorder()
		s.Admin().ServeHTTP(w, r)
		if (w.Code != http.StatusForbidden) != c.allowed {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
}
