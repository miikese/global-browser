// Package api owns HTTP transport; session rules live in the sessions package.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"global-browser/internal/accounts"
	"global-browser/internal/ai"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/routing"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
	"global-browser/internal/worker"
	"global-browser/web"
)

type API struct {
	regions        *regions.Registry
	sessions       *sessions.Service
	defaultRegion  string
	creationSlots  chan struct{}
	loginSlots     chan struct{}
	aiSlots        chan struct{}
	accounts       *accounts.Store
	allowedOrigins map[string]struct{}
	ai             *ai.Client
	aiDailyLimit   int
	aiTimeout      time.Duration
}

type Options struct {
	Accounts                           *accounts.Store
	TrustedProxyCIDRs                  []netip.Prefix
	AllowedOrigins                     []string
	RateLimitPerMinute, RateLimitBurst int
	AI                                 *ai.Client
	AIDailyLimit                       int
	AITimeout                          time.Duration
}

func New(registry *regions.Registry, service *sessions.Service, defaultRegion string, options ...Options) http.Handler {
	opts := Options{RateLimitPerMinute: 30, RateLimitBurst: 10, AIDailyLimit: 50, AITimeout: 30 * time.Second}
	if len(options) > 0 {
		opts = options[0]
		if opts.RateLimitPerMinute <= 0 {
			opts.RateLimitPerMinute = 30
		}
		if opts.RateLimitBurst <= 0 {
			opts.RateLimitBurst = 10
		}
		if opts.AIDailyLimit <= 0 {
			opts.AIDailyLimit = 50
		}
		if opts.AITimeout <= 0 {
			opts.AITimeout = 30 * time.Second
		}
	}
	a := &API{regions: registry, sessions: service, defaultRegion: defaultRegion, creationSlots: make(chan struct{}, 16), loginSlots: make(chan struct{}, 4), aiSlots: make(chan struct{}, 4), accounts: opts.Accounts, ai: opts.AI, aiDailyLimit: opts.AIDailyLimit, aiTimeout: opts.AITimeout}
	if len(opts.AllowedOrigins) > 0 {
		a.allowedOrigins = make(map[string]struct{}, len(opts.AllowedOrigins))
		for _, raw := range opts.AllowedOrigins {
			// Config.Load rejects invalid entries. Direct callers also fail closed:
			// an invalid entry never becomes an origin pattern or a default policy.
			if origin, err := security.ParseOrigin(raw); err == nil {
				a.allowedOrigins[origin] = struct{}{}
			}
		}
	}
	if a.accounts != nil {
		service.SetOnClose(func(id string) {
			if err := a.accounts.FinishSession(id); err != nil {
				slog.Warn("usage cleanup storage unavailable")
			}
		})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/regions", a.listRegions)
	mux.HandleFunc("GET /api/auth/csrf", a.csrf)
	mux.HandleFunc("POST /api/auth/signup", a.signup)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("GET /api/pricing", a.pricing)
	mux.HandleFunc("GET /api/account", a.protect(a.account, false))
	mux.HandleFunc("GET /api/preferences", a.protect(a.preferences, false))
	mux.HandleFunc("PUT /api/preferences", a.protect(a.savePreferences, false))
	mux.HandleFunc("GET /api/notifications", a.protect(a.notifications, false))
	mux.HandleFunc("POST /api/notifications/read-all", a.protect(a.readNotification, false))
	mux.HandleFunc("POST /api/notifications/{id}/read", a.protect(a.readNotification, false))
	mux.HandleFunc("GET /api/auth/me", a.protect(a.me, false))
	mux.HandleFunc("POST /api/auth/logout", a.protect(a.logout, false))
	mux.HandleFunc("POST /api/sessions", a.protect(a.createSession, false))
	mux.HandleFunc("GET /api/sessions/{id}", a.protect(a.getSession, false))
	mux.HandleFunc("DELETE /api/sessions/{id}", a.protect(a.deleteSession, false))
	mux.HandleFunc("GET /api/sessions/{id}/ws", a.protect(a.streamSession, false))
	mux.HandleFunc("POST /api/ai/sessions/{id}/summarize", a.protect(a.aiSummarize, false))
	mux.HandleFunc("GET /api/ai/usage", a.protect(a.aiUsage, false))
	mux.HandleFunc("GET /api/ai/health", a.protect(a.aiHealth, true))
	mux.HandleFunc("GET /api/admin/overview", a.protect(a.adminOverview, true))
	mux.HandleFunc("GET /api/admin/plans", a.protect(a.adminPlans, true))
	mux.HandleFunc("POST /api/admin/plans", a.protect(a.adminSavePlan, true))
	mux.HandleFunc("PUT /api/admin/plans/{id}", a.protect(a.adminSavePlan, true))
	mux.HandleFunc("GET /api/admin/settings", a.protect(a.adminSettings, true))
	mux.HandleFunc("PUT /api/admin/settings", a.protect(a.adminSaveSettings, true))
	mux.HandleFunc("GET /api/admin/audit", a.protect(a.adminAudit, true))
	mux.HandleFunc("GET /api/admin/users/{id}", a.protect(a.adminAccount, true))
	mux.HandleFunc("POST /api/admin/users/{id}/access", a.protect(a.adminAccess, true))
	mux.HandleFunc("POST /api/admin/users/{id}/subscriptions", a.protect(a.adminActivate, true))
	mux.HandleFunc("PATCH /api/admin/users/{id}/subscriptions/{sub}", a.protect(a.adminSubscription, true))
	mux.HandleFunc("GET /api/admin/users", a.protect(a.adminUsers, true))
	mux.HandleFunc("POST /api/admin/users", a.protect(a.adminCreateUser, true))
	mux.HandleFunc("PATCH /api/admin/users/{id}", a.protect(a.adminUpdateUser, true))
	mux.HandleFunc("GET /api/admin/sessions", a.protect(a.adminSessions, true))
	mux.HandleFunc("DELETE /api/admin/sessions/{id}", a.protect(a.adminTerminate, true))
	mux.HandleFunc("GET /api/admin/system", a.protect(a.adminSystem, true))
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
	mux.Handle("/", a.static(web.Handler()))
	return headers(forwarded(opts.TrustedProxyCIDRs, a.checkOrigin(rateLimited(mux, opts.RateLimitPerMinute, opts.RateLimitBurst))))
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "mode": a.sessions.Mode()})
}

