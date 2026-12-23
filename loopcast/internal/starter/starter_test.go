package starter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Checks the real list, so that a mistake in it can't be released.
func TestPack(t *testing.T) {
	clips, err := parse()
	if err != nil {
		t.Fatal(err)
	}
	id, sum := regexp.MustCompile(`^[a-z0-9-]{3,40}$`), regexp.MustCompile(`^[0-9a-f]{64}$`)
	const from = "https://github.com/boszme/loopcast/releases/download/starter-"
	seen := map[string]bool{}
	for _, c := range clips {
		if !id.MatchString(c.ID) || seen[c.ID] {
			t.Errorf("%q: the ID is unsuitable or used twice", c.ID)
		}
		seen[c.ID] = true
		if c.Name == "" || c.Licence == "" || c.Credit == "" {
			t.Errorf("%s: needs a name, a licence and a credit", c.ID)
		}
		if n := len(c.Description); n < 20 || n > 160 {
			t.Errorf("%s: the description should have 20 to 160 characters, not %d", c.ID, n)
		}
		if c.Bytes < 1 || c.Bytes > 200e6 || !sum.MatchString(c.SHA256) {
			t.Errorf("%s: wrong size or checksum", c.ID)
		}
		if !strings.HasPrefix(c.URL, from) || !strings.HasSuffix(c.URL, "/"+c.ID+".mp4") {
			t.Errorf("%s: the URL should be %s<number>/%s.mp4", c.ID, from, c.ID)
		}
		b, err := Poster(c.ID)
		if err != nil {
			t.Error(err)
			continue
		}
		if p, err := jpeg.DecodeConfig(bytes.NewReader(b)); err != nil || p.Width != 640 || p.Height != 360 || len(b) > 80_000 {
			t.Errorf("%s: the poster should be a 640x360 JPEG of at most 80 kB (%v)", c.ID, err)
		}
	}
	files, err := pack.ReadDir("pack")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".jpg"); f.Name() != "pack.json" && !(ok && seen[name]) {
			t.Errorf("pack/%s belongs to no clip", f.Name())
		}
	}
}

type reply struct {
	status int
	body   io.Reader
}

func (r reply) RoundTrip(req *http.Request) (*http.Response, error) {
	body := r.body
	if body == nil {
		body = hang{req.Context()}
	}
	return &http.Response{StatusCode: r.status, Status: http.StatusText(r.status), Body: io.NopCloser(body)}, nil
}

type hang struct{ ctx context.Context }

func (h hang) Read([]byte) (int, error) { <-h.ctx.Done(); return 0, h.ctx.Err() }

func TestDownload(t *testing.T) {
	stall = 50 * time.Millisecond
	const video = "pretend this is a video"
	sum := sha256.Sum256([]byte(video))
	c := Clip{URL: "https://example.com/a.mp4", Bytes: int64(len(video)), SHA256: hex.EncodeToString(sum[:])}
	for name, r := range map[string]struct {
		reply reply
		want  string // in the error
	}{
		"right":     {reply{200, strings.NewReader(video)}, ""},
		"changed":   {reply{200, strings.NewReader(strings.ToUpper(video))}, "not the expected"},
		"too long":  {reply{200, strings.NewReader(video + "!")}, "not the expected"},
		"too short": {reply{200, strings.NewReader(video[1:])}, "not the expected"},
		"missing":   {reply{404, strings.NewReader(video)}, "Not Found"},
		"stalled":   {reply{200, nil}, "stalled"},
	} {
		t.Run(name, func(t *testing.T) {
			path, last := filepath.Join(t.TempDir(), "source"), 0.0
			err := Download(t.Context(), &http.Client{Transport: r.reply}, c, path, func(done float64) { last = done })
			if r.want != "" {
				if err == nil || !strings.Contains(err.Error(), r.want) {
					t.Fatalf("got %v, want an error with %q", err, r.want)
				}
				return
			}
			if b, rerr := os.ReadFile(path); err != nil || rerr != nil || string(b) != video || last != 1 {
				t.Errorf("got %q, progress %v, errors %v %v", b, last, err, rerr)
			}
		})
	}
}
