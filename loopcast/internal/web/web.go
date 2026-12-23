// Package web serves the admin UI and, separately, the media the TVs fetch.
package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"loopcast/internal/hls"
	"loopcast/internal/ingest"
	"loopcast/internal/keeper"
	"loopcast/internal/library"
	"loopcast/internal/starter"
	"loopcast/internal/target"
)

//go:embed index.html
var index []byte

//go:embed icon.png
var icon []byte // the same as the app's icon in Home Assistant

type Server struct {
	Lib       *library.Library
	Backend   target.Backend                        // nil: no casting, stream URLs only
	Keeper    *keeper.Keeper                        // set whenever Backend is
	MediaURL  func(context.Context) (string, error) // base URL the TVs can reach
	AllowFrom string                                // if set, the only remote IP allowed to use the UI
	Key       string                                // if set, lets the integration play and stop from any IP
	MaxUpload int64
	Starter   []starter.Clip // clips to offer for download

	mu     sync.Mutex
	job    string // name being uploaded or packaged
	jobFor string // its starter clip, or empty for an upload; kept after the job for jobErr
	step   string // what is happening to it
	done   float64
	jobErr string
	since  time.Time // when the job began
	warned string    // the last problem shown on the page

	viewers viewers
}

// Media is reachable by anything on the LAN, so it is read-only.
func (s *Server) Media() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("GET /hls/{id}/live.m3u8", func(w http.ResponseWriter, r *http.Request) {
		loop, err := s.Lib.Get(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-cache")
		io.WriteString(w, loop.Playlist(time.Now()))
	})
	mux.HandleFunc("GET /hls/{id}/init.mp4", func(w http.ResponseWriter, r *http.Request) {
		dir, err := s.Lib.Path(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeFile(w, r, filepath.Join(dir, "init.mp4"))
	})
	mux.HandleFunc("GET /hls/{id}/seg/{file}", s.segment)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The Cast receiver is a web page on another origin.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type, Accept-Encoding")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) segment(w http.ResponseWriter, r *http.Request) {
	num, ok := strings.CutSuffix(r.PathValue("file"), ".m4s")
	// 40 bits is thousands of years of segments, and keeps the arithmetic in range.
	seq, err := strconv.ParseUint(num, 10, 40)
	loop, lerr := s.Lib.Get(r.PathValue("id"))
	if !ok || err != nil || lerr != nil {
		http.NotFound(w, r)
		return
	}
	dir, _ := s.Lib.Path(loop.ID)
	pass, i := loop.Locate(seq)
	init, err := os.ReadFile(filepath.Join(dir, "init.mp4"))
	if err != nil {
		fail(w, err)
		return
	}
	seg, err := os.ReadFile(filepath.Join(dir, "seg-"+strconv.Itoa(i)+".m4s"))
	if err != nil {
		fail(w, err)
		return
	}
	scales, err := hls.Timescales(init)
	if err == nil {
		err = hls.Retime(seg, scales, pass, loop.LoopTicks, uint32(seq)+1)
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.viewers.saw(r, loop, seq)
	w.Header().Set("Content-Type", "video/iso.segment")
	w.Header().Set("Cache-Control", "max-age=300")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(seg))
}

func fail(w http.ResponseWriter, err error) {
	slog.Error("request failed", "err", err)
	http.Error(w, "something went wrong; see the log", http.StatusInternalServerError) // no paths to the LAN
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Admin is the UI. Behind Home Assistant ingress, HA has already signed the user in.
func (s *Server) Admin() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(index)
	})
	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(icon)
	})
	mux.HandleFunc("GET /api/state", s.state)
	// Polled every second during a job, so unlike state it doesn't ask Home Assistant.
	mux.HandleFunc("GET /api/job", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		reply(w, map[string]any{"name": s.job, "starter": s.jobFor, "step": s.step, "done": s.done, "error": s.jobErr})
	})
	mux.HandleFunc("POST /api/loops", s.upload)
	mux.HandleFunc("GET /api/loops/{id}/poster", func(w http.ResponseWriter, r *http.Request) {
		dir, err := s.Lib.Path(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, filepath.Join(dir, ingest.Poster))
	})
	mux.HandleFunc("POST /api/starter/{id}", s.addStarter)
	mux.HandleFunc("GET /api/starter/{id}/poster", func(w http.ResponseWriter, r *http.Request) {
		b, err := starter.Poster(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(b)
	})
	mux.HandleFunc("DELETE /api/loops/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, name := r.PathValue("id"), ""
		if loop, err := s.Lib.Get(id); err == nil {
			name = loop.Name
		}
		if err := s.Lib.Delete(id); err != nil {
			slog.Error("can't delete", "loop", name, "err", err)
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		slog.Info("deleted", "loop", name)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/play", s.play)
	mux.HandleFunc("POST /api/stop", s.play)

	h := http.NewCrossOriginProtection().Handler(mux)
	if s.AllowFrom == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if host != s.AllowFrom && !s.integration(r) {
			http.Error(w, "open this page from Home Assistant", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// integration reports whether the Loopcast integration sent this request, and may.
// It can see and play loops, but not add or delete them.
func (s *Server) integration(r *http.Request) bool {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || s.Key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(s.Key)) != 1 {
		return false
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /api/state", "POST /api/play", "POST /api/stop":
		return true
	}
	return false
}

// mediaURL is the base URL TVs can reach, without a trailing slash.
func (s *Server) mediaURL(ctx context.Context) (string, error) {
	if s.MediaURL == nil {
		return "", errors.New("set LOOPCAST_MEDIA_URL to this machine's LAN address, such as http://192.168.1.50:8098")
	}
	url, err := s.MediaURL(ctx)
	if err != nil {
		return "", fmt.Errorf("can't tell TVs where to find the video: %w", err)
	}
	return strings.TrimRight(url, "/"), nil
}

// Stream returns what a TV needs to play a loop.
func (s *Server) Stream(ctx context.Context, id string) (url, title string, err error) {
	loop, err := s.Lib.Get(id)
	if err != nil {
		return "", "", err
	}
	media, err := s.mediaURL(ctx)
	if err != nil {
		return "", "", err
	}
	return streamURL(media, id), loop.Name, nil
}

func streamURL(media, id string) string { return media + "/hls/" + id + "/live.m3u8" }

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		URL     string `json:"url"`
		Source  string `json:"source"`
		Starter string `json:"starter"`
	}
	loops, err := s.Lib.List()
	if err != nil {
		fail(w, err)
		return
	}
	media, mediaErr := s.mediaURL(r.Context())
	items := []item{}
	for _, l := range loops {
		url := "" // without a host, it would lead to Home Assistant's own 404 page
		if mediaErr == nil {
			url = streamURL(media, l.ID)
		}
		items = append(items, item{l.ID, l.Name, url, l.Source, l.Starter})
	}
	devices, warn := []target.Device{}, ""
	if s.Backend == nil {
		warn = "No casting backend is set up. You can still open the stream URLs."
	} else if devices, err = s.Backend.Devices(r.Context()); err != nil {
		warn, devices = err.Error(), []target.Device{}
	}
	if mediaErr != nil {
		warn = strings.TrimSpace(mediaErr.Error() + ". " + warn)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if warn != s.warned && r.Context().Err() == nil { // not when the page was just closed
		if s.warned = warn; warn != "" {
			slog.Warn("problem", "text", warn)
		} else {
			slog.Info("the problem is solved")
		}
	}
	var resume any // stays null when there are no TVs to control
	if s.Keeper != nil {
		resume = int(s.Keeper.Within().Minutes())
	}
	reply(w, map[string]any{"loops": items, "devices": devices, "warning": warn, "job": s.job, "job_error": s.jobErr, "job_starter": s.jobFor, "starter": s.Starter, "resume_minutes": resume})
}

func (s *Server) play(w http.ResponseWriter, r *http.Request) {
	var q struct{ Device, Loop string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.Backend == nil {
		http.Error(w, "no casting backend", http.StatusServiceUnavailable)
		return
	}
	devices, err := s.Backend.Devices(r.Context())
	if err != nil {
		slog.Error("can't list the TVs", "err", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for _, d := range devices {
		if d.ID != q.Device {
			continue
		}
		action, name := "stop", ""
		if strings.HasSuffix(r.URL.Path, "/stop") {
			err = s.Keeper.Stop(r.Context(), d)
		} else {
			action, name = "play", q.Loop
			if loop, err := s.Lib.Get(q.Loop); err == nil {
				name = loop.Name
			}
			err = s.Keeper.Play(r.Context(), d, q.Loop)
		}
		log := slog.With("action", action, "tv", d.Name, "device", d.ID, "state_before", d.State, "loop", name)
		if err != nil {
			log.Error("the TV request failed", "err", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		log.Info("sent to the TV")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, "unknown device", http.StatusNotFound)
}

var extRE = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)

// begin claims the one place for preparing a clip. The caller must end it.
func (s *Server) begin(name, step, starter string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != "" {
		return false
	}
	s.job, s.jobFor, s.step, s.done, s.jobErr, s.since = name, starter, step, ingest.Unknown, "", time.Now()
	slog.Info("new clip", "name", name, "step", step)
	return true
}

func (s *Server) progress(step string, done float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if step != s.step {
		slog.Info("new clip", "name", s.job, "step", step)
	}
	s.step, s.done = step, done
}

func (s *Server) end(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	took := time.Since(s.since).Round(time.Second)
	if err != nil {
		slog.Error("the clip failed", "name", name, "step", s.step, "after", took, "err", err)
		s.jobErr = name + ": " + err.Error()
	} else {
		slog.Info("the clip is ready", "name", name, "after", took)
	}
	s.job, s.step = "", ""
}

const busy = "another video is still being prepared"

// upload stores the request body, then packages it in the background, one at a time.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	file := strings.TrimSpace(r.URL.Query().Get("name")) // such as "Fireplace.mp4"
	name := strings.TrimSpace(strings.TrimSuffix(file, extRE.FindString(file)))
	if name == "" || len(file) > 200 {
		http.Error(w, "give the loop a name", http.StatusBadRequest)
		return
	}
	if !s.begin(name, "Uploading", "") {
		http.Error(w, busy, http.StatusConflict)
		return
	}
	work, err := s.Lib.WorkDir()
	if err == nil {
		err = save(filepath.Join(work, "source"), http.MaxBytesReader(w, r.Body, s.MaxUpload))
	}
	if err != nil {
		os.RemoveAll(work)
		s.end(name, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	go func() { s.end(name, s.prepare(work, name, file, "")) }()
	w.WriteHeader(http.StatusAccepted)
}

// addStarter downloads a starter clip, then packages it like an upload.
func (s *Server) addStarter(w http.ResponseWriter, r *http.Request) {
	i := slices.IndexFunc(s.Starter, func(c starter.Clip) bool { return c.ID == r.PathValue("id") })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	c := s.Starter[i]
	if !s.begin(c.Name, "Downloading", c.ID) {
		http.Error(w, busy, http.StatusConflict)
		return
	}
	go func() {
		work, err := s.Lib.WorkDir()
		if err == nil {
			err = starter.Download(context.Background(), http.DefaultClient, c, filepath.Join(work, "source"),
				func(done float64) { s.progress("Downloading", done) })
		}
		if err == nil {
			err = s.prepare(work, c.Name, c.Name+".mp4", c.ID)
		} else {
			os.RemoveAll(work)
		}
		s.end(c.Name, err)
	}()
	w.WriteHeader(http.StatusAccepted)
}

// prepare packages work/source, and adds it to the library under the given names.
func (s *Server) prepare(work, name, file, starterID string) error {
	defer os.RemoveAll(work) // a no-op once Add has moved it
	ctx, src := context.Background(), filepath.Join(work, "source")
	loop, err := ingest.Package(ctx, src, work, strings.ToLower(rand.Text())[:16], name, s.progress)
	if err != nil {
		return err
	}
	loop.Starter = starterID
	if err := ingest.MakePoster(ctx, work); err != nil {
		slog.Warn("no poster", "name", name, "err", err) // the loop itself is fine
	}
	if err := os.Chmod(work, 0o755); err != nil {
		return err
	}
	return s.Lib.Add(work, loop, src, file)
}

// MakePosters adds the pictures that loops from before 0.7.0 don't have.
func (s *Server) MakePosters(ctx context.Context) {
	loops, err := s.Lib.List()
	if err != nil {
		slog.Error("can't make posters", "err", err)
		return
	}
	for _, l := range loops {
		dir, err := s.Lib.Path(l.ID)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ingest.Poster)); err == nil {
			continue
		}
		if err := ingest.MakePoster(ctx, dir); err != nil {
			slog.Warn("no poster", "name", l.Name, "err", err)
		}
	}
}

func save(path string, r io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}
