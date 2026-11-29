// Package toxi is a small stdlib-only client for the Toxiproxy HTTP API.
package toxi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Client talks to a Toxiproxy server, e.g. http://localhost:8474.
type Client struct {
	URL  string
	HTTP *http.Client
}

// New returns a client for url.
func New(url string) *Client { return &Client{URL: url, HTTP: http.DefaultClient} }

// Proxy is a Toxiproxy proxy definition.
type Proxy struct {
	Name     string `json:"name"`
	Listen   string `json:"listen"`
	Upstream string `json:"upstream"`
	Enabled  bool   `json:"enabled"`
}

// Toxic is a fault attached to a proxy.
// Type is one of latency, bandwidth, slow_close, timeout, reset_peer,
// slicer, limit_data. Stream is "downstream" (default) or "upstream".
type Toxic struct {
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	Stream     string         `json:"stream,omitempty"`
	Toxicity   float64        `json:"toxicity"`
	Attributes map[string]any `json:"attributes"`
}

func (c *Client) do(ctx context.Context, method, path string, body any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("toxiproxy %s %s: %s: %s", method, path, resp.Status, bytes.TrimSpace(msg))
	}
	return nil
}

// Create creates or replaces a proxy.
func (c *Client) Create(ctx context.Context, p Proxy) error {
	_ = c.do(ctx, http.MethodDelete, "/proxies/"+p.Name, nil)
	p.Enabled = true
	return c.do(ctx, http.MethodPost, "/proxies", p)
}

// SetEnabled enables or disables a proxy. Disabled closes all connections
// and refuses new ones, like a hard partition.
func (c *Client) SetEnabled(ctx context.Context, proxy string, enabled bool) error {
	return c.do(ctx, http.MethodPost, "/proxies/"+proxy, map[string]bool{"enabled": enabled})
}

// AddToxic attaches a toxic to a proxy. Toxicity defaults to 1.
func (c *Client) AddToxic(ctx context.Context, proxy string, t Toxic) error {
	if t.Toxicity == 0 {
		t.Toxicity = 1
	}
	if t.Stream == "" {
		t.Stream = "downstream"
	}
	if t.Name == "" {
		t.Name = t.Type + "_" + t.Stream
	}
	return c.do(ctx, http.MethodPost, "/proxies/"+proxy+"/toxics", t)
}

// RemoveToxic removes a toxic by name.
func (c *Client) RemoveToxic(ctx context.Context, proxy, name string) error {
	return c.do(ctx, http.MethodDelete, "/proxies/"+proxy+"/toxics/"+name, nil)
}

// Reset re-enables every proxy and removes every toxic.
func (c *Client) Reset(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/reset", nil)
}

// Latency is a shortcut for a latency toxic of ms milliseconds.
func Latency(ms int) Toxic {
	return Toxic{Name: "latency", Type: "latency", Attributes: map[string]any{"latency": ms}}
}

// ResetPeer closes connections with a TCP RST after timeoutMs.
func ResetPeer(timeoutMs int) Toxic {
	return Toxic{Name: "reset_peer", Type: "reset_peer", Attributes: map[string]any{"timeout": timeoutMs}}
}

// Timeout stops all data and closes the connection after timeoutMs
// (0 means never close: a black hole).
func Timeout(timeoutMs int) Toxic {
	return Toxic{Name: "timeout", Type: "timeout", Attributes: map[string]any{"timeout": timeoutMs}}
}
