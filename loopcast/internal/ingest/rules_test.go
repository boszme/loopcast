package ingest

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

// Copying a clip with rare keyframes would give segments too long to play well.
func TestRareKeyframesAreReencoded(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs ffmpeg")
	}
	for gop, want := range map[string]bool{"30": true, "360": false} { // 1 s and 12 s
		src := filepath.Join(t.TempDir(), "clip.mp4")
		if err := ffmpeg(context.Background(), "-f", "lavfi", "-i", "testsrc2=s=160x90:r=30:d=25", "-c:v", "libx264", "-preset", "ultrafast",
			"-g", gop, "-keyint_min", gop, "-sc_threshold", "0", "-pix_fmt", "yuv420p", src); err != nil {
			t.Fatal(err)
		}
		if _, clean, err := inspect(context.Background(), src); err != nil || clean != want {
			t.Errorf("keyframe every %s frames: can copy %v, want %v, error %v", gop, clean, want, err)
		}
	}
}
