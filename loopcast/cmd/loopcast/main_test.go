package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"loopcast/internal/supervisor"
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

type fakeSupervisor struct{ calls chan string }

func (f fakeSupervisor) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"data":{"hostname":"loopcast","uuid":"u1"}}`
	if r.Method != http.MethodGet {
		f.calls <- r.Method + " " + r.URL.Path
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestConnect(t *testing.T) {
	options, file := filepath.Join(t.TempDir(), "options.json"), filepath.Join(t.TempDir(), "integration.json")
	sv := supervisor.New("http://supervisor", "tok")
	api := fakeSupervisor{make(chan string, 9)}
	sv.HTTP.Transport = api
	set := func(on string) string {
		t.Helper()
		if err := os.WriteFile(options, []byte(`{"integration":`+on+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		key, err := connect(sv, options, file)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("never happened: " + what)
			}
		}
	}
	if key := set("false"); key != "" {
		t.Error("a key while it is off")
	}
	key := set("true")
	if len(key) < 20 {
		t.Errorf("weak key %q", key)
	}
	if c := <-api.calls; c != "POST /discovery" {
		t.Error(c)
	}
	until("saving the UUID", func() bool { b, _ := os.ReadFile(file); return strings.Contains(string(b), "u1") })
	if i, err := os.Stat(file); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("others can read the key: %v, %v", i, err)
	}
	if again := set("true"); again != key {
		t.Error("the key changed at a restart")
	}
	<-api.calls
	if key := set("false"); key != "" {
		t.Error("a key after turning it off")
	}
	if c := <-api.calls; c != "DELETE /discovery/u1" {
		t.Error(c)
	}
	until("forgetting the key", func() bool { _, err := os.Stat(file); return os.IsNotExist(err) })
}
