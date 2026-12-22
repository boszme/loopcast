package library

import (
	"os"
	"path/filepath"
	"testing"

	"loopcast/internal/hls"
)

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, dir string) *Library {
	t.Helper()
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// add publishes a loop with an original video, and returns the name it was given.
func add(t *testing.T, lib *Library, id, fileName string) string {
	t.Helper()
	work, err := lib.WorkDir()
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(work, "source")
	write(t, src, id)
	loop := &hls.Loop{ID: id, LoopTicks: 48000, Segments: []float64{1}}
	if err := lib.Add(work, loop, src, fileName); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(lib.dir, loop.Source)); err != nil || string(b) != id {
		t.Fatalf("original %q holds %q, error %v", loop.Source, b, err)
	}
	return loop.Source
}

func TestOriginals(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media", "loopcast")
	lib := open(t, dir)
	mine := filepath.Join(dir, "Fire.mp4")
	write(t, mine, "the user's own video")

	for i, c := range []struct{ file, want string }{
		{"Fire.mp4", "Fire (2).mp4"},
		{"Fire.mp4", "Fire (3).mp4"},
		{"../../etc/a:b.mp4", "_.._etc_a_b.mp4"},
		{".hidden.mp4", "hidden.mp4"},
		{"...", "clip"},
		{"Tűz és víz.mkv", "Tűz és víz.mkv"},
	} {
		id := "abcdefg" + string(rune('a'+i))
		if got := add(t, lib, id, c.file); got != c.want {
			t.Errorf("%q was kept as %q, want %q", c.file, got, c.want)
		}
		if err := lib.Delete(id); i > 0 && (err != nil || exists(t, filepath.Join(dir, c.want))) {
			t.Errorf("%q is still there after deleting, error %v", c.want, err)
		} else if i == 0 {
			add(t, lib, id, c.file) // so that the next one finds the name taken
		}
	}
	if b, _ := os.ReadFile(mine); string(b) != "the user's own video" {
		t.Errorf("the user's own video now holds %q", b)
	}
}

func TestDeleteStaysInFolder(t *testing.T) {
	root := t.TempDir()
	lib := open(t, filepath.Join(root, "loopcast"))
	outside := filepath.Join(root, "holiday.mp4")
	write(t, outside, "")
	add(t, lib, "abcdefgh", "a.mp4")
	path, _ := lib.Path("abcdefgh")
	write(t, filepath.Join(path, "loop.json"), `{"loop_ticks":48000,"segments":[1],"source":"../holiday.mp4"}`)
	if err := lib.Delete("abcdefgh"); err != nil {
		t.Fatal(err)
	}
	if !exists(t, outside) {
		t.Error("deleted a file outside the folder")
	}
}

// Versions before 0.5.0 kept streaming files beside the originals.
func TestOpenTidiesUp(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"abcdefgh", ".work-1", "holidays", ".streams/.work-2"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "abcdefgh", "loop.json"), `{"id":"abcdefgh","loop_ticks":48000,"segments":[1]}`)
	write(t, filepath.Join(dir, "holidays", "beach.mp4"), "")
	open(t, dir)
	lib := open(t, dir) // twice, as after a restart
	if loops, err := lib.List(); err != nil || len(loops) != 1 || loops[0].ID != "abcdefgh" {
		t.Errorf("loops %v, error %v", loops, err)
	}
	for path, want := range map[string]bool{"abcdefgh": false, ".work-1": false, ".streams/.work-2": false, "holidays/beach.mp4": true} {
		if exists(t, filepath.Join(dir, path)) != want {
			t.Errorf("%s: exists should be %v", path, want)
		}
	}
	if err := lib.Delete("abcdefgh"); err != nil { // has no original
		t.Error(err)
	}
}
