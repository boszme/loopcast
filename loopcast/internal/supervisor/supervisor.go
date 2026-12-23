// Package supervisor asks the Home Assistant Supervisor where this app can be
// reached, and tells the Loopcast integration through it.
package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// The container port of the media server, as written in config.yaml.
const mediaPort = "8098/tcp"

// Keeps the UI's polling cheap, yet follows a changed DHCP address soon enough.
const cacheFor = time.Minute

type Client struct {
	URL, Token string // e.g. http://supervisor
	HTTP       *http.Client

	mu      sync.Mutex
	media   string
	expires time.Time
}

func New(url, token string) *Client {
	return &Client{URL: url, Token: token, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) get(ctx context.Context, path string, data any) error {
	return c.call(ctx, http.MethodGet, path, nil, data)
}

func (c *Client) call(ctx context.Context, method, path string, body []byte, data any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("supervisor: %s: %s: %.200s", path, res.Status, b)
	}
	return json.Unmarshal(b, &struct {
		Data any `json:"data"`
	}{data})
}

// MediaURL is the address on the LAN where TVs can fetch the streams.
func (c *Client) MediaURL(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.expires) {
		return c.media, nil
	}
	var network struct {
		Interfaces []struct {
			Primary   bool `json:"primary"`
			Connected bool `json:"connected"`
			IPv4      *struct {
				Address []netip.Prefix `json:"address"`
			} `json:"ipv4"`
		} `json:"interfaces"`
	}
	if err := c.get(ctx, "/network/info", &network); err != nil {
		return "", err
	}
	var ip netip.Addr
	for _, i := range network.Interfaces {
		if i.Connected && i.IPv4 != nil && len(i.IPv4.Address) > 0 && (i.Primary || !ip.IsValid()) {
			ip = i.IPv4.Address[0].Addr()
		}
	}
	if !ip.IsValid() {
		return "", errors.New("Home Assistant reports no connected network with an IPv4 address")
	}
	var self struct {
		Network map[string]*uint16 `json:"network"` // null when the user has disabled the port
	}
	if err := c.get(ctx, "/addons/self/info", &self); err != nil {
		return "", err
	}
	port := self.Network[mediaPort]
	if port == nil {
		return "", errors.New("the video port is disabled; turn on 8098/tcp under Network in the app's configuration")
	}
	c.media, c.expires = "http://"+netip.AddrPortFrom(ip, *port).String(), time.Now().Add(cacheFor)
	return c.media, nil
}

// Announce lets Home Assistant offer to set up the Loopcast integration. Only
// Home Assistant gets the key. The Supervisor ignores a repeated announcement,
// and gives the same UUID.
func (c *Client) Announce(ctx context.Context, port int, key string) (uuid string, err error) {
	var self struct {
		Hostname string `json:"hostname"` // on Home Assistant's internal network
	}
	if err := c.get(ctx, "/addons/self/info", &self); err != nil {
		return "", err
	}
	if self.Hostname == "" {
		return "", errors.New("the Supervisor gave no hostname")
	}
	body, err := json.Marshal(map[string]any{
		"service": "loopcast", // also under discovery in config.yaml
		"config":  map[string]any{"host": self.Hostname, "port": port, "key": key},
	})
	if err != nil {
		return "", err
	}
	var sent struct {
		UUID string `json:"uuid"`
	}
	err = c.call(ctx, http.MethodPost, "/discovery", body, &sent)
	return sent.UUID, err
}

// Withdraw takes back an announcement.
func (c *Client) Withdraw(ctx context.Context, uuid string) error {
	return c.call(ctx, http.MethodDelete, "/discovery/"+uuid, nil, &struct{}{})
}
