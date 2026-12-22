package ingest

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"loopcast/internal/hls"
)

// Packages a clip, plays three passes far from the epoch, and looks for a seam.
func TestLoopIsSeamless(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs ffmpeg")
	}
	ctx, tmp := context.Background(), t.TempDir()
	// 440 Hz for 5.3 s is a whole number of cycles, so any seam is ours. 44.1 kHz on purpose.
	whole := filepath.Join(tmp, "whole.mp4")
	if err := ffmpeg(ctx, "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=5.3", "-f", "lavfi", "-i", "sine=440:r=44100:d=5.3",
		"-c:v", "libx264", "-bf", "2", "-g", "30", "-pix_fmt", "yuv420p", "-c:a", "aac", whole); err != nil {
		t.Fatal(err)
	}
	// The same clip cut by stream copy just after a keyframe, which hides that frame.
	hidden := filepath.Join(tmp, "hidden.mp4")
	if err := ffmpeg(ctx, "-ss", "1.01", "-i", whole, "-c", "copy", hidden); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{"whole": whole, "hidden": hidden} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			loop, err := Package(ctx, src, dir, "abcdefgh", name, func(string, float64) {})
			if err != nil {
				t.Fatal(err)
			}
			init, err := os.ReadFile(filepath.Join(dir, "init.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			scales, err := hls.Timescales(init)
			if err != nil {
				t.Fatal(err)
			}
			n := uint64(len(loop.Segments))
			stream := bytes.Clone(init)
			for seq := 1_000_000 * n; seq < 1_000_003*n; seq++ {
				pass, i := loop.Locate(seq)
				seg, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("seg-%d.m4s", i)))
				if err != nil {
					t.Fatal(err)
				}
				if err := hls.Retime(seg, scales, pass, loop.LoopTicks, uint32(seq)); err != nil {
					t.Fatal(err)
				}
				stream = append(stream, seg...)
			}
			out := filepath.Join(dir, "three.mp4")
			if err := os.WriteFile(out, stream, 0o644); err != nil {
				t.Fatal(err)
			}
			count := func(f string) int {
				b, err := run(ctx, "ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0",
					"-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", f)
				if err != nil {
					t.Fatal(err)
				}
				var c int
				fmt.Sscan(strings.TrimSpace(string(b)), &c)
				return c
			}
			if one, three := count(src), count(out); three != 3*one {
				t.Errorf("three passes have %d frames, one has %d", three, one)
			}
			gap := func(sel string, want float64) {
				b, err := run(ctx, "ffprobe", "-v", "error", "-select_streams", sel, "-show_entries", "frame=pts_time", "-of", "csv=p=0", out)
				if err != nil {
					t.Fatal(err)
				}
				prev := math.NaN()
				for line := range strings.Lines(string(b)) {
					var v float64
					if _, err := fmt.Sscan(strings.Trim(strings.TrimSpace(line), ","), &v); err != nil {
						t.Fatal(err)
					}
					if d := v - prev; math.Abs(d-want) > 0.001 {
						t.Errorf("%s: step of %.4f s at %.3f", sel, d, v)
					}
					prev = v
				}
			}
			gap("v:0", float64(loop.LoopTicks)/hls.SampleRate/float64(count(src)))
			gap("a:0", float64(aacFrame)/hls.SampleRate)
			if name != "whole" {
				return // cut mid-cycle, so its tone is not continuous
			}
			pcm, err := run(ctx, "ffmpeg", "-v", "error", "-i", out, "-vn", "-ac", "1", "-f", "s16le", "-")
			if err != nil {
				t.Fatal(err)
			}
			lo, hi := math.Inf(1), 0.0
			const win = 480 * 2
			for i := win * 10; i+win*10 < len(pcm); i += win {
				var sum float64
				for k := 0; k < win; k += 2 {
					v := float64(int16(binary.LittleEndian.Uint16(pcm[i+k:])))
					sum += v * v
				}
				lo, hi = min(lo, sum), max(hi, sum)
			}
			if lo < hi/2 {
				t.Errorf("tone drops out: window energy %.0f to %.0f", lo, hi)
			}
		})
	}
}

// A player can join at any segment, so each one must carry its own audio. Joining
// the segments, as TestLoopIsSeamless does, hides audio stored in the wrong one.
func TestEverySegmentHasItsAudio(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs ffmpeg")
	}
	ctx, dir := context.Background(), t.TempDir()
	// Long enough that ffmpeg can't buffer a whole pass while it waits for audio.
	src := filepath.Join(t.TempDir(), "long.mp4")
	if err := ffmpeg(ctx, "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=60", "-f", "lavfi", "-i", "sine=440:d=60",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "60", "-pix_fmt", "yuv420p", "-c:a", "aac", src); err != nil {
		t.Fatal(err)
	}
	loop, err := Package(ctx, src, dir, "abcdefgh", "long", func(string, float64) {})
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.ReadFile(filepath.Join(dir, "init.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	one := filepath.Join(t.TempDir(), "one.mp4")
	for i, want := range loop.Segments {
		seg, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("seg-%d.m4s", i)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(one, append(bytes.Clone(init), seg...), 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := run(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "packet=pts_time", "-of", "csv=p=0", one)
		if err != nil {
			t.Fatal(err)
		}
		got := float64(len(strings.Fields(string(b)))) * aacFrame / hls.SampleRate
		if math.Abs(got-want) > 0.1 {
			t.Errorf("segment %d has %.2f s of audio, want %.2f s", i, got, want)
		}
	}
}

func TestProgressWriter(t *testing.T) {
	var got []float64
	w := &progressWriter{total: 10, report: func(done float64) { got = append(got, done) }}
	// ffmpeg's output can arrive split anywhere.
	for _, s := range []string{"frame=1\nout_time_us=N/A\nout_ti", "me_us=2500000\nprogress=continue\nout_time_us=", "11000000\n"} {
		if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatal(n, err)
		}
	}
	if len(got) != 2 || got[0] != 0.25 || got[1] != 1 {
		t.Errorf("got %v, want [0.25 1]", got)
	}
}
