package keeper

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"loopcast/internal/target"
)

const url = "http://10.0.0.2:8098/hls/abcdefgh/live.m3u8"

var (
	tv      = target.Device{ID: "media_player.tv", Kind: "chromecast"}
	playing = target.Device{State: "playing", App: appPlayer, Content: url}
	home    = target.Device{State: "off"}
	off     = target.Device{State: "unavailable"}
	unknown = target.Device{State: "unknown"}
	netflix = target.Device{State: "playing", App: "CA5E8412"}
	youtube = target.Device{State: "idle", App: "233637DE"}
	missing = target.Device{}
)

type fake struct {
	now     time.Time
	tv      target.Device
	err     error
	plays   int
	stops   int
	refuses bool
}

func (f *fake) Devices(context.Context) ([]target.Device, error) {
	if f.tv == missing {
		return nil, f.err
	}
	d := f.tv
	d.ID, d.Kind = tv.ID, tv.Kind
	return []target.Device{d}, f.err
}

func (f *fake) Play(_ context.Context, d target.Device, u, _ string) error {
	if d.ID != tv.ID || d.Kind != tv.Kind || u != url {
		return errors.New("wrong device or URL")
	}
	f.plays++
	if !f.refuses {
		f.tv = playing
	}
	return nil
}

func (f *fake) Stop(context.Context, target.Device) error { f.stops++; f.tv = home; return nil }

func (f *fake) open(t *testing.T, path string) *Keeper {
	t.Helper()
	return f.openWithin(t, path, 15*time.Minute)
}

func (f *fake) openWithin(t *testing.T, path string, within time.Duration) *Keeper {
	t.Helper()
	k, err := Open(path, within, f, func(_ context.Context, id string) (string, string, error) {
		return "http://10.0.0.2:8098/hls/" + id + "/live.m3u8", "Fire", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	k.now = func() time.Time { return f.now }
	return k
}

type step struct {
	tv    target.Device
	lasts time.Duration
}

func TestKeeper(t *testing.T) {
	const restart = -1 // of Loopcast
	down := errors.New("connection refused")
	for name, c := range map[string]struct {
		steps []step
		err   error // from Home Assistant, during every step but the last
		want  int   // resumes
	}{
		"plays on":                        {steps: []step{{playing, 9 * time.Hour}}},
		"TV restarts":                     {steps: []step{{off, 3 * time.Minute}, {home, time.Minute}}, want: 1},
		"TV restarts twice":               {steps: []step{{off, time.Minute}, {home, time.Minute}, {off, time.Minute}, {home, time.Minute}}, want: 2},
		"stopped on the TV":               {steps: []step{{home, time.Minute}, {off, time.Minute}, {home, time.Hour}}},
		"other app":                       {steps: []step{{netflix, time.Minute}, {off, time.Minute}, {home, time.Hour}}},
		"other app after a restart":       {steps: []step{{off, time.Minute}, {youtube, time.Minute}, {home, time.Hour}}},
		"away for the night":              {steps: []step{{off, 8 * time.Hour}, {home, time.Hour}}},
		"short network drop":              {steps: []step{{off, 10 * time.Second}, {playing, time.Hour}}},
		"brief wrong reading":             {steps: []step{{home, 10 * time.Second}, {playing, time.Hour}}},
		"paused":                          {steps: []step{{target.Device{State: "paused", App: appPlayer, Content: url}, time.Hour}}},
		"Home Assistant restarts":         {steps: []step{{missing, time.Minute}, {unknown, time.Minute}, {home, 10 * time.Second}, {playing, time.Hour}}},
		"Home Assistant unreachable":      {steps: []step{{home, time.Hour}, {playing, time.Hour}}, err: down},
		"Loopcast restarts":               {steps: []step{{home, restart}, {home, time.Minute}}, want: 1},
		"Loopcast restarts, TV fine":      {steps: []step{{playing, restart}, {playing, time.Hour}}},
		"stopped, then Loopcast restarts": {steps: []step{{home, time.Minute}, {home, restart}, {home, time.Hour}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{now: time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)}
			path := filepath.Join(t.TempDir(), "playing.json")
			k := f.open(t, path)
			if err := k.Play(t.Context(), tv, "abcdefgh"); err != nil {
				t.Fatal(err)
			}
			run := func(d time.Duration) {
				for end := f.now.Add(d); f.now.Before(end); f.now = f.now.Add(every) {
					k.check(t.Context())
				}
			}
			run(10 * time.Minute)
			f.plays = 0
			for i, s := range c.steps {
				if f.err = nil; i < len(c.steps)-1 {
					f.err = c.err
				}
				f.tv = s.tv
				if s.lasts == restart {
					k = f.open(t, path)
					continue
				}
				run(s.lasts)
			}
			if f.plays != c.want {
				t.Errorf("resumed %d times, want %d", f.plays, c.want)
			}
		})
	}
}

func TestStopIsFinal(t *testing.T) {
	f := &fake{now: time.Now()}
	path := filepath.Join(t.TempDir(), "playing.json")
	k := f.open(t, path)
	if err := errors.Join(k.Play(t.Context(), tv, "abcdefgh"), k.Stop(t.Context(), tv)); err != nil || f.stops != 1 {
		t.Fatal(err, f.stops)
	}
	k = f.open(t, path)
	for range 100 {
		k.check(t.Context())
		f.now = f.now.Add(every)
	}
	if f.plays != 1 {
		t.Errorf("played %d times, want 1", f.plays)
	}
}

func TestGivesUp(t *testing.T) {
	f := &fake{now: time.Now()}
	k := f.open(t, filepath.Join(t.TempDir(), "playing.json"))
	if err := k.Play(t.Context(), tv, "abcdefgh"); err != nil {
		t.Fatal(err)
	}
	k.check(t.Context())
	f.plays, f.refuses, f.tv = 0, true, off
	k.check(t.Context())
	f.tv = home
	for range 1000 {
		k.check(t.Context())
		f.now = f.now.Add(every)
	}
	if f.plays != attempts || len(k.playing) != 0 {
		t.Errorf("tried %d times, still remembers %d", f.plays, len(k.playing))
	}
}

func TestDamagedFile(t *testing.T) {
	for _, text := range []string{"", "{", "[]", `{"media_player.tv":null}`} {
		path := filepath.Join(t.TempDir(), "playing.json")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		f := &fake{now: time.Now(), tv: home}
		f.open(t, path).check(t.Context())
		if f.plays != 0 {
			t.Errorf("%q started something", text)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, c := range []struct {
		within, away time.Duration
		want         int
	}{
		{0, time.Minute, 0}, // turned off
		{5 * time.Minute, 4 * time.Minute, 1},
		{5 * time.Minute, 6 * time.Minute, 0},
		{24 * time.Hour, 9 * time.Hour, 1},
	} {
		f := &fake{now: time.Now()}
		path := filepath.Join(t.TempDir(), "playing.json")
		k := f.openWithin(t, path, c.within)
		if err := k.Play(t.Context(), tv, "abcdefgh"); err != nil {
			t.Fatal(err)
		}
		run := func(state target.Device, d time.Duration) {
			f.tv = state
			for end := f.now.Add(d); f.now.Before(end); f.now = f.now.Add(every) {
				k.check(t.Context())
			}
		}
		run(playing, time.Hour)
		f.plays = 0
		run(off, c.away)
		run(home, 30*time.Second)
		if f.plays != c.want {
			t.Errorf("within %v, away %v: resumed %d times, want %d", c.within, c.away, f.plays, c.want)
		}
	}
}
