package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"global-browser/internal/accounts"
)

func (a *API) signup(w http.ResponseWriter, r *http.Request) {
	if a.accounts == nil {
		writeError(w, 503, "account_storage_unavailable", "Account storage is unavailable.")
		return
	}
	var input struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if !a.decodeObject(w, r, &input) || !a.authCSRF(w, r) {
		return
	}
	select {
	case a.loginSlots <- struct{}{}:
		defer func() { <-a.loginSlots }()
	default:
		writeError(w, 429, "busy", "Too many signup attempts. Try again shortly.")
		return
	}
	u, err := a.accounts.Signup(input.Email, input.Password, input.ConfirmPassword)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"user": u})
}
func (a *API) account(w http.ResponseWriter, r *http.Request) {
	a.writeAccount(w, principal(r).User.ID, false, principal(r).User)
}
func (a *API) adminAccount(w http.ResponseWriter, r *http.Request) {
	a.writeAccount(w, r.PathValue("id"), true, principal(r).User)
}
func (a *API) writeAccount(w http.ResponseWriter, id string, admin bool, actor accounts.User) {
	var data accounts.Account
	var err error
	if admin {
		data, err = a.accounts.AdminAccount(actor, id)
	} else {
		data, err = a.accounts.Account(id)
	}
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, data)
}
func (a *API) pricing(w http.ResponseWriter, r *http.Request) {
	if a.accounts == nil {
		writeError(w, 503, "account_storage_unavailable", "Pricing is unavailable.")
		return
	}
	plans, err := a.accounts.Plans(nil)
	if err != nil {
		accountError(w, err)
		return
	}
	settings, err := a.accounts.Settings()
	if err != nil {
		accountError(w, err)
		return
	}
	var free any
	if settings.FreeModeEnabled {
		free = map[string]any{"enabled": true, "duration_days": settings.FreeAccessDays, "daily_sessions": settings.FreeDailySessions, "session_minutes": settings.FreeSessionMinutes, "concurrent_sessions": settings.FreeConcurrentSessions}
	}
	writeJSON(w, 200, map[string]any{"plans": plans, "free": free, "payment_processing_enabled": false, "renewal": "MANUAL"})
}
func (a *API) notifications(w http.ResponseWriter, r *http.Request) {
	items, unread, err := a.accounts.Notifications(principal(r).User.ID)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"notifications": items, "unread_count": unread})
}
func (a *API) readNotification(w http.ResponseWriter, r *http.Request) {
	if err := a.accounts.ReadNotification(principal(r).User.ID, r.PathValue("id")); err != nil {
		accountError(w, err)
		return
	}
	w.WriteHeader(204)
}
func (a *API) adminOverview(w http.ResponseWriter, r *http.Request) {
	data, err := a.accounts.Overview(principal(r).User)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, data)
}
func (a *API) adminPlans(w http.ResponseWriter, r *http.Request) {
	actor := principal(r).User
	plans, err := a.accounts.Plans(&actor)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"plans": plans})
}
func (a *API) adminSavePlan(w http.ResponseWriter, r *http.Request) {
	var input accounts.Plan
	if !a.decodeObject(w, r, &input) {
		return
	}
	plan, err := a.accounts.SavePlan(principal(r).User, r.PathValue("id"), input)
	if err != nil {
		accountError(w, err)
		return
	}
	status := 200
	if r.Method == "POST" {
		status = 201
	}
	writeJSON(w, status, map[string]any{"plan": plan})
}
func (a *API) adminSettings(w http.ResponseWriter, r *http.Request) {
	data, err := a.accounts.Settings()
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, data)
}
func (a *API) adminSaveSettings(w http.ResponseWriter, r *http.Request) {
	var input accounts.Settings
	if !a.decodeObject(w, r, &input) {
		return
	}
	data, err := a.accounts.UpdateSettings(principal(r).User, input)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, data)
}
func (a *API) adminAccess(w http.ResponseWriter, r *http.Request) {
	var input accounts.AccessChange
	if !a.decodeObject(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	if err := a.accounts.ChangeAccess(principal(r).User, id, input); err != nil {
		accountError(w, err)
		return
	}
	data, err := a.accounts.Account(id)
	if err != nil {
		accountError(w, err)
		return
	}
	if !data.Entitlement.CanStart {
		a.sessions.EndUser(id)
	}
	writeJSON(w, 200, data)
}
func (a *API) adminActivate(w http.ResponseWriter, r *http.Request) {
	var input accounts.Activation
	if !a.decodeObject(w, r, &input) {
		return
	}
	data, err := a.accounts.ActivateSubscription(principal(r).User, r.PathValue("id"), input)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"subscription": data})
}
func (a *API) adminSubscription(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Status string `json:"status"`
	}
	if !a.decodeObject(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	if err := a.accounts.SetSubscriptionStatus(principal(r).User, id, r.PathValue("sub"), input.Status); err != nil {
		accountError(w, err)
		return
	}
	if input.Status != "ACTIVE" {
		a.sessions.EndUser(id)
	}
	w.WriteHeader(204)
}
func (a *API) adminAudit(w http.ResponseWriter, r *http.Request) {
	data, err := a.accounts.AuditLog(principal(r).User)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"entries": data})
}
func accessError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, accounts.ErrAccess):
		writeError(w, 403, "access_expired", err.Error())
	case errors.Is(err, accounts.ErrSuspended):
		writeError(w, 403, "account_suspended", err.Error())
	case errors.Is(err, accounts.ErrDailyLimit):
		writeError(w, 429, "daily_limit", err.Error())
	case errors.Is(err, accounts.ErrConcurrentLimit):
		writeError(w, 429, "concurrent_limit", err.Error())
	default:
		return false
	}
	return true
}
func filterUsers(users []accounts.User, query string) []accounts.User {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return users
	}
	result := []accounts.User{}
	for _, u := range users {
		if strings.Contains(u.Email, query) || strings.Contains(u.ID, query) {
			result = append(result, u)
		}
	}
	return result
}
func policyMinutes(minutes int) time.Duration { return time.Duration(minutes) * time.Minute }
