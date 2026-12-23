// Package ingest packages an uploaded clip once, so playback needs no encoding.
package ingest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"loopcast/internal/hls"
)

const (
	aacFrame       = 1024
	maxKeyframeGap = 10.0      // seconds; above this we re-encode to get usable segments
	maxStretch     = 10 * 60.0 // seconds; longer clips are trimmed, to bound memory
)

type probe struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		PixFmt    string `json:"pix_fmt"`
	} `json:"streams"`
}

// Progress is told what Package is doing. done runs from 0 to 1, or is Unknown.
type Progress func(step string, done float64)

const Unknown = -1.0

// progressWriter reads what ffmpeg writes for "-progress".
type progressWriter struct {
	line   []byte
	total  float64 // seconds of output expected
	report func(done float64)
}

func (w *progressWriter) Write(b []byte) (int, error) {
	w.line = append(w.line, b...)
	for {
		line, rest, ok := bytes.Cut(w.line, []byte("\n"))
		if !ok {
			return len(b), nil
		}
		w.line = rest
		v, ok := strings.CutPrefix(strings.TrimSpace(string(line)), "out_time_us=")
		if !ok {
			continue
		}
		// The value is N/A until the first frame is out.
		if us, err := strconv.ParseFloat(v, 64); err == nil {
			w.report(min(max(us/1e6/w.total, 0), 1))
		}
	}
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := runTo(ctx, &out, name, args...)
	return out.Bytes(), err
}

func runTo(ctx context.Context, out io.Writer, name string, args ...string) error {
	var errb bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 500 {
			msg = msg[len(msg)-500:]
		}
		return fmt.Errorf("%s: %w: %s", name, err, msg)
	}
	return nil
}

func ffmpeg(ctx context.Context, args ...string) error {
	_, err := run(ctx, "ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...)
	return err
}

// Package writes init.mp4 and seg-N.m4s for src into dir.
//
// The loop is made to last exactly M AAC frames. Video timestamps and audio are
// stretched to match, by at most half an AAC frame (11 ms) over the whole clip.
func Package(ctx context.Context, src, dir, id, name string, progress Progress) (*hls.Loop, error) {
	progress("Checking the clip", Unknown)
	raw, err := run(ctx, "ffprobe", "-v", "error", "-show_streams", "-of", "json", src)
	if err != nil {
		return nil, err
	}
	var p probe
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	var hasVideo, hasAudio, canCopy bool
	for _, s := range p.Streams {
		switch {
		case s.CodecType == "video" && !hasVideo:
			hasVideo = true
			canCopy = s.CodecName == "h264" && (s.PixFmt == "yuv420p" || s.PixFmt == "yuvj420p")
		case s.CodecType == "audio":
			hasAudio = true
		}
	}
	if !hasVideo {
		return nil, errors.New("this file has no video")
	}
	dur, clean, err := inspect(ctx, src)
	if err != nil {
		return nil, err
	}
	canCopy = canCopy && clean
	if dur < 1 {
		return nil, errors.New("need a video of at least one second")
	}
	frames := math.Round(dur * hls.SampleRate / aacFrame)
	ticks := uint64(frames) * aacFrame
	loopSec := float64(ticks) / hls.SampleRate

	tmp, err := os.MkdirTemp(dir, "tmp-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	// Video: same frames, timestamps scaled to the loop length.
	video := filepath.Join(tmp, "v.mp4")
	step := "Converting the video"
	args := []string{"-nostdin", "-v", "error", "-y", "-nostats", "-progress", "pipe:1", "-itsscale", strconv.FormatFloat(loopSec/dur, 'f', 12, 64), "-i", src, "-map", "0:v:0"}
	if canCopy {
		step = "Copying the video"
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
			"-force_key_frames", "expr:gte(t,n_forced*4)", "-sc_threshold", "0")
	}
	progress(step, 0)
	pw := &progressWriter{total: loopSec, report: func(done float64) { progress(step, done) }}
	if err := runTo(ctx, pw, "ffmpeg", append(args, "-video_track_timescale", "48000", video)...); err != nil {
		return nil, err
	}

	progress("Preparing the sound", Unknown)

	pcm := filepath.Join(tmp, "a.pcm")
	if err := writePCM(ctx, src, pcm, hasAudio, dur, ticks); err != nil {
		return nil, err
	}

	// Encode three passes and keep the middle one: its first frame was encoded
	// after the loop's own tail, so there is no encoder priming at the seam.
	bsf := fmt.Sprintf(`noise=drop=lt(pts\,%d)+gte(pts\,%d),setts=ts=TS-%d`, ticks, 2*ticks, ticks)
	audio := filepath.Join(tmp, "a.mp4")
	if err := ffmpeg(ctx, "-stream_loop", "2", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", pcm,
		"-c:a", "aac", "-b:a", "160k", audio); err != nil {
		return nil, err
	}
	progress("Cutting it into segments", Unknown)
	// Trim in a separate step. Dropping the first pass while segmenting would hold
	// audio back, and leave the early segments without any.
	middle := filepath.Join(tmp, "m.mp4")
	if err := ffmpeg(ctx, "-i", audio, "-c", "copy", "-bsf:a", bsf, middle); err != nil {
		return nil, err
	}
	if err := ffmpeg(ctx, "-i", video, "-i", middle, "-map", "0:v:0", "-map", "1:a:0", "-c", "copy",
		"-f", "hls", "-hls_segment_type", "fmp4", "-hls_time", "4", "-hls_playlist_type", "vod",
		"-hls_fmp4_init_filename", "init.mp4", "-hls_segment_filename", filepath.Join(dir, "seg-%d.m4s"),
		filepath.Join(tmp, "p.m3u8")); err != nil {
		return nil, err
	}
	// ffmpeg places the init segment beside the playlist.
	if err := os.Rename(filepath.Join(tmp, "init.mp4"), filepath.Join(dir, "init.mp4")); err != nil {
		return nil, err
	}
	segs, err := durations(filepath.Join(tmp, "p.m3u8"), loopSec)
	if err != nil {
		return nil, err
	}
	return &hls.Loop{ID: id, Name: name, Epoch: time.Now().UTC().Truncate(time.Second), LoopTicks: ticks, Segments: segs}, nil
}

// Poster is the picture of a loop, beside its segments.
const Poster = "poster.jpg"

// MakePoster takes a picture from the packaged video, so it also works for loops
// whose original wasn't kept.
func MakePoster(ctx context.Context, dir string) error {
	src := "concat:" + filepath.Join(dir, "init.mp4") + "|" + filepath.Join(dir, "seg-0.m4s")
	return ffmpeg(ctx, "-i", src, "-an", "-vf", "thumbnail=30,scale=640:360:force_original_aspect_ratio=increase,crop=640:360",
		"-frames:v", "1", "-update", "1", "-q:v", "4", filepath.Join(dir, Poster))
}

// inspect measures the video from its frames, because container durations can be
// off by a frame, and reports whether it can be segmented without re-encoding.
func inspect(ctx context.Context, src string) (dur float64, clean bool, err error) {
	out, err := run(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", src)
	if err != nil {
		return 0, false, err
	}
	clean = true
	first, last, prevKey, n := math.Inf(1), math.Inf(-1), 0.0, 0
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 2 {
			continue
		}
		if strings.Contains(f[1], "D") {
			clean = false // hidden by an edit list, which copying would undo
			continue
		}
		t, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			return 0, false, errors.New("video has frames without timestamps")
		}
		key := strings.HasPrefix(f[1], "K")
		if n == 0 {
			clean, prevKey = clean && key, t
		}
		if key {
			clean, prevKey = clean && t-prevKey <= maxKeyframeGap, t
		}
		first, last, n = min(first, t), max(last, t), n+1
	}
	if n < 2 {
		return 0, false, errors.New("video has fewer than two frames")
	}
	return (last - first) * float64(n) / float64(n-1), clean && last-prevKey <= maxKeyframeGap, nil
}

