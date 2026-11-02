// Package purge clears pages from Cloudflare's edge cache by cache tag.
//
// The site tags every response it lets Cloudflare cache (frontend/src/lib/cache.ts);
// the publisher purges "html" after a publish or deploy, so readers never
// wait out the edge TTL for a change. Hashed CSS, JS and images keep their
// cached copies: their URLs change whenever their contents do.
package purge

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

// HTML is the tag on every page, the RSS feed and the sitemap.
const HTML = "html"

// Client purges one zone with a token that can do nothing else.
type Client struct {
	ZoneID string
	Token  string
	// BaseURL is Cloudflare's API root; tests point it at a fake server.
	BaseURL string
	HTTP    *http.Client
}

// New returns a client for the real Cloudflare API.
func New(zoneID, token string) *Client {
	return &Client{
		ZoneID:  zoneID,
		Token:   token,
		BaseURL: "https://api.cloudflare.com/client/v4",
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Tags purges every cached response carrying any of tags.
func (c *Client) Tags(ctx context.Context, tags ...string) error {
	body, err := json.Marshal(map[string][]string{"tags": tags})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/zones/"+c.ZoneID+"/purge_cache", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	var out struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("purge: HTTP %d: unexpected response %.200q", res.StatusCode, raw)
	}
	if res.StatusCode/100 == 2 && out.Success {
		return nil
	}
	msgs := make([]string, 0, len(out.Errors))
	for _, e := range out.Errors {
		msgs = append(msgs, fmt.Sprintf("%d %s", e.Code, e.Message))
	}
	if len(msgs) == 0 {
		return fmt.Errorf("purge: HTTP %d", res.StatusCode)
	}
	return fmt.Errorf("purge: HTTP %d: %s", res.StatusCode, strings.Join(msgs, "; "))
}
