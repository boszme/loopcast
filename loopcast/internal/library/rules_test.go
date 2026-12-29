package library

import (
	"path/filepath"
	"testing"
)

// Unlike "../holiday.mp4", this path doesn't start with a dot.
func TestDeleteStaysInFolderFromSubfolder(t *testing.T) {
	root := t.TempDir()
	lib := open(t, filepath.Join(root, "loopcast"))
	outside := filepath.Join(root, "holiday.mp4")
	write(t, outside, "")
	add(t, lib, "abcdefgh", "a.mp4")
	path, _ := lib.Path("abcdefgh")
	write(t, filepath.Join(path, "loop.json"), `{"loop_ticks":48000,"segments":[1],"source":"x/../../holiday.mp4"}`)
	if err := lib.Delete("abcdefgh"); err != nil {
		t.Fatal(err)
	}
	if !exists(t, outside) {
		t.Error("deleted a file outside the folder")
	}
}
