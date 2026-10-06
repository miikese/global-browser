package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"global-browser/internal/accounts"
	"global-browser/internal/browser"
	"global-browser/internal/sessions"
)

func decodeAccount(t *testing.T, w *httptest.ResponseRecorder) accounts.Account {
	t.Helper()
	var a accounts.Account
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil {
		t.Fatalf("account HTTP %d: %s", w.Code, w.Body.String())
	}
	return a
}
func signupHTTP(t *testing.T, h http.Handler, email string) (accounts.User, *http.Cookie, string) {
	t.Helper()
	password := randomPassword(t)
	w := authRequest(h, "POST", "/api/auth/signup", map[string]string{"email": email, "password": password, "confirm_password": password}, nil, "")
	if w.Code != 201 {
		t.Fatalf("signup HTTP %d: %s", w.Code, w.Body.String())
	}
	var data struct {
		User accounts.User `json:"user"`
	}
	if json.Unmarshal(w.Body.Bytes(), &data) != nil {
		t.Fatal("signup response")
	}
	return data.User, loginCookie(t, h, email, password), password
}
func TestPublicSignupCSRFAndExpiredAccountPages(t *testing.T) {
	h, store, _, owner, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4, MaxGlobalSessions: 8})
	for _, path := range []string{"/", "/signup", "/login", "/pricing", "/api/pricing"} {
		if w := authRequest(h, "GET", path, nil, nil, ""); w.Code != 200 {
			t.Fatalf("public route %s: %d", path, w.Code)
		}
	}
	password := randomPassword(t)
	input := map[string]string{"email": "signup@example.com", "password": password, "confirm_password": password, "role": "SUPER_ADMIN"}
	if w := authRequest(h, "POST", "/api/auth/signup", input, nil, ""); w.Code != 400 {
		t.Fatal("signup role injection accepted", w.Code)
	}
	delete(input, "role")
	raw, _ := json.Marshal(input)
	r := httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("signup without CSRF accepted", w.Code)
	}
	user, cookie, password := signupHTTP(t, h, "signup@example.com")
	if user.Role != accounts.UserRole {
		t.Fatal("signup granted privileged role")
	}
	if w = authRequest(h, "POST", "/api/auth/signup", input, nil, ""); w.Code != 409 {
		t.Fatal("duplicate signup not rejected", w.Code)
	}
	for _, path := range []string{"/api/admin/users", "/api/admin/overview", "/api/admin/plans", "/api/admin/settings", "/api/admin/audit"} {
		if w := authRequest(h, "GET", path, nil, cookie, ""); w.Code != 403 {
			t.Fatal("user accessed administration", path, w.Code)
		}
	}
	for _, path := range []string{"/api/auth/logout", "/api/sessions"} {
		r = httptest.NewRequest("POST", path, strings.NewReader(`{"url":"https://example.com","region":"US"}`))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(cookie)
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("cookie mutation without CSRF accepted", path, w.Code)
		}
	}
	past := time.Now().Add(-time.Hour)
	if err := store.ChangeAccess(owner, user.ID, accounts.AccessChange{Kind: "FREE", ExpiresAt: &past}); err != nil {
		t.Fatal(err)
	}
	cookie = loginCookie(t, h, user.Email, password)
	for _, path := range []string{"/account", "/notifications", "/pricing", "/api/account", "/api/notifications"} {
		if w := authRequest(h, "GET", path, nil, cookie, ""); w.Code != 200 {
			t.Fatal("expired user lost account pages", path, w.Code)
		}
	}
	if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "US"}, cookie, ""); w.Code != 403 || !strings.Contains(w.Body.String(), accounts.ErrAccess.Error()) {
		t.Fatal("expired access not enforced", w.Code, w.Body.String())
	}
	account := decodeAccount(t, authRequest(h, "GET", "/api/account", nil, cookie, ""))
	if account.Entitlement.CanStart || account.Entitlement.State != "EXPIRED" {
		t.Fatal("expiry state incorrect")
	}
	public, _ := json.Marshal(account)
	for _, secret := range []string{"password_hash", "auth_version", cookie.Value, "WEBSHARE_PASSWORD"} {
		if strings.Contains(string(public), secret) {
			t.Fatal("account leaked secret", secret)
		}
	}
	if w := authRequest(h, "POST", "/api/admin/users/"+user.ID+"/access", accounts.AccessChange{Kind: "FREE", Days: 2}, ownerCookie, ""); w.Code != 200 {
		t.Fatal("admin access extension", w.Code)
	}
}
func TestHTTPQuotasDurationAndNotificationsOwnership(t *testing.T) {
	h, store, service, owner, ownerCookie := authFixture(t, sessions.Options{Timeout: 5 * time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4, MaxGlobalSessions: 8})
	settings, _ := store.Settings()
	settings.FreeDailySessions = 2
	settings.FreeConcurrentSessions = 1
	settings.FreeSessionMinutes = 1
	if _, err := store.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	user, cookie, _ := signupHTTP(t, h, "limits@example.com")
	_, otherCookie, _ := signupHTTP(t, h, "other@example.com")
	first := createOwnedSession(t, h, cookie, "US")
	if first.ExpiresAt.Sub(first.CreatedAt) > time.Minute {
		t.Fatal("configured session duration ignored")
	}
	if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "US"}, cookie, ""); w.Code != 429 || !strings.Contains(w.Body.String(), "concurrent_limit") {
		t.Fatal("concurrent limit bypassed", w.Code)
	}
	if w := authRequest(h, "DELETE", "/api/sessions/"+first.ID, nil, cookie, first.AccessToken); w.Code != 204 {
		t.Fatal("end failed")
	}
	second := createOwnedSession(t, h, cookie, "US")
	service.DeleteOwned(second.ID, second.AccessToken, user.ID)
	if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "US"}, cookie, ""); w.Code != 429 || !strings.Contains(w.Body.String(), "daily_limit") {
		t.Fatal("daily limit bypassed", w.Code)
	}
	a := decodeAccount(t, authRequest(h, "GET", "/api/account", nil, cookie, ""))
	if a.SessionsToday != 2 || a.ActiveSessions != 0 {
		t.Fatal("usage counts wrong")
	}
	if err := store.ProcessNotifications(user.FreeExpiresAt.Add(-24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	notes, unread, err := store.Notifications(user.ID)
	if err != nil || unread != 1 {
		t.Fatal("unread count", err, unread)
	}
	if w := authRequest(h, "POST", "/api/notifications/"+notes[0].ID+"/read", nil, otherCookie, ""); w.Code != 403 {
		t.Fatal("cross-user mark read accepted", w.Code)
	}
	if w := authRequest(h, "GET", "/api/notifications?user_id="+user.ID, nil, otherCookie, ""); strings.Contains(w.Body.String(), notes[0].ID) {
		t.Fatal("notification IDOR")
	}
	if w := authRequest(h, "POST", "/api/notifications/read-all", nil, cookie, ""); w.Code != 204 {
		t.Fatal("mark all failed")
	}
	_, unread, _ = store.Notifications(user.ID)
	if unread != 0 {
		t.Fatal("badge did not clear")
	}
	// An ordinary admin may manage users but cannot create a SUPER_ADMIN or change the owner.
	_, adminCookie := createAccount(t, h, ownerCookie, "admin-limits@example.com", accounts.AdminRole)
	if w := authRequest(h, "PATCH", "/api/admin/users/"+user.ID, map[string]string{"role": "SUPER_ADMIN"}, adminCookie, ""); w.Code != 403 {
		t.Fatal("admin promoted super admin")
	}
	if w := authRequest(h, "PATCH", "/api/admin/users/"+user.ID, map[string]string{"status": "SUSPENDED"}, adminCookie, ""); w.Code != 200 {
		t.Fatal("suspension failed")
	}
}
func TestAccessExpiryEndsLiveSessionAndPreservesDailyUsage(t *testing.T) {
	h, store, service, owner, _ := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4, MaxGlobalSessions: 8})
	user, cookie, _ := signupHTTP(t, h, "short-access@example.com")
	expiry := time.Now().Add(300 * time.Millisecond)
	if err := store.ChangeAccess(owner, user.ID, accounts.AccessChange{Kind: "FREE", ExpiresAt: &expiry}); err != nil {
		t.Fatal(err)
	}
	w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "US"}, cookie, "")
	if w.Code != 201 {
		t.Fatal("short session", w.Code)
	}
	var session browser.Session
	json.Unmarshal(w.Body.Bytes(), &session)
	if !session.ExpiresAt.Equal(expiry) {
		t.Fatal("session outlives access")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if a, err := store.Account(user.ID); err == nil && a.ActiveSessions == 0 && a.SessionsToday == 1 {
			for _, s := range service.AdminSessions() {
				if s.ID == session.ID && s.Active {
					t.Fatal("expired browser still active")
				}
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expiry did not clean up usage")
}
