package main

import (
	"context"
	"encoding/json"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscovery(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/fixture/lights" {
			t.Error("wrong endpoint")
		}
		_, _ = w.Write([]byte(`{"1":{"name":"A","uniqueid":"aa:01","state":{"on":false,"reachable":true,"bri":127}},"2":{"name":"B","uniqueid":"aa:02","state":{"on":true,"reachable":true,"ct":300}}}`))
	}))
	defer s.Close()
	h := newHandler(sdk.ConnectorInfo{})
	b, _ := json.Marshal(map[string]any{"base_url": s.URL, "api_key": "fixture"})
	x, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: string(b), Page: 1, PageSize: 1})
	if e != nil || x.Total != 2 || len(x.List) != 1 {
		t.Fatalf("%#v %v", x, e)
	}
	c, e := newServiceClient(map[string]any{"base_url": s.URL, "api_key": "fixture"})
	if e != nil {
		t.Fatal(e)
	}
	d, e := c.devices(context.Background())
	if e != nil || len(d) != 2 {
		t.Fatal(e)
	}
	for _, v := range d {
		if v.ID == "aa:01" && (v.Values["on"] != false || v.Values["brightness_pct"] != float64(50)) {
			t.Fatalf("%v", v)
		}
	}
}
func TestHueReject(t *testing.T) {
	for _, b := range []string{`[{"error":{"type":1}}]`, `{"1":{"state":{"on":true}}}`, `{"1":{"uniqueid":"x","state":{"on":true,"reachable":true}},"2":{"uniqueid":"x","state":{"on":true,"reachable":true}}}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(b)) }))
		c, _ := newServiceClient(map[string]any{"base_url": s.URL, "api_key": "fixture"})
		if _, e := c.devices(context.Background()); e == nil {
			t.Fatal("accepted invalid response")
		}
		s.Close()
	}
	if _, e := newServiceClient(map[string]any{"base_url": "http://example.invalid", "api_key": "../x"}); e == nil {
		t.Fatal("bad key")
	}
}
