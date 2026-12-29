package hls

import (
	"encoding/binary"
	"testing"
	"time"
)

// Two passes give 2110914.56 ticks, so this fails unless the shift is rounded to
// the nearest one. The million passes in TestRetime happen to give a whole number.
func TestRetimeRoundsAndNumbers(t *testing.T) {
	const ticks = 3221 * 1024
	scales := map[uint32]uint32{7: 15360}
	sidx := box("sidx", u32(1<<24, 7, 15360, 0, 100, 0, 0, 0))
	seg := append(sidx, box("moof",
		box("mfhd", u32(0, 1)),
		box("traf", box("tfhd", u32(0, 7)), box("tfdt", u32(1<<24, 0, 100))))...)
	if err := Retime(seg, scales, 2, ticks, 42); err != nil {
		t.Fatal(err)
	}
	const want = 100 + 2110915
	if got := binary.BigEndian.Uint64(seg[len(seg)-8:]); got != want {
		t.Errorf("tfdt %d, want %d", got, want)
	}
	if got := binary.BigEndian.Uint64(seg[8+12:]); got != want {
		t.Errorf("sidx time %d, want %d", got, want)
	}
	mfhd := len(sidx) + 8 + 8 + 4 // after the moof and mfhd headers, and the flags
	if got := binary.BigEndian.Uint32(seg[mfhd:]); got != 42 {
		t.Errorf("fragment number %d, want 42", got)
	}
}

// The whole playlist at a fixed time: 35 s in, with 30 s kept and 30 s ahead.
func TestPlaylistText(t *testing.T) {
	l := &Loop{Epoch: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), LoopTicks: 30 * SampleRate, Segments: []float64{4, 20, 6}}
	const want = `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-TARGETDURATION:20
#EXT-X-MEDIA-SEQUENCE:1
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4"
#EXT-X-PROGRAM-DATE-TIME:2026-01-01T00:00:04.000Z
#EXTINF:20.000000,
seg/1.m4s
#EXTINF:6.000000,
seg/2.m4s
#EXTINF:4.000000,
seg/3.m4s
#EXTINF:20.000000,
seg/4.m4s
#EXTINF:6.000000,
seg/5.m4s
#EXTINF:4.000000,
seg/6.m4s
#EXTINF:20.000000,
seg/7.m4s
`
	if got := l.Playlist(l.Epoch.Add(35 * time.Second)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
