// Command loopcast serves short clips as endless streams and casts them to TVs.
package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"loopcast/internal/library"
	"loopcast/internal/target"
	"loopcast/internal/web"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run() error {
	// The Supervisor writes the app's options here; plain Docker uses the environment.
	var opt struct {
		MediaURL string `json:"media_url"`
	}
	b, err := os.ReadFile("/data/options.json")
	if err == nil {
		err = json.Unmarshal(b, &opt)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lib, err := library.Open(env("LOOPCAST_DATA", "/data/loops"))
	if err != nil {
		return err
	}
	s := &web.Server{Lib: lib, MediaURL: env("LOOPCAST_MEDIA_URL", opt.MediaURL), MaxUpload: 4 << 30}

	if tok := os.Getenv("SUPERVISOR_TOKEN"); tok != "" {
		s.Backend = target.NewHomeAssistant("http://supervisor/core", tok)
		s.AllowFrom = "172.30.32.2" // the ingress proxy
	} else if url := os.Getenv("HA_URL"); url != "" {
		s.Backend = target.NewHomeAssistant(url, os.Getenv("HA_TOKEN"))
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
