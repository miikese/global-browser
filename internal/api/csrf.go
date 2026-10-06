package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
)

const csrfCookie = "global_browser_csrf"

func csrfFor(token string) string {
	sum := sha256.Sum256([]byte("global-browser-csrf-v1:" + token))
	return hex.EncodeToString(sum[:])
}
func matchCSRF(r *http.Request, expected string) bool {
	token := r.Header.Get("X-CSRF-Token")
	return len(token) == 64 && len(expected) == 64 && subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}
func (a *API) csrf(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(authCookie); err == nil && a.accounts != nil {
		if _, err = a.accounts.Authenticate(c.Value); err == nil {
			writeJSON(w, 200, map[string]string{"csrf_token": csrfFor(c.Value)})
			return
		}
	}
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		writeError(w, 503, "csrf_unavailable", "Try again shortly.")
		return
	}
	token := hex.EncodeToString(data[:])
	info, _ := r.Context().Value(requestInfoKey{}).(requestInfo)
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: token, Path: "/", HttpOnly: true, Secure: info.scheme == "https", SameSite: http.SameSiteStrictMode, MaxAge: 900})
	writeJSON(w, 200, map[string]string{"csrf_token": token})
}
func (a *API) authCSRF(w http.ResponseWriter, r *http.Request) bool {
	if c, err := r.Cookie(authCookie); err == nil && a.accounts != nil {
		if _, err = a.accounts.Authenticate(c.Value); err == nil && matchCSRF(r, csrfFor(c.Value)) {
			return true
		}
	}
	if c, err := r.Cookie(csrfCookie); err == nil && matchCSRF(r, c.Value) {
		return true
	}
	writeError(w, 403, "csrf_denied", "Your form session has expired. Reload the page and try again.")
	return false
}
