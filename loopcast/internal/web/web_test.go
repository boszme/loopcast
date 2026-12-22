package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"loopcast/internal/library"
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
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/loops?name=clip", body))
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
	if loops, err := lib.List(); err != nil || len(loops) != 1 {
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
