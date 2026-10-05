package regions

import (
	"strings"
	"testing"
)

func TestConfiguration(t *testing.T) {
	r, err := Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.All()) != 13 {
		t.Fatalf("expected 13 example regions, got %d", len(r.All()))
	}
	for code, gateway := range map[string]string{"US": "gateway-a", "GB": "gateway-b", "DE": "mock-de", "JP": "gateway-c", "ES": "webshare-es"} {
		entry, ok := r.Enabled(code)
		if !ok || entry.GatewayID != gateway {
			t.Errorf("incorrect mapping for %s", code)
		}
	}
	copy := r.All()
	var active []string
	for _, entry := range copy {
		if entry.Enabled {
			active = append(active, entry.Code)
		}
	}
	if strings.Join(active, ",") != "US,GB,DE,ES,JP" {
		t.Fatalf("unexpected active regions: %v", active)
	}
	copy[0].Timezones[0] = "changed"
	if r.All()[0].Timezones[0] == "changed" {
		t.Fatal("All exposes mutable registry state")
	}
}

func TestInvalidConfiguration(t *testing.T) {
	valid := `{"code":"US","name":"United States","enabled":true,"gateway_id":"mock-us","timezones":["America/New_York"]}`
	for _, raw := range []string{"[]", "null", "{}", "[", "[" + valid + "," + valid + "]", "[" + valid + "] {}",
		`[{"code":"us","name":"US","gateway_id":"mock"}]`,
		`[{"code":"US","name":"US"}]`,
		`[{"code":"US","name":"US","gateway_id":"mock","typo":true}]`,
		`[{"code":"US","name":"US","gateway_id":"mock","timezones":["x","x"]}]`,
	} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Errorf("accepted invalid configuration: %s", raw)
		}
	}
}

func TestDisabledRegion(t *testing.T) {
	r, err := Decode(strings.NewReader(`[{"code":"US","name":"US","enabled":false,"gateway_id":"mock"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Enabled("US"); ok {
		t.Fatal("disabled region is selectable")
	}
	if _, ok := r.Enabled("XX"); ok {
		t.Fatal("unknown region is selectable")
	}
}
