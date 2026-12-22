package library

import (
	"os"
	"path/filepath"
	"testing"

	"loopcast/internal/hls"
)

func TestOpenClearsOnlyUnfinishedUploads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media", "loopcast")
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	work, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Add(work, &hls.Loop{ID: "abcdefgh", LoopTicks: 48000, Segments: []float64{1}}); err != nil {
		t.Fatal(err)
	}
	stale, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "holiday.mp4") // the share is the user's too
	if err := os.WriteFile(other, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if lib, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("the unfinished upload is still there")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
	if loops, err := lib.List(); err != nil || len(loops) != 1 {
		t.Errorf("loops %v, error %v", loops, err)
	}
}
