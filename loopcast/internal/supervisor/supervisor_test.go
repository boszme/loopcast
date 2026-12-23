package supervisor

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type fake map[string]string

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := http.StatusOK, f[r.URL.Path]
	if body == "" || r.Header.Get("Authorization") != "Bearer tok" {
		code, body = http.StatusForbidden, "forbidden"
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestMediaURL(t *testing.T) {
	const (
		wifi     = `{"primary":false,"connected":true,"ipv4":{"address":["10.0.0.7/24"]}}`
		ethernet = `{"primary":true,"connected":true,"ipv4":{"address":["192.168.1.100/24"],"gateway":"192.168.1.1"}}`
		unplug   = `{"primary":true,"connected":false,"ipv4":{"address":["192.168.1.100/24"]}}`
		ipv6     = `{"primary":true,"connected":true,"ipv4":null}`
		port     = `{"8098/tcp":8098}`
	)
	for name, c := range map[string]struct{ interfaces, ports, want string }{
		"primary last":  {wifi + "," + ethernet, port, "http://192.168.1.100:8098"},
		"primary first": {ethernet + "," + wifi, port, "http://192.168.1.100:8098"},
		"primary down":  {unplug + "," + wifi, port, "http://10.0.0.7:8098"},
		"moved port":    {ethernet, `{"8098/tcp":9000}`, "http://192.168.1.100:9000"},
		"port disabled": {ethernet, `{"8098/tcp":null}`, ""},
		"no ports":      {ethernet, `null`, ""},
		"no IPv4":       {ipv6, port, ""},
		"no network":    {"", port, ""},
	} {
		t.Run(name, func(t *testing.T) {
			api := fake{
				"/network/info":     `{"result":"ok","data":{"interfaces":[` + c.interfaces + `]}}`,
				"/addons/self/info": `{"result":"ok","data":{"network":` + c.ports + `}}`,
			}
			s := New("http://supervisor", "tok")
			s.HTTP.Transport = api
			got, err := s.MediaURL(t.Context())
			if got != c.want || (err == nil) != (c.want != "") {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
			clear(api) // a found address is kept for a while, an error is not
			if again, err := s.MediaURL(t.Context()); again != c.want || (err == nil) != (c.want != "") {
				t.Errorf("second call: %q, %v", again, err)
			}
		})
	}
	s := New("http://supervisor", "bad")
	s.HTTP.Transport = fake{"/network/info": "{}"}
	if _, err := s.MediaURL(t.Context()); err == nil {
		t.Error("a refused request gave no error")
	}
}

type recorder struct {
	fake
	sent string
}

func (r *recorder) RoundTrip(q *http.Request) (*http.Response, error) {
	if q.Method == http.MethodPost {
		b, _ := io.ReadAll(q.Body)
		r.sent = q.URL.Path + " " + string(b)
	}
	return r.fake.RoundTrip(q)
}

func TestAnnounce(t *testing.T) {
	api := &recorder{fake: fake{"/addons/self/info": `{"data":{"hostname":"abc-loopcast"}}`, "/discovery": `{"data":{"uuid":"1"}}`}}
	s := New("http://supervisor", "tok")
	s.HTTP.Transport = api
	if uuid, err := s.Announce(t.Context(), 8099, "secret"); err != nil || uuid != "1" {
		t.Fatal(uuid, err)
	}
	if want := `/discovery {"config":{"host":"abc-loopcast","key":"secret","port":8099},"service":"loopcast"}`; api.sent != want {
		t.Errorf("sent %s, want %s", api.sent, want)
	}
	delete(api.fake, "/discovery")
	if _, err := s.Announce(t.Context(), 8099, "secret"); err == nil {
		t.Error("a refused announcement gave no error")
	}
}
