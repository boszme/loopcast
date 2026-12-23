package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResumeWithin(t *testing.T) {
	for _, c := range []struct {
		options, env string
		want         time.Duration
		fails        bool
	}{
		{"", "", 0, false}, // no file
		{"{}", "", 0, false},
		{`{"resume":true}`, "", 15 * time.Minute, false},
		{`{"resume":true,"resume_minutes":60}`, "", time.Hour, false},
		{`{"resume":false,"resume_minutes":60}`, "", 0, false},
		{"", "30", 30 * time.Minute, false},
		{"", "0", 0, false},
		{"", "soon", 0, true},
		{"{", "", 0, true},
	} {
		file := filepath.Join(t.TempDir(), "options.json")
		if c.options != "" {
			if err := os.WriteFile(file, []byte(c.options), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("LOOPCAST_RESUME_MINUTES", c.env)
		if got, err := resumeWithin(file); got != c.want || (err != nil) != c.fails {
			t.Errorf("options %q, environment %q: got %v, %v", c.options, c.env, got, err)
		}
	}
}
