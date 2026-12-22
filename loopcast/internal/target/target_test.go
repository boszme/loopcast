package target

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHomeAssistant(t *testing.T) {
	calls := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		calls[r.URL.Path] = b
		w.Write([]byte(`[{"id":"media_player.tv","name":"TV","kind":"chromecast"}]`))
	}))
	defer srv.Close()
	ctx, ha := context.Background(), NewHomeAssistant(srv.URL+"/", "tok")
	d, err := ha.Devices(ctx)
	if err != nil || len(d) != 1 || d[0].Kind != "chromecast" {
		t.Fatal(d, err)
	}
	if err := ha.Play(ctx, d[0], "http://x/a.m3u8", "Fire"); err != nil {
		t.Fatal(err)
	}
	p := calls["/api/services/media_player/play_media"]
	if p["entity_id"] != "media_player.tv" || p["extra"].(map[string]any)["stream_type"] != "LIVE" {
		t.Fatal(p)
	}
	if err := ha.Stop(ctx, d[0]); err != nil || calls["/api/services/media_player/turn_off"] == nil {
		t.Fatal(err, calls)
	}
	if _, err := NewHomeAssistant(srv.URL, "bad").Devices(ctx); err == nil {
		t.Fatal("bad token accepted")
	}
}
