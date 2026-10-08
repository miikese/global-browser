package accounts

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPreferencesPersistAndStayAccountScoped(t *testing.T) {
	s, _ := businessStore(t)
	first, password := signupUser(t, s, "preferences-first@example.com")
	second, _ := signupUser(t, s, "preferences-second@example.com")
	defaults, err := s.Preferences(first.ID)
	if err != nil || !reflect.DeepEqual(defaults, DefaultPreferences()) {
		t.Fatal("new account defaults", err)
	}
	input := Preferences{Theme: "dark", Currency: "USD", DefaultRegion: "GB", ReducedMotion: true, CompactMode: true,
		Destinations: []Destination{{Name: " Docs ", URL: "https://EXAMPLE.com/docs", Region: "US"}}}
	saved, err := s.SavePreferences(first.ID, input)
	if err != nil || saved.Destinations[0].Name != "Docs" || saved.Destinations[0].URL != "https://example.com/docs" {
		t.Fatal("save and normalization", err)
	}
	other, err := s.Preferences(second.ID)
	if err != nil || !reflect.DeepEqual(other, DefaultPreferences()) {
		t.Fatal("preferences leaked across accounts", err)
	}
	dir := s.dir
	s.Close()
	reopened, err := Open(dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err := reopened.Preferences(first.ID)
	if err != nil || !reflect.DeepEqual(saved, loaded) {
		t.Fatal("preferences did not survive restart", err)
	}
	if _, _, err = reopened.Login(first.Email, password); err != nil {
		t.Fatal("migration altered login credentials", err)
	}
}

func TestInvalidPreferencesDoNotMutateSavedState(t *testing.T) {
	s, owner := businessStore(t)
	good := DefaultPreferences()
	good.Theme = "dark"
	if _, err := s.SavePreferences(owner.ID, good); err != nil {
		t.Fatal(err)
	}
	variants := []Preferences{}
	for _, change := range []func(*Preferences){
		func(p *Preferences) { p.Theme = "unsafe" },
		func(p *Preferences) { p.Currency = "EUR" },
		func(p *Preferences) { p.DefaultRegion = "USA" },
		func(p *Preferences) { p.Destinations = make([]Destination, 9) },
	} {
		input := DefaultPreferences()
		change(&input)
		variants = append(variants, input)
	}
	for _, destination := range []Destination{
		{Name: "", URL: "https://example.com"},
		{Name: strings.Repeat("a", 61), URL: "https://example.com"},
		{Name: "Name\nwith control", URL: "https://example.com"},
		{Name: "Bad", URL: "javascript:alert(1)"},
		{Name: "Bad", URL: "file:///etc/passwd"},
		{Name: "Bad", URL: "https://username:password@example.com"},
		{Name: "Bad", URL: "https://example.com:8443"},
		{Name: "Bad", URL: "https://example.com", Region: "gb"},
	} {
		input := DefaultPreferences()
		input.Destinations = []Destination{destination}
		variants = append(variants, input)
	}
	duplicate := DefaultPreferences()
	duplicate.Destinations = []Destination{{Name: "First", URL: "https://example.com", Region: "GB"}, {Name: "Again", URL: "https://EXAMPLE.com", Region: "GB"}}
	variants = append(variants, duplicate)
	for i, input := range variants {
		if _, err := s.SavePreferences(owner.ID, input); !errors.Is(err, ErrPreferencesInput) {
			t.Fatalf("invalid preferences %d accepted: %v", i, err)
		}
		loaded, err := s.Preferences(owner.ID)
		if err != nil || !reflect.DeepEqual(loaded, good) {
			t.Fatal("invalid update changed stored preferences", err)
		}
	}
	if _, err := s.SavePreferences("unknown", good); !errors.Is(err, ErrForbidden) {
		t.Fatal("unknown user gained preferences", err)
	}
}
