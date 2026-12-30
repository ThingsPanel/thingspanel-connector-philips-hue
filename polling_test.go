package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestPollSnapshotScope(t *testing.T) {
	var reads atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		if r.URL.Path == "/api/denied/lights" {
			http.Error(w, "denied", 403)
			return
		}
		w.Write([]byte(`{"1":{"name":"A","uniqueid":"aa:01","state":{"on":false,"reachable":true}}}`))
	}))
	defer s.Close()
	h := newHandler(sdk.ConnectorInfo{})
	ctx := context.Background()
	cfg := map[string]any{"base_url": s.URL, "api_key": "fixture", pollScopeField: "forged"}
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "a", DeviceConfig: cfg}); err != nil {
		t.Fatal(err)
	}
	bound, _ := h.snapshot()
	if value(bound["a"], pollScopeField) != "" {
		t.Fatal("callback accepted forged scope")
	}
	if err := h.OnConfigUpdate(ctx, sdk.ConfigUpdateRequest{DeviceID: "a", DeviceConfig: cfg}); err != nil {
		t.Fatal(err)
	}
	bound, _ = h.snapshot()
	if value(bound["a"], pollScopeField) != "" {
		t.Fatal("callback update accepted forged scope")
	}
	cache := make(pollSnapshots)
	owner := marshal([]string{"tenant-a", "access-a"})
	for i := 0; i < 30; i++ {
		d, e := cache.devices(ctx, scopedConfig(cfg, owner))
		if e != nil || len(d) != 1 {
			t.Fatalf("%v %v", d, e)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("30 lamps should make 1 full read: %d", reads.Load())
	}
	for _, scope := range []string{marshal([]string{"tenant-b", "access-a"}), marshal([]string{"tenant-a", "access-b"}), "", ""} {
		if _, e := cache.devices(ctx, scopedConfig(cfg, scope)); e != nil {
			t.Fatal(e)
		}
	}
	if reads.Load() != 5 {
		t.Fatalf("scope separation: %d", reads.Load())
	}
	rotated := clone(cfg)
	rotated["api_key"] = "rotated"
	if _, e := cache.devices(ctx, scopedConfig(rotated, owner)); e != nil {
		t.Fatal(e)
	}
	failed := clone(cfg)
	failed["api_key"] = "denied"
	for i := 0; i < 2; i++ {
		if _, e := cache.devices(ctx, scopedConfig(failed, owner)); e == nil {
			t.Fatal("authorization failure accepted")
		}
	}
	if reads.Load() != 7 {
		t.Fatalf("credential separation/failure share: %d", reads.Load())
	}
	if _, e := make(pollSnapshots).devices(ctx, scopedConfig(cfg, owner)); e != nil {
		t.Fatal(e)
	}
	if reads.Load() != 8 {
		t.Fatal("snapshot persisted across passes")
	}
}

func TestLegacyIdentityAddressChangeDocumented(t *testing.T) {
	// Existing recorded device numbers cannot be silently replaced with new formula.
	old := deviceNumber("http://192.0.2.1|aa:01")
	for _, endpoint := range []string{"https://192.0.2.1", "http://192.0.2.2", "http://192.0.2.1/"} {
		if old == deviceNumber(endpoint+"|aa:01") {
			t.Fatal("legacy behavior changed unexpectedly")
		}
	}
}

func TestReconcileAuthoritativeScope(t *testing.T) {
	ctx := context.Background()
	var n atomic.Int32
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Write([]byte(`{"1":{"name":"A","uniqueid":"aa:01","state":{"on":false,"reachable":true}}}`))
	}))
	defer bridge.Close()
	voucher := map[string]any{"base_url": bridge.URL, "api_key": "fixture", pollScopeField: "forged"}
	mk := func(tenant, access string, ids ...string) map[string]any {
		var devs []any
		for _, id := range ids {
			devs = append(devs, map[string]any{"id": id, "protocol_config": map[string]any{"remote_id": "aa:01"}, "voucher": map[string]any{"username": "synthetic-device-token"}})
		}
		return map[string]any{"tenant_id": tenant, "id": access, "voucher": voucher, "devices": devs}
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") == "" {
			t.Error("missing SDK scope request")
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": []any{mk("tenant-a", "access-1", "a", "b"), mk("tenant-b", "access-1", "c"), mk("", "access-2", "d", "e")}})
	}))
	defer api.Close()
	h := newHandler(sdk.ConnectorInfo{})
	client := sdk.NewPlatformClient(sdk.ConnectorInfo{BackendURL: api.URL, ServiceIdentifier: "philips-hue", RuntimeToken: "pri_0123456789abcdef.0123456789abcdef0123456789abcdef0123456789abcdef"}, nil)
	if err := reconcileOnce(ctx, client, h); err != nil {
		t.Fatal(err)
	}
	configs, _ := h.snapshot()
	if len(configs) != 5 {
		t.Fatalf("expected 5 device bindings, got %d", len(configs))
	}
	if value(configs["a"], pollScopeField) != marshal([]string{"tenant-a", "access-1"}) || value(configs["c"], pollScopeField) == value(configs["a"], pollScopeField) || value(configs["d"], pollScopeField) != "" {
		t.Fatal("scope not from owner record")
	}
	cache := make(pollSnapshots)
	for _, cfg := range configs {
		if _, e := cache.devices(ctx, cfg); e != nil {
			t.Fatal(e)
		}
	}
	if n.Load() != 4 {
		t.Fatalf("expected 4 independent full reads, got %d", n.Load())
	}
}
