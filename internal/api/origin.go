package api

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"global-browser/internal/security"
)

func (a *API) originAllowed(r *http.Request, required bool) bool {
	values := r.Header.Values("Origin")
	if len(values) == 0 || len(values) == 1 && values[0] == "" {
		return !required && r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	if len(values) != 1 {
		return false
	}
	origin, err := security.ParseOrigin(values[0])
	if err != nil {
		return false
	}
	if _, ok := a.allowedOrigins[origin]; ok {
		return true
	}
	if a.allowedOrigins != nil {
		// With an explicit public allowlist, Host or X-Forwarded-Host cannot
		// authorize another public origin. Local development stays same-origin.
		u, _ := url.Parse(origin)
		ip, _ := netip.ParseAddr(u.Hostname())
		if u.Hostname() != "localhost" && !ip.IsLoopback() {
			return false
		}
	}
	scheme, host := "http", r.Host
	if r.TLS != nil {
		scheme = "https"
	}
	if info, ok := r.Context().Value(requestInfoKey{}).(requestInfo); ok {
		scheme, host = info.scheme, info.host
	}
	requestOrigin, err := security.ParseOrigin(scheme + "://" + host)
	return err == nil && origin == requestOrigin
}

// Preserve same-origin defaults for callers without an explicit public list.
func sameOrigin(r *http.Request, required bool) bool {
	return (&API{}).originAllowed(r, required)
}

func (a *API) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !a.originAllowed(r, false) {
			writeError(w, http.StatusForbidden, "origin_denied", "cross-origin requests are not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}
