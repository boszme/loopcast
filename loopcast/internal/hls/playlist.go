package hls

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Loop describes one packaged clip.
type Loop struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Epoch     time.Time `json:"epoch"`             // time zero of the endless stream; never changes
	LoopTicks uint64    `json:"loop_ticks"`        // length of one pass at SampleRate
	Segments  []float64 `json:"segments"`          // seconds; the last one ends at LoopTicks
	Source    string    `json:"source,omitempty"`  // file name of the original video, if it was kept
	Starter   string    `json:"starter,omitempty"` // ID of the starter clip it was made from
}

const (
	behind = 30 * time.Second // kept for clients that stall
	ahead  = 30 * time.Second // published early, so clients can buffer
)

func (l *Loop) seconds() float64 { return float64(l.LoopTicks) / SampleRate }

// Locate maps a global segment number to its loop pass and segment index.
func (l *Loop) Locate(seq uint64) (pass uint64, index int) {
	n := uint64(len(l.Segments))
	return seq / n, int(seq % n)
}

// at returns the global number of the segment covering offset t, and its start.
func (l *Loop) at(t float64) (seq uint64, start float64) {
	t = max(t, 0)
	pass := math.Floor(t / l.seconds())
	start = pass * l.seconds()
	seq = uint64(pass) * uint64(len(l.Segments))
	for i, d := range l.Segments {
		if i == len(l.Segments)-1 || t < start+d {
			break
		}
		start += d
		seq++
	}
	return seq, start
}

// Playlist renders the live window at now. It depends only on the loop and the
// clock, so the server can restart in mid-stream without clients noticing.
func (l *Loop) Playlist(now time.Time) string {
	t := now.Sub(l.Epoch).Seconds()
	first, start := l.at(t - behind.Seconds())
	last, _ := l.at(t + ahead.Seconds())

	target := 1.0
	for _, d := range l.Segments {
		target = max(target, math.Round(d))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n", int(target), first)
	b.WriteString("#EXT-X-INDEPENDENT-SEGMENTS\n#EXT-X-MAP:URI=\"init.mp4\"\n")
	at := l.Epoch.Add(time.Duration(start * float64(time.Second)))
	fmt.Fprintf(&b, "#EXT-X-PROGRAM-DATE-TIME:%s\n", at.UTC().Format("2006-01-02T15:04:05.000Z"))
	for seq := first; seq <= last; seq++ {
		_, i := l.Locate(seq)
		fmt.Fprintf(&b, "#EXTINF:%.6f,\nseg/%d.m4s\n", l.Segments[i], seq)
	}
	return b.String()
}