func (a *API) listRegions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Regions       []regions.Region `json:"regions"`
		DefaultRegion string           `json:"default_region"`
		Mode          string           `json:"mode"`
	}{a.sessions.Regions(), a.defaultRegion, a.sessions.Mode()})
}

func (a *API) createSession(w http.ResponseWriter, r *http.Request) {
	// Browsers send Origin on cross-origin POSTs. Non-browser clients may omit it.
	// No CORS headers are enabled, and JSON requests require a preflight cross-origin.
	if !a.originAllowed(r, false) {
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
	p := principal(r)
	reservation, err := a.accounts.Reserve(p.User.ID)
	if err != nil {
		if !accessError(w, err) {
			accountError(w, err)
		}
		return
	}
	defer a.accounts.CancelReservation(reservation.ID)
	entitlement := reservation.Entitlement
	session, err := a.sessions.CreateWithPolicy(r.Context(), request.URL, request.Region, p.User.ID, entitlement.Unlimited, p.Context, sessions.Policy{Timeout: policyMinutes(entitlement.SessionMinutes), Concurrent: entitlement.ConcurrentSessions, AccessUntil: entitlement.ExpiresAt})
	switch {
	case err == nil:
		if p.Context.Err() != nil {
			_ = a.sessions.DeleteOwned(session.ID, session.AccessToken, p.User.ID)
			writeError(w, 503, "account_unavailable", "Account session ended. Log in again.")
			return
		}
		if err := a.accounts.CompleteReservation(reservation, session.ID, session.CreatedAt, session.ExpiresAt); err != nil {
			_ = a.sessions.Terminate(session.ID)
			if !accessError(w, err) {
				accountError(w, err)
			}
			return
		}
		if _, err := a.sessions.GetOwned(session.ID, session.AccessToken, p.User.ID); err != nil {
			_ = a.accounts.FinishSession(session.ID)
			writeError(w, 503, "session_unavailable", "Session ended before it could connect.")
			return
		}
		writeJSON(w, http.StatusCreated, session)
	case errors.Is(err, routing.ErrAuthentication):
		writeError(w, http.StatusServiceUnavailable, "PROXY_AUTH_ERROR", err.Error())
	case errors.Is(err, routing.ErrConnection):
		writeError(w, http.StatusServiceUnavailable, "PROXY_CONNECTION_ERROR", err.Error())
	case errors.Is(err, routing.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "PROXY_CONFIGURATION_ERROR", err.Error())
	case errors.Is(err, routing.ErrVerification):
		writeError(w, http.StatusServiceUnavailable, "PROXY_VERIFICATION_FAILED", err.Error())
	case errors.Is(err, sessions.ErrCapacity):
		writeError(w, http.StatusTooManyRequests, "session_limit", err.Error())
	case errors.Is(err, worker.ErrLaunch):
		var launch *worker.LaunchError
		if errors.As(err, &launch) {
			writeError(w, http.StatusServiceUnavailable, launch.Code, launch.Message)
		} else {
			writeError(w, http.StatusServiceUnavailable, "BROWSER_LAUNCH_FAILED", "Isolated Chromium could not start. Run the browser self-test.")
		}
	case errors.Is(err, worker.ErrNavigation):
		code, message := commandFailure(err)
		writeError(w, http.StatusUnprocessableEntity, code, message)
	case errors.Is(err, sessions.ErrRegion):
		writeError(w, http.StatusBadRequest, "invalid_region", err.Error())
	case errors.Is(err, security.ErrInvalidURL):
		writeError(w, http.StatusBadRequest, "invalid_url", err.Error())
	case errors.Is(err, security.ErrBlocked):
		writeError(w, http.StatusBadRequest, "destination_blocked", err.Error())
	case errors.Is(err, security.ErrDNS):
		writeError(w, http.StatusUnprocessableEntity, "DNS_FAILED", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "session_failed", "could not create the browser session")
	}
}

func commandFailure(err error) (string, string) {
	var failure *browser.NavigationError
	if errors.As(err, &failure) {
		return failure.Code, failure.Message
	}
	if errors.Is(err, security.ErrDNS) {
		return "DNS_FAILED", err.Error()
	}
	if errors.Is(err, security.ErrBlocked) || errors.Is(err, security.ErrInvalidURL) {
		return "destination_blocked", err.Error()
	}
	return "SITE_UNAVAILABLE", "The browser command failed. Check the destination and try another URL."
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

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if !strings.HasPrefix(value, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(value, "Bearer ")
}
func (a *API) getSession(w http.ResponseWriter, r *http.Request) {
	session, err := a.sessions.GetOwned(r.PathValue("id"), bearer(r), principal(r).User.ID)
	if err != nil {
		writeError(w, 404, "session_unavailable", err.Error())
		return
	}
	writeJSON(w, 200, session)
}
func (a *API) deleteSession(w http.ResponseWriter, r *http.Request) {
	if !a.originAllowed(r, false) {
		writeError(w, 403, "origin_denied", "cross-origin requests are not allowed")
		return
	}
	if err := a.sessions.DeleteOwned(r.PathValue("id"), bearer(r), principal(r).User.ID); err != nil {
		writeError(w, 404, "session_unavailable", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