// writePCM writes exactly ticks stereo samples.
func writePCM(ctx context.Context, src, dst string, hasAudio bool, dur float64, ticks uint64) error {
	if !hasAudio {
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		return errors.Join(f.Truncate(int64(ticks)*4), f.Close())
	}
	raw := dst + ".raw"
	// First make it exactly as long as the video.
	n := int64(math.Round(dur * hls.SampleRate))
	if dur > maxStretch {
		n = int64(ticks)
	}
	if err := ffmpeg(ctx, "-i", src, "-map", "0:a:0", "-ac", "2",
		"-af", fmt.Sprintf("aresample=48000,apad=whole_len=%d,atrim=end_sample=%d", n, n), "-f", "s16le", raw); err != nil {
		return err
	}
	if n == int64(ticks) {
		return os.Rename(raw, dst)
	}
	in, err := os.ReadFile(raw)
	if err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	err = stretch(w, in, int(ticks))
	return errors.Join(err, w.Flush(), f.Close(), os.Remove(raw))
}

// stretch resamples interleaved stereo s16 to n samples with a cubic kernel that
// wraps round the ends, so a clip that looped cleanly still does.
func stretch(w io.Writer, in []byte, n int) error {
	m := len(in) / 4
	if m == 0 {
		return errors.New("audio track is empty")
	}
	at := func(i, ch int) float64 {
		i = (i%m + m) % m
		return float64(int16(binary.LittleEndian.Uint16(in[i*4+ch*2:])))
	}
	var out [4]byte
	for k := range n {
		pos := float64(k) * float64(m) / float64(n)
		i := int(pos)
		x := pos - float64(i)
		for ch := range 2 {
			a, b, c, d := at(i-1, ch), at(i, ch), at(i+1, ch), at(i+2, ch)
			v := b + x/2*(c-a+x*(2*a-5*b+4*c-d+x*(3*(b-c)+d-a)))
			v = min(max(math.Round(v), math.MinInt16), math.MaxInt16)
			binary.LittleEndian.PutUint16(out[ch*2:], uint16(int16(v)))
		}
		if _, err := w.Write(out[:]); err != nil {
			return err
		}
	}
	return nil
}

func durations(playlist string, loopSec float64) ([]float64, error) {
	b, err := os.ReadFile(playlist)
	if err != nil {
		return nil, err
	}
	var segs []float64
	var sum float64
	for line := range strings.Lines(string(b)) {
		v, ok := strings.CutPrefix(strings.TrimSpace(line), "#EXTINF:")
		if !ok {
			continue
		}
		d, err := strconv.ParseFloat(strings.TrimSuffix(v, ","), 64)
		if err != nil {
			return nil, err
		}
		segs = append(segs, d)
		sum += d
	}
	if len(segs) == 0 || math.Abs(sum-loopSec) > 0.1 {
		return nil, fmt.Errorf("packaged %.3f s, expected %.3f s", sum, loopSec)
	}
	segs[len(segs)-1] += loopSec - sum
	return segs, nil
}
