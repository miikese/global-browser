package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"global-browser/internal/accounts"
)

const authCookie = "global_browser_auth"

type principalKey struct{}

func principal(r *http.Request) accounts.Principal {
	p, _ := r.Context().Value(principalKey{}).(accounts.Principal)
	return p
}
func (a *API) protect(next http.HandlerFunc, admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(authCookie)
		if a.accounts == nil || err != nil {
			writeError(w, 401, "authentication_required", "Log in to continue.")
			return
		}
		p, err := a.accounts.Authenticate(cookie.Value)
		if err != nil {
			writeError(w, 401, "authentication_required", "Log in to continue.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && !matchCSRF(r, csrfFor(cookie.Value)) {
			writeError(w, 403, "csrf_denied", "Your form session has expired. Reload the page and try again.")
			return
		}
		if admin && (!p.User.IsAdmin() || p.User.Status != accounts.Enabled) {
			writeError(w, 403, "admin_required", "Administrator access is required.")
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		stop := context.AfterFunc(p.Context, cancel)
		defer stop()
		defer cancel()
		next(w, r.WithContext(context.WithValue(ctx, principalKey{}, p)))
	}
}
func (a *API) decodeObject(w http.ResponseWriter, r *http.Request, value any) bool {
	return a.decodeObjectLimit(w, r, value, 4096)
}

func (a *API) decodeObjectLimit(w http.ResponseWriter, r *http.Request, value any, limit int64) bool {
	if !a.originAllowed(r, false) {
		writeError(w, 403, "origin_denied", "cross-origin requests are not allowed")
		return false
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "invalid_content_type", "use Content-Type: application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(value)
	if err == nil && decoder.Decode(new(any)) != io.EOF {
		err = errors.New("invalid JSON")
	}
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			writeError(w, 413, "body_too_large", fmt.Sprintf("request body must not exceed %d bytes", limit))
		} else {
			writeError(w, 400, "invalid_json", "send one JSON object with the expected fields")
		}
		return false
	}
	return true
}
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if a.accounts == nil {
		writeError(w, 503, "authentication_unavailable", "Account storage is unavailable.")
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !a.decodeObject(w, r, &input) || !a.authCSRF(w, r) {
		return
	}
	select {
	case a.loginSlots <- struct{}{}:
		defer func() { <-a.loginSlots }()
	default:
		writeError(w, 429, "busy", "too many login attempts; try again shortly")
		return
	}
	token, user, err := a.accounts.Login(input.Email, input.Password)
	if err != nil {
		if errors.Is(err, accounts.ErrCredentials) {
			writeError(w, 401, "invalid_credentials", accounts.ErrCredentials.Error())
		} else {
			writeError(w, 503, "authentication_unavailable", "Account storage is unavailable.")
		}
		return
	}
	info, _ := r.Context().Value(requestInfoKey{}).(requestInfo)
	http.SetCookie(w, &http.Cookie{Name: authCookie, Value: token, Path: "/", HttpOnly: true, Secure: info.scheme == "https", SameSite: http.SameSiteStrictMode, MaxAge: int(a.accounts.Timeout().Seconds())})
	writeJSON(w, 200, map[string]any{"user": user, "csrf_token": csrfFor(token)})
}
func (a *API) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"user": principal(r).User})
}
func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if !a.originAllowed(r, false) {
		writeError(w, 403, "origin_denied", "cross-origin requests are not allowed")
		return
	}
	p := principal(r)
	cookie, _ := r.Cookie(authCookie)
	a.accounts.Logout(cookie.Value)
	a.sessions.EndUser(p.User.ID)
	info, _ := r.Context().Value(requestInfoKey{}).(requestInfo)
	http.SetCookie(w, &http.Cookie{Name: authCookie, Path: "/", HttpOnly: true, Secure: info.scheme == "https", SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(204)
}
func accountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, accounts.ErrForbidden):
		writeError(w, 403, "account_forbidden", err.Error())
	case errors.Is(err, accounts.ErrInput), errors.Is(err, accounts.ErrBusinessInput), errors.Is(err, accounts.ErrSignupPassword):
		writeError(w, 400, "invalid_account", err.Error())
	case errors.Is(err, accounts.ErrExists):
		writeError(w, 409, "account_exists", err.Error())
	default:
		writeError(w, 503, "account_storage_unavailable", "Account storage is unavailable.")
	}
}
func (a *API) adminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.accounts.List(principal(r).User)
	if err != nil {
		accountError(w, err)
		return
	}
	counts := map[string]int{}
	for _, s := range a.sessions.AdminSessions() {
		if s.Active {
			counts[s.OwnerID]++
		}
	}
	type item struct {
		accounts.User
		ActiveSessions int `json:"active_sessions"`
	}
	result := make([]item, 0, len(users))
	for _, user := range filterUsers(users, r.URL.Query().Get("q")) {
		result = append(result, item{user, counts[user.ID]})
	}
	writeJSON(w, 200, map[string]any{"users": result})
}
func (a *API) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !a.decodeObject(w, r, &input) {
		return
	}
	if input.Role == "" {
		input.Role = accounts.UserRole
	}
	user, err := a.accounts.CreateUser(principal(r).User, input.Email, input.Password, input.Role)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"user": user})
}
func (a *API) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if !a.decodeObject(w, r, &input) {
		return
	}
	if input.Role == "" && input.Status == "" {
		writeError(w, 400, "invalid_account", "Choose a role or account status.")
		return
	}
	user, err := a.accounts.Update(principal(r).User, r.PathValue("id"), input.Role, input.Status)
	if err != nil {
		accountError(w, err)
		return
	}
	a.sessions.EndUser(user.ID) // Revocation applies to existing browser controllers too.
	writeJSON(w, 200, map[string]any{"user": user})
}
func (a *API) adminSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"sessions": a.sessions.AdminSessions()})
}
func (a *API) adminTerminate(w http.ResponseWriter, r *http.Request) {
	if !a.originAllowed(r, false) {
		writeError(w, 403, "origin_denied", "cross-origin requests are not allowed")
		return
	}
	actor := principal(r).User
	if actor.Role != accounts.SuperAdminRole {
		var owner string
		for _, session := range a.sessions.AdminSessions() {
			if session.ID == r.PathValue("id") && session.Active {
				owner = session.OwnerID
			}
		}
		users, err := a.accounts.List(actor)
		if err != nil {
			accountError(w, err)
			return
		}
		allowed := false
		for _, user := range users {
			if user.ID == owner && user.Role == accounts.UserRole {
				allowed = true
			}
		}
		if !allowed {
			writeError(w, 403, "session_forbidden", "This session cannot be terminated by this administrator.")
			return
		}
	}
	if err := a.sessions.Terminate(r.PathValue("id")); err != nil {
		writeError(w, 404, "session_unavailable", err.Error())
		return
	}
	w.WriteHeader(204)
}
func (a *API) adminSystem(w http.ResponseWriter, r *http.Request) {
	active := 0
	for _, session := range a.sessions.AdminSessions() {
		if session.Active {
			active++
		}
	}
	writeJSON(w, 200, map[string]any{"server_health": "ok", "routing_mode": a.sessions.Mode(), "routing_health": "Each new regional session must pass live verification.", "active_sessions": active, "regions": a.sessions.Regions(), "limits": a.sessions.Limits(), "proxy_health": a.sessions.RouteHealth()})
}

// Only the dashboard HTML needs a role check; scripts contain no account data.
func (a *API) static(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSuffix(r.URL.Path, "/") == "/admin" || r.URL.Path == "/admin.html" {
			a.protect(next.ServeHTTP, true)(w, r)
			return
		}
		if r.URL.Path == "/account" || r.URL.Path == "/notifications" || r.URL.Path == "/settings" {
			if c, err := r.Cookie(authCookie); err != nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			} else if a.accounts == nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			} else if _, err = a.accounts.Authenticate(c.Value); err != nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
