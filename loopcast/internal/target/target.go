// Package target starts and stops playback on TVs.
package target

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // "chromecast" or "appletv"

	// What Home Assistant says it is doing
	State   string `json:"state"`
	App     string `json:"app"`
	Content string `json:"content"`
}

// Backend is the seam between streaming and casting. Home Assistant is the first
// implementation; a native Cast sender and an AirPlay sidecar can follow.
type Backend interface {
	Devices(ctx context.Context) ([]Device, error)
	Play(ctx context.Context, d Device, url, title string) error
	Stop(ctx context.Context, d Device) error
}

// HomeAssistant casts through Home Assistant's own integrations.
type HomeAssistant struct {
	URL, Token string // e.g. http://supervisor/core
	Client     *http.Client
}

func NewHomeAssistant(url, token string) *HomeAssistant {
	return &HomeAssistant{strings.TrimRight(url, "/"), token, &http.Client{Timeout: 30 * time.Second}}
}

func (h *HomeAssistant) post(ctx context.Context, path string, body any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+h.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := h.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("home assistant: %s: %.200s", res.Status, out)
	}
	return out, nil
}

const devicesTemplate = `{% set ns = namespace(d=[]) %}` +
	`{% for i, k in [('cast', 'chromecast'), ('apple_tv', 'appletv')] %}` +
	`{% for e in integration_entities(i) if e.startswith('media_player.') %}` +
	`{% set ns.d = ns.d + [{'id': e, 'name': state_attr(e, 'friendly_name') or e, 'kind': k, 'state': states(e), ` +
	`'app': (state_attr(e, 'app_id') or '') | string, 'content': (state_attr(e, 'media_content_id') or '') | string}] %}` +
	`{% endfor %}{% endfor %}{{ ns.d | to_json }}`

func (h *HomeAssistant) Devices(ctx context.Context) ([]Device, error) {
	out, err := h.post(ctx, "/api/template", map[string]string{"template": devicesTemplate})
	if err != nil {
		return nil, err
	}
	d := []Device{}
	return d, json.Unmarshal(out, &d)
}

func (h *HomeAssistant) Play(ctx context.Context, d Device, url, title string) error {
	body := map[string]any{"entity_id": d.ID, "media_content_id": url, "media_content_type": "video"}
	if d.Kind == "chromecast" {
		body["media_content_type"] = "application/x-mpegURL"
		// Without the segment format hint, the receiver assumes MPEG-TS.
		body["extra"] = map[string]any{
			"stream_type": "LIVE",
			"media_info":  map[string]string{"hlsSegmentFormat": "fmp4", "hlsVideoSegmentFormat": "fmp4"},
			"metadata":    map[string]any{"metadataType": 0, "title": title},
		}
	}
	_, err := h.post(ctx, "/api/services/media_player/play_media", body)
	return err
}

func (h *HomeAssistant) Stop(ctx context.Context, d Device) error {
	service := "turn_off" // closes the receiver app, so the TV returns to its home screen
	if d.Kind == "appletv" {
		service = "media_stop" // turn_off would put the whole box to sleep
	}
	_, err := h.post(ctx, "/api/services/media_player/"+service, map[string]string{"entity_id": d.ID})
	return err
}
