package api

import (
	"errors"
	"net/http"

	"global-browser/internal/accounts"
)

func (a *API) preferences(w http.ResponseWriter, r *http.Request) {
	data, err := a.accounts.Preferences(principal(r).User.ID)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (a *API) savePreferences(w http.ResponseWriter, r *http.Request) {
	var input accounts.Preferences
	if !a.decodeObjectLimit(w, r, &input, 32<<10) {
		return
	}
	validRegion := func(code string) bool {
		if code == "" {
			return true
		}
		_, enabled := a.regions.Enabled(code)
		return enabled
	}
	if !validRegion(input.DefaultRegion) {
		writeError(w, http.StatusBadRequest, "invalid_region", "Choose an enabled region or automatic selection.")
		return
	}
	for _, destination := range input.Destinations {
		if !validRegion(destination.Region) {
			writeError(w, http.StatusBadRequest, "invalid_region", "Choose an enabled region for each saved destination.")
			return
		}
	}
	data, err := a.accounts.SavePreferences(principal(r).User.ID, input)
	if errors.Is(err, accounts.ErrPreferencesInput) {
		writeError(w, http.StatusBadRequest, "invalid_preferences", err.Error())
		return
	}
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
