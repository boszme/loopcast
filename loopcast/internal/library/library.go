// Package library stores packaged loops, one directory per loop.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"loopcast/internal/hls"
)

type Library struct{ dir string }

const workPrefix = ".work-"

var idRE = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

var ErrNotFound = errors.New("loop not found")

// Open also clears uploads that a crash or restart cut short.
func Open(dir string) (*Library, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	stale, err := filepath.Glob(filepath.Join(dir, workPrefix+"*"))
	for _, d := range stale {
		err = errors.Join(err, os.RemoveAll(d))
	}
	return &Library{dir}, err
}

// Path returns the directory of a loop, refusing anything but a plain ID.
func (l *Library) Path(id string) (string, error) {
	if !idRE.MatchString(id) {
		return "", ErrNotFound
	}
	return filepath.Join(l.dir, id), nil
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
	entries, err := os.ReadDir(l.dir)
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
func (l *Library) Add(work string, loop *hls.Loop) error {
	dst, err := l.Path(loop.ID)
	if err != nil {
		return err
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

func (l *Library) Delete(id string) error {
	if _, err := l.Get(id); err != nil {
		return err
	}
	dir, _ := l.Path(id)
	return os.RemoveAll(dir)
}

// WorkDir makes a temporary directory on the same filesystem as the library.
func (l *Library) WorkDir() (string, error) { return os.MkdirTemp(l.dir, workPrefix) }
