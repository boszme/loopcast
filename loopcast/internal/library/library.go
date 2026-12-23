// Package library stores clips: the original videos, where people can find them,
// and one directory of streaming files per loop, hidden from media browsers.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"loopcast/internal/hls"
)

type Library struct{ dir string }

const (
	streams    = ".streams"
	workPrefix = ".work-"
)

var idRE = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

var ErrNotFound = errors.New("loop not found")

// Open also clears uploads that a crash or restart cut short, and hides the
// streaming files of versions before 0.5.0, which were beside the originals.
func Open(dir string) (*Library, error) {
	l := &Library{dir}
	if err := os.MkdirAll(filepath.Join(dir, streams), 0o755); err != nil {
		return nil, err
	}
	for _, parent := range []string{dir, filepath.Join(dir, streams)} {
		stale, err := filepath.Glob(filepath.Join(parent, workPrefix+"*"))
		for _, d := range stale {
			err = errors.Join(err, os.RemoveAll(d))
		}
		if err != nil {
			return nil, err
		}
	}
	old, err := filepath.Glob(filepath.Join(dir, "*", "loop.json"))
	for _, f := range old {
		if d := filepath.Dir(f); idRE.MatchString(filepath.Base(d)) {
			err = errors.Join(err, os.Rename(d, filepath.Join(dir, streams, filepath.Base(d))))
		}
	}
	return l, err
}

// Path returns the directory of a loop, refusing anything but a plain ID.
func (l *Library) Path(id string) (string, error) {
	if !idRE.MatchString(id) {
		return "", ErrNotFound
	}
	return filepath.Join(l.dir, streams, id), nil
}

func (l *Library) Get(id string) (*hls.Loop, error) {
	dir, err := l.Path(id)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "loop.json"))
	if err != nil {
		return nil, ErrNotFound
	}
	var loop hls.Loop
	if err := json.Unmarshal(b, &loop); err != nil {
		return nil, err
	}
	if loop.LoopTicks == 0 || len(loop.Segments) == 0 {
		return nil, fmt.Errorf("loop %s is damaged", id)
	}
	return &loop, nil
}

func (l *Library) List() ([]*hls.Loop, error) {
	entries, err := os.ReadDir(filepath.Join(l.dir, streams))
	if err != nil {
		return nil, err
	}
	loops := []*hls.Loop{}
	for _, e := range entries {
		if loop, err := l.Get(e.Name()); err == nil {
			loops = append(loops, loop)
		}
	}
	sort.Slice(loops, func(i, j int) bool { return loops[i].Name < loops[j].Name })
	return loops, nil
}

// Add publishes a finished work directory. The rename makes it all-or-nothing.
// The original video at source is kept under a name like fileName.
func (l *Library) Add(work string, loop *hls.Loop, source, fileName string) (err error) {
	dst, err := l.Path(loop.ID)
	if err != nil {
		return err
	}
	if source != "" {
		if loop.Source, err = l.reserve(fileName); err != nil {
			return err
		}
		kept := filepath.Join(l.dir, loop.Source)
		defer func() {
			if err != nil {
				err = errors.Join(err, os.Remove(kept))
			}
		}()
		if err := os.Rename(source, kept); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(loop, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(work, "loop.json"), b, 0o644); err != nil {
		return err
	}
	return os.Rename(work, dst)
}

// Characters that a path or a Windows network share can't have in a name.
var unsafeRE = regexp.MustCompile(`[/\\:*?"<>|\x00-\x1f\x7f]`)

// reserve creates an empty file with an unused name, so that a video already in
// the folder is never overwritten.
func (l *Library) reserve(name string) (string, error) {
	name = strings.Trim(unsafeRE.ReplaceAllString(name, "_"), ". ")
	if name == "" {
		name = "clip"
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		f, err := os.OpenFile(filepath.Join(l.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return name, f.Close()
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		name = fmt.Sprintf("%s (%d)%s", base, n, ext)
	}
}

// Delete removes a loop and the original video that was kept with it.
func (l *Library) Delete(id string) error {
	loop, err := l.Get(id)
	if err != nil {
		return err
	}
	// The file can be edited over the network share, so don't trust its path.
	if s := loop.Source; s != "" && s == filepath.Base(s) && !strings.HasPrefix(s, ".") {
		if err := os.Remove(filepath.Join(l.dir, s)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	dir, _ := l.Path(id)
	return os.RemoveAll(dir)
}

// StateFile is where to remember what is playing.
func (l *Library) StateFile() string { return filepath.Join(l.dir, streams, "playing.json") }

// WorkDir makes a temporary directory on the same filesystem as the library.
func (l *Library) WorkDir() (string, error) {
	return os.MkdirTemp(filepath.Join(l.dir, streams), workPrefix)
}
