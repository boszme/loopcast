// Command loopcast serves short clips as endless streams and casts them to TVs.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"loopcast/internal/keeper"
	"loopcast/internal/library"
	"loopcast/internal/supervisor"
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
	lib, err := library.Open(env("LOOPCAST_DATA", "/data/loops"))
	if err != nil {
		return err
	}
	s := &web.Server{Lib: lib, MaxUpload: 4 << 30}

	if tok := os.Getenv("SUPERVISOR_TOKEN"); tok != "" {
		s.Backend = target.NewHomeAssistant("http://supervisor/core", tok)
		s.AllowFrom = "172.30.32.2" // the ingress proxy
		s.MediaURL = supervisor.New("http://supervisor", tok).MediaURL
	} else if url := os.Getenv("HA_URL"); url != "" {
		s.Backend = target.NewHomeAssistant(url, os.Getenv("HA_TOKEN"))
	}

	if url := os.Getenv("LOOPCAST_MEDIA_URL"); url != "" {
		s.MediaURL = func(context.Context) (string, error) { return url, nil }
	}

	if s.Backend != nil {
		if s.Keeper, err = keeper.Open(lib.StateFile(), s.Backend, s.Stream); err != nil {
			return err
		}
		go s.Keeper.Run(context.Background())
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
