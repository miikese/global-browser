// Package regions loads an immutable registry. Adding a region requires only JSON.
package regions

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type Region struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	GatewayID string   `json:"gateway_id"`
	Timezones []string `json:"timezones"`
}

type Registry struct {
	regions []Region
	byCode  map[string]Region
}

func Load(filename string) (*Registry, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("open regions: %w", err)
	}
	defer f.Close()
	return Decode(f)
}

func Decode(r io.Reader) (*Registry, error) {
	var entries []Region
	d := json.NewDecoder(io.LimitReader(r, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&entries); err != nil {
		return nil, fmt.Errorf("decode regions: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("regions file must contain one JSON array")
	}
	if len(entries) == 0 || len(entries) > 300 {
		return nil, fmt.Errorf("configure between 1 and 300 regions")
	}
	rg := &Registry{regions: entries, byCode: make(map[string]Region)}
	timezones := make(map[string]bool)
	for _, entry := range entries {
		if len(entry.Code) != 2 || entry.Code[0] < 'A' || entry.Code[0] > 'Z' || entry.Code[1] < 'A' || entry.Code[1] > 'Z' {
			return nil, fmt.Errorf("region code must contain two uppercase letters")
		}
		if _, exists := rg.byCode[entry.Code]; exists {
			return nil, fmt.Errorf("duplicate region %s", entry.Code)
		}
		if strings.TrimSpace(entry.Name) == "" || strings.TrimSpace(entry.GatewayID) == "" {
			return nil, fmt.Errorf("region %s requires a name and gateway_id", entry.Code)
		}
		for _, zone := range entry.Timezones {
			if strings.TrimSpace(zone) == "" || timezones[zone] {
				return nil, fmt.Errorf("empty or duplicate timezone in region %s", entry.Code)
			}
			timezones[zone] = true
		}
		rg.byCode[entry.Code] = entry
	}
	return rg, nil
}

func (r *Registry) Enabled(code string) (Region, bool) {
	entry, ok := r.byCode[code]
	entry.Timezones = append([]string(nil), entry.Timezones...)
	return entry, ok && entry.Enabled
}

// All returns copies so callers cannot mutate shared configuration.
func (r *Registry) All() []Region {
	entries := append([]Region(nil), r.regions...)
	for i := range entries {
		entries[i].Timezones = append([]string(nil), entries[i].Timezones...)
	}
	return entries
}
