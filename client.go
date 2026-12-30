package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const connectorID = "philips-hue"

type serviceClient struct {
	endpoint, key string
	http          *http.Client
}

var keyPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

func newServiceClient(cfg map[string]any) (*serviceClient, error) {
	u, e := safeEndpoint(value(cfg, "base_url"), "http", "https")
	if e != nil {
		return nil, e
	}
	key := value(cfg, "api_key")
	if !keyPattern.MatchString(key) {
		return nil, errors.New("existing authorized Hue application key required")
	}
	return &serviceClient{strings.TrimRight(u.String(), "/"), key, &http.Client{Transport: &http.Transport{DialContext: allowDial, DisableKeepAlives: true}, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

type light struct {
	Name     string
	UniqueID string
	State    struct {
		On        *bool
		Reachable *bool
		Bri       *int
		Ct        *int
		Hue       *int
		Sat       *int
	}
}

func (c *serviceClient) devices(ctx context.Context) ([]remoteDevice, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"/api/"+c.key+"/lights", nil)
	if e != nil {
		return nil, errors.New("invalid Hue request")
	}
	resp, e := c.http.Do(req)
	if e != nil {
		return nil, errors.New("Hue request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("Hue service rejected request")
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil || len(b) >= 2<<20 {
		return nil, errors.New("Hue response too large")
	}
	var lights map[string]light
	if json.Unmarshal(b, &lights) != nil || lights == nil || len(lights) > 512 {
		return nil, errors.New("invalid Hue light list or bridge authorization")
	}
	out := []remoteDevice{}
	seen := map[string]bool{}
	for _, l := range lights {
		id := strings.ToLower(strings.TrimSpace(l.UniqueID))
		if id == "" || len(id) > 128 || seen[id] || l.State.On == nil || l.State.Reachable == nil {
			return nil, errors.New("invalid/duplicate light identity or state")
		}
		seen[id] = true
		v := map[string]any{"on": *l.State.On, "reachable": *l.State.Reachable}
		if p := l.State.Bri; p != nil && *p >= 0 && *p <= 254 {
			v["brightness_raw"] = *p
			v["brightness_pct"] = float64(*p) * 100 / 254
		}
		if p := l.State.Ct; p != nil && *p > 0 && *p <= 1000 {
			v["color_temperature_mired"] = *p
		}
		if p := l.State.Hue; p != nil && *p >= 0 && *p <= 65535 {
			v["hue_raw"] = *p
		}
		if p := l.State.Sat; p != nil && *p >= 0 && *p <= 254 {
			v["saturation_raw"] = *p
		}
		out = append(out, remoteDevice{id, l.Name, "light", v, time.Now()})
	}
	return out, nil
}

// A fresh cache for one telemetry pass. A missing authoritative scope never
// shares requests, even for identical URLs and keys. Failures are cached only
// for this pass; they never become stale successful telemetry.
type pollKey struct{ scope, endpoint, key string }
type pollResult struct {
	devices []remoteDevice
	err     error
}
type pollSnapshots map[pollKey]pollResult

func (p pollSnapshots) devices(ctx context.Context, cfg map[string]any) ([]remoteDevice, error) {
	c, err := newServiceClient(cfg)
	if err != nil {
		return nil, err
	}
	scope := value(cfg, pollScopeField)
	if scope == "" {
		return c.devices(ctx)
	}
	k := pollKey{scope, c.endpoint, c.key}
	if r, ok := p[k]; ok {
		return r.devices, r.err
	}
	d, err := c.devices(ctx)
	p[k] = pollResult{d, err}
	return d, err
}
