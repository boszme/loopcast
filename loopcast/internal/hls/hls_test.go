package hls

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func box(typ string, body ...[]byte) []byte {
	b := append(make([]byte, 4), typ...)
	for _, x := range body {
		b = append(b, x...)
	}
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	return b
}

func u32(v ...uint32) (b []byte) {
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

func TestRetime(t *testing.T) {
	init := box("moov", box("trak", box("tkhd", u32(0, 0, 0, 7)), box("mdia", box("mdhd", u32(0, 0, 0, 15360)))))
	scales, err := Timescales(init)
	if err != nil || scales[7] != 15360 {
		t.Fatal(scales, err)
	}
	seg := box("moof", box("mfhd", u32(0, 1)), box("traf", box("tfhd", u32(0, 7)), box("tfdt", u32(1<<24, 0, 100))))
	const ticks = 3221 * 1024 // not a whole number of 1/15360 s
	if err := Retime(seg, scales, 1_000_000, ticks, 42); err != nil {
		t.Fatal(err)
	}
	got := binary.BigEndian.Uint64(seg[len(seg)-8:])
	// ticks*15360/48000 = ticks*8/25, rounded once for the whole shift
	if want := uint64(100 + (1_000_000*ticks*8+12)/25); got != want {
		t.Fatal(got, want)
	}
	if err := Retime(seg[:len(seg)-3], scales, 1, ticks, 1); err == nil {
		t.Fatal("truncated segment accepted")
	}
}

func TestPlaylistSlidesWithoutGaps(t *testing.T) {
	l := &Loop{Epoch: time.Unix(1_800_000_000, 0), LoopTicks: 10 * SampleRate, Segments: []float64{4, 4, 2}}
	seen := map[string]bool{}
	var prev uint64
	for s := 0; s < 3600; s += 2 {
		p := l.Playlist(l.Epoch.Add(time.Duration(s) * time.Second))
		first, _ := l.at(float64(s) - behind.Seconds())
		if first < prev || first > prev+3 {
			t.Fatalf("media sequence jumped from %d to %d", prev, first)
		}
		prev = first
		if strings.Contains(p, "ENDLIST") || strings.Contains(p, "DISCONTINUITY") {
			t.Fatal(p)
		}
		for _, line := range strings.Split(p, "\n") {
			if strings.HasPrefix(line, "seg/") {
				seen[line] = true
			}
		}
	}
	last, _ := l.at(3598 + ahead.Seconds())
	if uint64(len(seen)) != last+1 {
		t.Fatalf("published %d segments, want %d", len(seen), last+1)
	}
}
