// Package keeper keeps loops playing: it starts a loop again after the TV or
// Loopcast was restarted, but never after someone stopped it.
package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"loopcast/internal/target"
)

const (
	every = 5 * time.Second
	// Right after connecting, Home Assistant's view of a TV can be incomplete, so
	// a reading only counts when it is the same this many times in a row.
	sure = 3
	// How long a TV may take to start a stream.
	starting = time.Minute
	attempts = 3
)

// The Cast home screen and the player that Home Assistant uses for streams.
const (
	appHome   = "E8C28D3C"
	appPlayer = "CC1AD845"
)

type entry struct {
	Loop string    `json:"loop"`
	Seen time.Time `json:"seen"` // when it was last known to play

	lost  bool // the TV or Loopcast went away since then
	busy  time.Time
	tries int
	last  reading
	count int
	saved time.Time
}

type Keeper struct {
	backend target.Backend
	stream  func(ctx context.Context, loop string) (url, title string, err error)
	path    string
	now     func() time.Time

	// After a longer break, starting by itself would surprise people. It could
	// even turn on a TV that was switched off for the night. 0 never resumes.
	within time.Duration

	mu      sync.Mutex // held during calls to the TV, so that a stop can't be overtaken
	playing map[string]*entry
}

// Within is the longest break after which a loop resumes; 0 means never.
func (k *Keeper) Within() time.Duration { return max(k.within, 0) }

// Open reads what was playing when Loopcast stopped.
func Open(path string, within time.Duration, b target.Backend, stream func(context.Context, string) (string, string, error)) (*Keeper, error) {
	k := &Keeper{backend: b, stream: stream, path: path, within: within, now: time.Now, playing: map[string]*entry{}}
	if within <= 0 {
		return k, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &k.playing); err != nil {
		slog.Warn("forgetting what was playing", "err", err) // cut short by a power failure
		k.playing = map[string]*entry{}
	}
	for id, e := range k.playing {
		if e == nil {
			delete(k.playing, id)
			continue
		}
		e.lost, e.saved = true, e.Seen
	}
	return k, nil
}

func (k *Keeper) save() {
	b, err := json.Marshal(k.playing)
	if err == nil {
		err = os.WriteFile(k.path+".new", b, 0o644)
	}
	if err == nil {
		err = os.Rename(k.path+".new", k.path)
	}
	if err != nil {
		slog.Error("can't save what is playing", "err", err)
	}
}

// Play starts a loop, and remembers it on TVs whose state we can judge.
func (k *Keeper) Play(ctx context.Context, d target.Device, loop string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.start(ctx, d, loop); err != nil {
		return err
	}
	if d.Kind == "chromecast" && k.within > 0 {
		now := k.now()
		k.playing[d.ID] = &entry{Loop: loop, Seen: now, saved: now, busy: now.Add(starting)}
		k.save()
	}
	return nil
}

func (k *Keeper) start(ctx context.Context, d target.Device, loop string) error {
	url, title, err := k.stream(ctx, loop)
	if err != nil {
		return err
	}
	return k.backend.Play(ctx, d, url, title)
}

func (k *Keeper) Stop(ctx context.Context, d target.Device) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.playing[d.ID] != nil {
		k.forget(d.ID, "stopped in Loopcast")
	}
	return k.backend.Stop(ctx, d)
}

func (k *Keeper) forget(id, why string) {
	slog.Info("no longer keeping the loop playing", "device", id, "reason", why)
	delete(k.playing, id)
	k.save()
}

func (k *Keeper) Run(ctx context.Context) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			k.check(ctx)
		}
	}
}

type reading int

const (
	unsure reading = iota
	gone
	ours
	idle
	other
)

func read(d target.Device, loop string) reading {
	switch d.State {
	case "", "unavailable":
		return gone
	case "unknown":
		return unsure
	case "playing", "buffering", "paused":
		if strings.HasSuffix(d.Content, "/hls/"+loop+"/live.m3u8") {
			return ours
		}
		return other
	}
	if d.App == "" || d.App == appHome || d.App == appPlayer {
		return idle
	}
	return other
}

func (k *Keeper) check(ctx context.Context) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.playing) == 0 {
		return
	}
	now := k.now()
	for id, e := range k.playing {
		if e.lost && now.Sub(e.Seen) > k.within {
			k.forget(id, "gone for too long")
		}
	}
	devices, err := k.backend.Devices(ctx)
	if err != nil {
		return // Home Assistant is restarting; that says nothing about the TV
	}
	byID := map[string]target.Device{}
	for _, d := range devices {
		byID[d.ID] = d
	}
	for id, e := range k.playing {
		d := byID[id] // without a state if it is missing, so gone
		r := read(d, e.Loop)
		if r != e.last {
			e.last, e.count = r, 0
		}
		e.count++
		switch {
		case r == gone:
			e.lost = true
		case r == ours:
			e.Seen, e.lost, e.tries, e.busy = now, false, 0, time.Time{}
			if now.Sub(e.saved) >= k.within/3 { // seldom, to spare SD cards
				e.saved = now
				k.save()
			}
		case e.count < sure || now.Before(e.busy):
			// wait and see
		case r == other:
			k.forget(id, "something else is playing")
		case r == idle && !e.lost:
			k.forget(id, "stopped on the TV")
		case r == idle && e.tries >= attempts:
			k.forget(id, "it doesn't start")
		case r == idle:
			e.tries++
			e.busy = now.Add(starting)
			slog.Info("resuming the loop", "device", id, "loop", e.Loop, "attempt", e.tries)
			if err := k.start(ctx, d, e.Loop); err != nil {
				slog.Error("can't resume", "device", id, "err", err)
			}
		}
	}
}
