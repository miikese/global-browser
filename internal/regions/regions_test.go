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
	for code, gateway := range map[string]string{"US": "gateway-a", "GB": "gateway-b", "JP": "gateway-c", "ZA": "gateway-d", "NG": "gateway-e", "ES": "webshare-es", "PL": "webshare-pl"} {
		entry, ok := r.Enabled(code)
		if !ok || entry.GatewayID != gateway {
			t.Errorf("incorrect mapping for %s", code)
		}
	}
	copy := r.All()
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
