// Command loopcast serves short clips as endless streams and casts them to TVs.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"

	"loopcast/internal/keeper"
	"loopcast/internal/library"
	"loopcast/internal/starter"
	"loopcast/internal/supervisor"
	"loopcast/internal/target"
	"loopcast/internal/web"
)

// version is set by the image build.
var version = "development"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// resumeWithin reads how long a break may be for a loop to resume by itself.
// The Supervisor writes the app's settings to a file; plain Docker uses the
// environment. 0, the default, means never.
func resumeWithin(optionsFile string) (time.Duration, error) {
	opt := struct {
		Resume  bool `json:"resume"`
		Minutes int  `json:"resume_minutes"`
	}{false, 15}
	b, err := os.ReadFile(optionsFile)
	if err == nil {
		err = json.Unmarshal(b, &opt)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if v := os.Getenv("LOOPCAST_RESUME_MINUTES"); v != "" {
		if opt.Minutes, err = strconv.Atoi(v); err != nil {
			return 0, fmt.Errorf("LOOPCAST_RESUME_MINUTES: %w", err)
		}
		opt.Resume = true
	}
	if !opt.Resume {
		return 0, nil
	}
	return time.Duration(opt.Minutes) * time.Minute, nil
}

// link is what the Loopcast integration needs to sign in. It is kept in a file, so
// that the integration keeps working after a restart.
type link struct {
	Key  string `json:"key"`
	UUID string `json:"uuid"` // of our announcement, to take it back
}

func (l link) save(file string) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o600)
}

// connect turns the integration's access on or off, and returns its key, if any.
func connect(sv *supervisor.Client, options, file string) (string, error) {
	var opt struct {
		On bool `json:"integration"`
	}
	b, err := os.ReadFile(options)
	if err == nil {
		err = json.Unmarshal(b, &opt)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	var l link
	if b, err = os.ReadFile(file); err == nil {
		err = json.Unmarshal(b, &l)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	slog.Info("access for the Loopcast integration", "on", opt.On)
	if !opt.On {
		if l.Key != "" {
			go retry("take back the integration's access", func(ctx context.Context) error {
				if l.UUID != "" {
					if err := sv.Withdraw(ctx, l.UUID); err != nil {
						return err
					}
				}
				return os.Remove(file)
			})
		}
		return "", nil
	}
	if l.Key == "" {
		l.Key = rand.Text()
		if err := l.save(file); err != nil {
			return "", err
		}
	}
	go retry("announce the integration", func(ctx context.Context) error {
		uuid, err := sv.Announce(ctx, 8099, l.Key)
		if err != nil || uuid == l.UUID {
			return err
		}
		return link{l.Key, uuid}.save(file)
	})
	return l.Key, nil
}

// retry tries for a few minutes, because the Supervisor can be busy after a restart.
func retry(what string, fn func(context.Context) error) {
	var err error
	for wait := time.Second; wait < 5*time.Minute; wait *= 4 {
		if err = fn(context.Background()); err == nil {
			return
		}
		time.Sleep(wait)
	}
	slog.Warn("can't "+what, "err", err)
}

func run() error {
	data := env("LOOPCAST_DATA", "/data/loops")
	slog.Info("starting Loopcast", "version", version, "system", runtime.GOARCH, "data", data)
	lib, err := library.Open(data)
	if err != nil {
		return err
	}
	loops, err := lib.List()
	if err != nil {
		return err
	}
	slog.Info("found clips", "count", len(loops))
	s := &web.Server{Lib: lib, MaxUpload: 4 << 30, Starter: starter.Clips()}
	go s.MakePosters(context.Background())

	if tok := os.Getenv("SUPERVISOR_TOKEN"); tok != "" {
		s.Backend = target.NewHomeAssistant("http://supervisor/core", tok)
		s.AllowFrom = "172.30.32.2" // the ingress proxy
		sv := supervisor.New("http://supervisor", tok)
		s.MediaURL = sv.MediaURL
		if s.Key, err = connect(sv, "/data/options.json", "/data/integration.json"); err != nil {
			return err
		}
	} else if url := os.Getenv("HA_URL"); url != "" {
		s.Backend = target.NewHomeAssistant(url, os.Getenv("HA_TOKEN"))
	}

	if url := os.Getenv("LOOPCAST_MEDIA_URL"); url != "" {
		s.MediaURL = func(context.Context) (string, error) { return url, nil }
	}

	if s.Backend != nil {
		within, err := resumeWithin("/data/options.json")
		if err != nil {
			return err
		}
		if s.Keeper, err = keeper.Open(lib.StateFile(), within, s.Backend, s.Stream); err != nil {
			return err
		}
		slog.Info("resuming after a restart", "on", within > 0, "within", within)
		go s.Keeper.Run(context.Background())
	}

	if s.MediaURL != nil {
		go func() {
			if url, err := s.MediaURL(context.Background()); err != nil {
				slog.Warn("no address for TVs yet", "err", err)
			} else {
				slog.Info("TVs fetch videos from", "url", url)
			}
		}()
	}

	errc := make(chan error, 2)
	serve := func(name, addr string, h http.Handler) {
		slog.Info("listening", "for", name, "addr", addr)
		srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
		errc <- srv.ListenAndServe()
	}
	go serve("media", env("LOOPCAST_MEDIA_ADDR", ":8098"), s.Media())
	go serve("admin", env("LOOPCAST_ADMIN_ADDR", ":8099"), s.Admin())
	return <-errc
}

func main() {
	if err := run(); err != nil {
		slog.Error("stopped", "err", err)
		os.Exit(1)
	}
}
