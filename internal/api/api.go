// Package api owns HTTP transport; session rules live in the sessions package.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
	"global-browser/internal/worker"
	"global-browser/web"
)

type API struct {
	regions       *regions.Registry
	sessions      *sessions.Service
	defaultRegion string
	creationSlots chan struct{}
}

func New(registry *regions.Registry, service *sessions.Service, defaultRegion string) http.Handler {
	a := &API{registry, service, defaultRegion, make(chan struct{}, 16)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/regions", a.listRegions)
	mux.HandleFunc("POST /api/sessions", a.createSession)
	mux.HandleFunc("GET /api/sessions/{id}", a.getSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", a.deleteSession)
	mux.HandleFunc("GET /api/sessions/{id}/ws", a.streamSession)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		// A path-only fallback also handles unsupported API methods consistently.
		methods := map[string]string{"/api/health": "GET, HEAD", "/api/regions": "GET, HEAD", "/api/sessions": "POST"}
		if allowed, ok := methods[r.URL.Path]; ok {
			w.Header().Set("Allow", allowed)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
	mux.Handle("/", web.Handler())
	return headers(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "mode": a.sessions.Mode()})
}

func (a *API) listRegions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Regions       []regions.Region `json:"regions"`
		DefaultRegion string           `json:"default_region"`
		Mode          string           `json:"mode"`
	}{a.regions.All(), a.defaultRegion, a.sessions.Mode()})
}

func (a *API) createSession(w http.ResponseWriter, r *http.Request) {
	// Browsers send Origin on cross-origin POSTs. Non-browser clients may omit it.
	// No CORS headers are enabled, and JSON requests require a preflight cross-origin.
	if !sameOrigin(r, false) {
		writeError(w, http.StatusForbidden, "origin_denied", "cross-origin session creation is not allowed")
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_content_type", "use Content-Type: application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	var request struct {
		URL    string `json:"url"`
		Region string `json:"region"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&request)
	if err == nil {
		if extra := decoder.Decode(new(any)); extra != io.EOF {
			if extra == nil {
				err = errors.New("multiple JSON values")
			} else {
				err = extra
			}
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body must not exceed 4096 bytes")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_json", "send one JSON object containing only url and region strings")
		}
		return
	}
	// Bound concurrent DNS work. This is a local resource cap, not a rate limiter.
	select {
	case a.creationSlots <- struct{}{}:
		defer func() { <-a.creationSlots }()
	default:
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "busy", "server is busy; try again shortly")
		return
	}
	session, err := a.sessions.Create(r.Context(), request.URL, request.Region)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, session)
	case errors.Is(err, routing.ErrUnavailable), errors.Is(err, routing.ErrVerification):
		writeError(w, http.StatusServiceUnavailable, "routing_failed", err.Error())
	case errors.Is(err, sessions.ErrCapacity):
		writeError(w, http.StatusTooManyRequests, "session_limit", err.Error())
	case errors.Is(err, worker.ErrLaunch):
		writeError(w, http.StatusServiceUnavailable, "browser_unavailable", err.Error())
	case errors.Is(err, worker.ErrNavigation):
		writeError(w, http.StatusUnprocessableEntity, "navigation_failed", err.Error())
	case errors.Is(err, sessions.ErrRegion):
		writeError(w, http.StatusBadRequest, "invalid_region", err.Error())
	case errors.Is(err, security.ErrInvalidURL):
		writeError(w, http.StatusBadRequest, "invalid_url", err.Error())
	case errors.Is(err, security.ErrBlocked):
		writeError(w, http.StatusBadRequest, "destination_blocked", err.Error())
	case errors.Is(err, security.ErrDNS):
		writeError(w, http.StatusUnprocessableEntity, "dns_failed", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "session_failed", "could not create the browser session")
	}
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func sameOrigin(r *http.Request, required bool) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return !required && r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == scheme && strings.EqualFold(u.Host, r.Host) && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}
func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if !strings.HasPrefix(value, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(value, "Bearer ")
}
func (a *API) getSession(w http.ResponseWriter, r *http.Request) {
	session, err := a.sessions.Get(r.PathValue("id"), bearer(r))
	if err != nil {
		writeError(w, 404, "session_unavailable", err.Error())
		return
	}
	writeJSON(w, 200, session)
}
func (a *API) deleteSession(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r, false) {
		writeError(w, 403, "origin_denied", "cross-origin requests are not allowed")
		return
	}
	if err := a.sessions.Delete(r.PathValue("id"), bearer(r)); err != nil {
		writeError(w, 404, "session_unavailable", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
