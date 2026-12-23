package web

import (
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"loopcast/internal/hls"
)

const (
	// Players fetch a segment every few seconds. After this long without one,
	// the player has stopped, crashed or lost the network.
	viewerGone = 30 * time.Second
	viewerNews = time.Hour // how often to log that it is still playing
	// Anything on the LAN can fetch streams, so don't let it fill the memory.
	maxViewers = 100
)

type viewerKey struct{ addr, loop string }

type viewer struct {
	name         string
	first, last  time.Time
	logged       time.Time
	seq, skipped uint64
	timer        *time.Timer
}

// viewers logs who fetches which stream: when it starts, every hour, and when it ends.
type viewers struct {
	mu sync.Mutex
	m  map[viewerKey]*viewer
}

func (v *viewers) saw(r *http.Request, loop *hls.Loop, seq uint64) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	k, now := viewerKey{host, loop.ID}, time.Now()
	v.mu.Lock()
	defer v.mu.Unlock()
	w := v.m[k]
	if w == nil {
		if len(v.m) >= maxViewers {
			return
		}
		if v.m == nil {
			v.m = map[viewerKey]*viewer{}
		}
		w = &viewer{name: loop.Name, first: now, logged: now, seq: seq}
		w.timer = time.AfterFunc(viewerGone, func() { v.check(k) })
		v.m[k] = w
		slog.Info("a player started fetching", "from", host, "loop", loop.Name)
	}
	if seq > w.seq+1 {
		w.skipped += seq - w.seq - 1
	}
	w.seq, w.last = max(seq, w.seq), now
	w.timer.Reset(viewerGone)
	if now.Sub(w.logged) >= viewerNews {
		w.logged = now
		slog.Info("still fetching", "from", host, "loop", w.name, "for", now.Sub(w.first).Round(time.Second), "skipped_segments", w.skipped)
	}
}

func (v *viewers) check(k viewerKey) {
	v.mu.Lock()
	defer v.mu.Unlock()
	w := v.m[k]
	if w == nil || time.Since(w.last) < viewerGone { // it fetched something just now
		return
	}
	delete(v.m, k)
	slog.Info("a player stopped fetching", "from", k.addr, "loop", w.name, "after", w.last.Sub(w.first).Round(time.Second), "skipped_segments", w.skipped)
}
