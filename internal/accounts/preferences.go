package accounts

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrPreferencesInput = errors.New("Choose a valid theme, currency and region, with up to eight distinct HTTP or HTTPS destinations.")

type Destination struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Region string `json:"region"`
}

// Preferences affect presentation and launch defaults, never entitlements.
type Preferences struct {
	Theme         string        `json:"theme"`
	Currency      string        `json:"currency"`
	DefaultRegion string        `json:"default_region"`
	ReducedMotion bool          `json:"reduced_motion"`
	CompactMode   bool          `json:"compact_mode"`
	Destinations  []Destination `json:"destinations"`
}

func DefaultPreferences() Preferences {
	return Preferences{Theme: "system", Currency: "NGN", Destinations: []Destination{}}
}

func regionCode(code string) bool {
	return code == "" || len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z'
}

func normalizePreferences(input Preferences) (Preferences, error) {
	if input.Theme != "system" && input.Theme != "light" && input.Theme != "dark" ||
		input.Currency != "NGN" && input.Currency != "USD" || !regionCode(input.DefaultRegion) || len(input.Destinations) > 8 {
		return Preferences{}, ErrPreferencesInput
	}
	input.Destinations = append([]Destination{}, input.Destinations...)
	seen := map[string]bool{}
	for i := range input.Destinations {
		d := &input.Destinations[i]
		d.Name, d.URL = strings.TrimSpace(d.Name), strings.TrimSpace(d.URL)
		if !utf8.ValidString(d.Name) || len(d.Name) == 0 || utf8.RuneCountInString(d.Name) > 60 ||
			strings.IndexFunc(d.Name, unicode.IsControl) >= 0 || !regionCode(d.Region) || len(d.URL) == 0 || len(d.URL) > 2048 ||
			strings.ContainsRune(d.URL, '\\') || strings.IndexFunc(d.URL, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return Preferences{}, ErrPreferencesInput
		}
		u, err := url.Parse(d.URL)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
			return Preferences{}, ErrPreferencesInput
		}
		if port := u.Port(); strings.HasSuffix(u.Host, ":") || port != "" && !(u.Scheme == "http" && port == "80" || u.Scheme == "https" && port == "443") {
			return Preferences{}, ErrPreferencesInput
		}
		u.Host = strings.ToLower(u.Host)
		d.URL = u.String()
		key := d.URL + "\n" + d.Region
		if seen[key] {
			return Preferences{}, ErrPreferencesInput
		}
		seen[key] = true
	}
	return input, nil
}

func preferencesUser(db *database, id string) error {
	for _, user := range db.Users {
		if user.ID == id && user.Status != Disabled {
			return nil
		}
	}
	return ErrForbidden
}

func (s *Store) Preferences(id string) (Preferences, error) {
	result := DefaultPreferences()
	err := s.withDB(false, func(db *database) error {
		if err := preferencesUser(db, id); err != nil {
			return err
		}
		var raw string
		err := db.tx.QueryRow("SELECT value FROM user_preferences WHERE user_id=?", id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
			return ErrStorage
		}
		result, err = normalizePreferences(result)
		if err != nil {
			return ErrStorage
		}
		return nil
	})
	return result, err
}

func (s *Store) SavePreferences(id string, input Preferences) (Preferences, error) {
	input, err := normalizePreferences(input)
	if err != nil {
		return Preferences{}, err
	}
	err = s.withDB(true, func(db *database) error {
		if err := preferencesUser(db, id); err != nil {
			return err
		}
		raw, err := json.Marshal(input)
		if err != nil {
			return ErrStorage
		}
		_, err = db.tx.Exec("INSERT INTO user_preferences(user_id,value,updated_at) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at", id, string(raw), stamp(time.Now()))
		if err != nil {
			return ErrStorage
		}
		return nil
	})
	return input, err
}
