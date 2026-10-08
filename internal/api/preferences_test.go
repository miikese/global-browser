package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"global-browser/internal/accounts"
	"global-browser/internal/sessions"
)

func TestPreferencesAuthenticationIsolationValidationAndCSRF(t *testing.T) {
	h, store, _, _, _ := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4})
	user, cookie, _ := signupHTTP(t, h, "prefs-user@example.com")
	other, otherCookie, _ := signupHTTP(t, h, "prefs-other@example.com")
	if w := authRequest(h, "GET", "/settings", nil, nil, ""); w.Code != http.StatusSeeOther {
		t.Fatal("anonymous settings did not redirect", w.Code)
	}
	if w := authRequest(h, "GET", "/api/preferences", nil, nil, ""); w.Code != 401 {
		t.Fatal("anonymous preferences accepted", w.Code)
	}
	if w := authRequest(h, "GET", "/settings", nil, cookie, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Your launchpad") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatal("authenticated settings page missing", w.Code)
	}
	input := accounts.DefaultPreferences()
	input.Theme, input.Currency, input.DefaultRegion = "dark", "USD", "GB"
	input.Destinations = []accounts.Destination{{Name: "Example", URL: "https://example.com", Region: "US"}}
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 200 {
		t.Fatal("valid preferences failed", w.Code, w.Body.String())
	}
	loaded, err := store.Preferences(user.ID)
	if err != nil || !reflect.DeepEqual(loaded, input) {
		t.Fatal("preferences not saved", err)
	}
	var response accounts.Preferences
	w := authRequest(h, "GET", "/api/preferences", nil, otherCookie, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || !reflect.DeepEqual(response, accounts.DefaultPreferences()) {
		t.Fatal("preferences leaked to another user", w.Code)
	}
	if w := authRequest(h, "PUT", "/api/preferences", map[string]any{"user_id": other.ID, "theme": "dark", "currency": "USD"}, cookie, ""); w.Code != 400 {
		t.Fatal("user ID injection was accepted", w.Code)
	}
	input.DefaultRegion = "PL"
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 400 {
		t.Fatal("disabled region was accepted", w.Code)
	}
	input.DefaultRegion = "GB"
	input.Destinations[0].Region = "ZZ"
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 400 {
		t.Fatal("unknown destination region accepted", w.Code)
	}
	input.Destinations[0].Region = "US"
	input.Theme = "bad"
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 400 {
		t.Fatal("invalid theme accepted", w.Code)
	}
	r := httptest.NewRequest("PUT", "/api/preferences", strings.NewReader(`{"theme":"light","currency":"NGN"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("preferences mutation without CSRF accepted", w.Code)
	}
	loaded, _ = store.Preferences(user.ID)
	if loaded.Theme != "dark" || loaded.DefaultRegion != "GB" {
		t.Fatal("rejected updates mutated preferences")
	}
}

func TestPreferencesSupportsLongDestinationsAndBoundsRequests(t *testing.T) {
	h, _, _, _, cookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4})
	input := accounts.DefaultPreferences()
	for i := 0; i < 8; i++ {
		input.Destinations = append(input.Destinations, accounts.Destination{Name: "Long destination", URL: "https://example.com/" + strings.Repeat("a", 1800) + string(rune('a'+i))})
	}
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 200 {
		t.Fatal("valid destinations exceeded old body limit", w.Code, w.Body.String())
	}
	input.Theme = strings.Repeat("x", 33<<10)
	if w := authRequest(h, "PUT", "/api/preferences", input, cookie, ""); w.Code != 413 {
		t.Fatal("oversized request accepted", w.Code)
	}
}
