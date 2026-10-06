package api

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"global-browser/internal/accounts"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

func randomPassword(t *testing.T) string {
	t.Helper()
	var data [24]byte
	if _, err := rand.Read(data[:]); err != nil {
		t.Fatal("password generation failed")
	}
	return hex.EncodeToString(data[:])
}

func accountStore(t *testing.T) (*accounts.Store, accounts.User, string) {
	t.Helper()
	store, err := accounts.Open(t.TempDir(), 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	password := randomPassword(t)
	owner, err := store.CreateOwner(accounts.DefaultOwnerEmail, password)
	if err != nil {
		t.Fatal(err)
	}
	return store, owner, password
}

// Use the same token exchange as the browser and CLI clients.
func prepareCSRF(h http.Handler, r *http.Request) {
	if r.Method == "GET" || r.Method == "HEAD" {
		return
	}
	target := "http://" + r.Host + "/api/auth/csrf"
	if r.TLS != nil {
		target = "https://" + r.Host + "/api/auth/csrf"
	}
	get := httptest.NewRequest("GET", target, nil)
	for _, c := range r.Cookies() {
		get.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, get)
	var data struct {
		Token string `json:"csrf_token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &data)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	r.Header.Set("X-CSRF-Token", data.Token)
}

func authRequest(h http.Handler, method, path string, body any, cookie *http.Cookie, token string) *httptest.ResponseRecorder {
	var encoded []byte
	if body != nil {
		encoded, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(encoded)))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	prepareCSRF(h, r)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func loginCookie(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	w := authRequest(h, "POST", "/api/auth/login", map[string]string{"email": email, "password": password}, nil, "")
	if w.Code != 200 {
		t.Fatalf("login failed: HTTP %d", w.Code)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == authCookie {
			return cookie
		}
	}
	t.Fatal("login cookie missing")
	return nil
}

// Legacy transport regressions run as a real logged-in account. Authorization
// regressions below use the raw handler, including requests without a cookie.
func loggedInTransport(h http.Handler, cookie *http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		if _, err := r.Cookie(authCookie); err != nil {
			r.AddCookie(cookie)
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("X-CSRF-Token") == "" {
			if c, err := r.Cookie(authCookie); err == nil {
				r.Header.Set("X-CSRF-Token", csrfFor(c.Value))
			}
		}
		h.ServeHTTP(w, r)
	})
}

func authFixture(t *testing.T, limits sessions.Options) (http.Handler, *accounts.Store, *sessions.Service, accounts.User, *http.Cookie) {
	t.Helper()
	store, owner, password := accountStore(t)
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := sessions.New(registry, security.NewValidator(testResolver{}, time.Second), browser.Mock{}, limits)
	t.Cleanup(service.Close)
	configuration, err := store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	configuration.FreeModeEnabled = true
	configuration.FreeAccessDays = 7
	configuration.FreeDailySessions = 100
	configuration.FreeConcurrentSessions = 32
	if _, err := store.UpdateSettings(owner, configuration); err != nil {
		t.Fatal(err)
	}
	h := New(registry, service, "US", Options{Accounts: store, RateLimitPerMinute: 600, RateLimitBurst: 100})
	return h, store, service, owner, loginCookie(t, h, owner.Email, password)
}

func createAccount(t *testing.T, h http.Handler, actor *http.Cookie, email, role string) (accounts.User, *http.Cookie) {
	t.Helper()
	password := randomPassword(t)
	w := authRequest(h, "POST", "/api/admin/users", map[string]string{"email": email, "password": password, "role": role}, actor, "")
	if w.Code != 201 {
		t.Fatalf("account creation failed: HTTP %d", w.Code)
	}
	var response struct {
		User accounts.User `json:"user"`
	}
	if json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatal("invalid account response")
	}
	if strings.Contains(w.Body.String(), password) || strings.Contains(w.Body.String(), "password_hash") {
		t.Fatal("account response leaked password")
	}
	return response.User, loginCookie(t, h, email, password)
}

func createOwnedSession(t *testing.T, h http.Handler, cookie *http.Cookie, region string) browser.Session {
	t.Helper()
	w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": region}, cookie, "")
	if w.Code != 201 {
		t.Fatalf("session creation failed: HTTP %d", w.Code)
	}
	var session browser.Session
	if json.Unmarshal(w.Body.Bytes(), &session) != nil || session.ID == "" || session.AccessToken == "" {
		t.Fatal("invalid session response")
	}
	return session
}

func TestAuthenticationRolesAndAccountManagement(t *testing.T) {
	h, _, _, owner, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1, MaxGlobalSessions: 8})
	user, userCookie := createAccount(t, h, ownerCookie, "user@example.com", accounts.UserRole)
	admin, adminCookie := createAccount(t, h, ownerCookie, "admin@example.com", accounts.AdminRole)
	for _, role := range []string{accounts.AdminRole, accounts.SuperAdminRole} {
		w := authRequest(h, "POST", "/api/admin/users", map[string]string{"email": "escalation@example.com", "password": randomPassword(t), "role": role}, adminCookie, "")
		if w.Code != 403 {
			t.Fatal("administrator created privileged account")
		}
	}
	for _, endpoint := range []struct{ method, path string }{
		{"GET", "/api/auth/me"}, {"POST", "/api/sessions"}, {"GET", "/api/sessions/missing"}, {"DELETE", "/api/sessions/missing"}, {"GET", "/api/sessions/missing/ws"},
		{"GET", "/admin"}, {"GET", "/admin.html"}, {"GET", "/api/admin/users"}, {"POST", "/api/admin/users"}, {"PATCH", "/api/admin/users/" + user.ID}, {"GET", "/api/admin/sessions"}, {"DELETE", "/api/admin/sessions/missing"}, {"GET", "/api/admin/system"},
	} {
		if w := authRequest(h, endpoint.method, endpoint.path, nil, nil, ""); w.Code != 401 {
			t.Fatalf("anonymous access: %s HTTP %d", endpoint.path, w.Code)
		}
		if strings.HasPrefix(endpoint.path, "/api/admin/") || strings.HasPrefix(endpoint.path, "/admin") {
			if w := authRequest(h, endpoint.method, endpoint.path, nil, userCookie, ""); w.Code != 403 {
				t.Fatalf("normal user accessed admin endpoint: %s HTTP %d", endpoint.path, w.Code)
			}
		}
	}
	for _, path := range []string{"/admin", "/admin.html", "/api/admin/users", "/api/admin/sessions", "/api/admin/system"} {
		if w := authRequest(h, "GET", path, nil, ownerCookie, ""); w.Code != 200 {
			t.Fatalf("owner admin access failed: %s HTTP %d", path, w.Code)
		}
		if w := authRequest(h, "GET", path, nil, adminCookie, ""); w.Code != 200 {
			t.Fatalf("administrator access failed: %s HTTP %d", path, w.Code)
		}
	}
	for _, tc := range []struct {
		actor            *http.Cookie
		id, role, status string
		want             int
	}{
		{ownerCookie, owner.ID, accounts.UserRole, accounts.Disabled, 403},
		{adminCookie, owner.ID, "", accounts.Disabled, 403},
		{adminCookie, admin.ID, accounts.UserRole, "", 403},
		{adminCookie, user.ID, accounts.AdminRole, "", 403},
		{ownerCookie, user.ID, accounts.SuperAdminRole, "", 403},
		{ownerCookie, user.ID, accounts.AdminRole, "", 200},
		{adminCookie, user.ID, "", accounts.Disabled, 403},
		{ownerCookie, user.ID, accounts.UserRole, accounts.Disabled, 200},
		{ownerCookie, user.ID, "", accounts.Enabled, 200},
	} {
		w := authRequest(h, "PATCH", "/api/admin/users/"+tc.id, map[string]string{"role": tc.role, "status": tc.status}, tc.actor, "")
		if w.Code != tc.want {
			t.Fatalf("account permission check: HTTP %d want %d", w.Code, tc.want)
		}
	}
	if w := authRequest(h, "GET", "/api/auth/me", nil, userCookie, ""); w.Code != 401 {
		t.Fatal("account update did not revoke login")
	}
}

func TestLoginCookiesAndCrossOriginSafety(t *testing.T) {
	h, store, _, owner, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1, MaxGlobalSessions: 4})
	password := randomPassword(t)
	if _, err := store.CreateOwner(owner.Email, password); err != nil {
		t.Fatal(err)
	}
	ownerCookie = loginCookie(t, h, owner.Email, password)
	if !ownerCookie.HttpOnly || ownerCookie.Secure || ownerCookie.SameSite != http.SameSiteStrictMode || ownerCookie.Path != "/" || ownerCookie.MaxAge != int(store.Timeout().Seconds()) {
		t.Fatal("local cookie protection missing")
	}
	body, _ := json.Marshal(map[string]string{"email": owner.Email, "password": password})
	r := httptest.NewRequest("POST", "https://example.com/api/auth/login", strings.NewReader(string(body)))
	r.TLS = &tls.ConnectionState{}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://example.com")
	prepareCSRF(h, r)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !w.Result().Cookies()[0].Secure {
		t.Fatal("HTTPS cookie missing Secure")
	}
	if strings.Contains(w.Body.String(), password) || strings.Contains(w.Body.String(), ownerCookie.Value) {
		t.Fatal("login response leaked a secret")
	}
	var invalidBody string
	for _, email := range []string{owner.Email, "unknown@example.com"} {
		w := authRequest(h, "POST", "/api/auth/login", map[string]string{"email": email, "password": randomPassword(t)}, nil, "")
		if w.Code != 401 {
			t.Fatal("incorrect login accepted")
		}
		if invalidBody != "" && invalidBody != w.Body.String() {
			t.Fatal("login reveals account existence")
		}
		invalidBody = w.Body.String()
	}
	for _, endpoint := range []struct{ method, path string }{{"POST", "/api/auth/login"}, {"POST", "/api/auth/logout"}, {"POST", "/api/admin/users"}, {"PATCH", "/api/admin/users/missing"}, {"DELETE", "/api/admin/sessions/missing"}} {
		r := httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://foreign.example.com")
		r.AddCookie(ownerCookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("cross-origin mutation accepted: %s", endpoint.path)
		}
	}
	for _, tc := range []struct {
		body, media string
		want        int
	}{
		{`{}`, "text/plain", 415}, {`{`, "application/json", 400},
		{`{"email":"unknown@example.com","password":""} {}`, "application/json", 400},
		{`{"email":"unknown@example.com","password":"","role":"SUPER_ADMIN"}`, "application/json", 400},
		{strings.Repeat("x", 5000), "application/json", 400},
		{`{"password":"` + strings.Repeat("x", 5000) + `"}`, "application/json", 413},
	} {
		r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("login input check: HTTP %d want %d", w.Code, tc.want)
		}
	}
}

func TestSuperAdminQuotasRegionsAndGlobalSafety(t *testing.T) {
	h, _, _, owner, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1, MaxGlobalSessions: 6})
	user, userCookie := createAccount(t, h, ownerCookie, "user@example.com", accounts.UserRole)
	normal := createOwnedSession(t, h, userCookie, "US")
	if normal.Unlimited || normal.ExpiresAt.IsZero() || normal.OwnerID != user.ID {
		t.Fatal("normal user limits not applied")
	}
	if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "GB"}, userCookie, ""); w.Code != 429 {
		t.Fatal("normal user quota not applied")
	}
	for _, region := range []string{"US", "GB", "DE", "ES", "JP"} {
		session := createOwnedSession(t, h, ownerCookie, region)
		if !session.Unlimited || !session.ExpiresAt.IsZero() || session.OwnerID != owner.ID {
			t.Fatal("owner quota bypass not applied")
		}
	}
	if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": "https://example.com", "region": "US"}, ownerCookie, ""); w.Code != 429 {
		t.Fatal("owner bypassed global capacity")
	}
	for _, destination := range []string{"http://127.0.0.1", "http://localhost", "http://169.254.169.254", "http://10.0.0.1", "http://[::1]", "http://[fd00::1]", "file:///etc/passwd"} {
		if w := authRequest(h, "POST", "/api/sessions", map[string]string{"url": destination, "region": "US"}, ownerCookie, ""); w.Code != 400 {
			t.Fatalf("owner SSRF check failed: HTTP %d", w.Code)
		}
	}
	w := authRequest(h, "GET", "/api/admin/users", nil, ownerCookie, "")
	var list struct {
		Users []accounts.User `json:"users"`
	}
	if json.Unmarshal(w.Body.Bytes(), &list) != nil {
		t.Fatal("invalid user list")
	}
	for _, u := range list.Users {
		if u.ID == owner.ID && u.TotalSessions != 5 {
			t.Fatal("owner session totals missing")
		}
	}
}

func TestSessionOwnershipAdminTerminationAndLogout(t *testing.T) {
	h, _, service, _, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 2, MaxGlobalSessions: 6})
	user, userCookie := createAccount(t, h, ownerCookie, "first@example.com", accounts.UserRole)
	_, otherCookie := createAccount(t, h, ownerCookie, "second@example.com", accounts.UserRole)
	_, adminCookie := createAccount(t, h, ownerCookie, "admin@example.com", accounts.AdminRole)
	session := createOwnedSession(t, h, userCookie, "US")
	for _, cookie := range []*http.Cookie{otherCookie, ownerCookie, adminCookie} {
		for _, method := range []string{"GET", "DELETE"} {
			if w := authRequest(h, method, "/api/sessions/"+session.ID, nil, cookie, session.AccessToken); w.Code != 404 {
				t.Fatal("another account accessed owned session")
			}
		}
	}
	if w := authRequest(h, "GET", "/api/sessions/"+session.ID, nil, userCookie, session.AccessToken); w.Code != 200 {
		t.Fatal("owner could not read session")
	}
	for _, cookie := range []*http.Cookie{ownerCookie, adminCookie} {
		w := authRequest(h, "GET", "/api/admin/sessions", nil, cookie, "")
		if w.Code != 200 || strings.Contains(w.Body.String(), session.AccessToken) || strings.Contains(w.Body.String(), session.URL) {
			t.Fatal("admin session listing failed or leaked session data")
		}
	}
	ownerSession := createOwnedSession(t, h, ownerCookie, "GB")
	if w := authRequest(h, "DELETE", "/api/admin/sessions/"+ownerSession.ID, nil, adminCookie, ""); w.Code != 403 {
		t.Fatal("administrator terminated owner session")
	}
	if w := authRequest(h, "DELETE", "/api/admin/sessions/"+session.ID, nil, adminCookie, ""); w.Code != 204 {
		t.Fatal("administrator cannot terminate user session")
	}
	if w := authRequest(h, "DELETE", "/api/admin/sessions/"+ownerSession.ID, nil, ownerCookie, ""); w.Code != 204 {
		t.Fatal("owner cannot terminate session")
	}
	createOwnedSession(t, h, userCookie, "JP")
	if w := authRequest(h, "POST", "/api/auth/logout", nil, userCookie, ""); w.Code != 204 {
		t.Fatal("logout failed")
	}
	if w := authRequest(h, "GET", "/api/auth/me", nil, userCookie, ""); w.Code != 401 {
		t.Fatal("logged-out account authenticated")
	}
	for _, s := range service.AdminSessions() {
		if s.OwnerID == user.ID && s.Active {
			t.Fatal("logout left active user session")
		}
	}
}

func TestWebSocketRejectsAnotherUsersSessionAndClosesOnDisable(t *testing.T) {
	h, _, _, _, ownerCookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 2, MaxGlobalSessions: 4})
	user, userCookie := createAccount(t, h, ownerCookie, "first@example.com", accounts.UserRole)
	_, otherCookie := createAccount(t, h, ownerCookie, "second@example.com", accounts.UserRole)
	session := createOwnedSession(t, h, userCookie, "US")
	server := httptest.NewServer(h)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/sessions/" + session.ID + "/ws"
	dial := func(cookie *http.Cookie) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {server.URL}, "Cookie": {cookie.String()}}})
		if err != nil {
			t.Fatal("authenticated websocket dial failed")
		}
		t.Cleanup(func() { conn.CloseNow() })
		if wsjson.Write(ctx, conn, map[string]string{"type": "authenticate", "token": session.AccessToken}) != nil {
			t.Fatal("websocket authentication write failed")
		}
		return conn
	}
	other := dial(otherCookie)
	if _, _, err := other.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("other user controlled session")
	}
	conn := dial(userCookie)
	var ready map[string]any
	if wsjson.Read(ctx, conn, &ready) != nil || ready["type"] != "ready" {
		t.Fatal("session owner could not connect")
	}
	if w := authRequest(h, "PATCH", "/api/admin/users/"+user.ID, map[string]string{"status": accounts.Disabled}, ownerCookie, ""); w.Code != 200 {
		t.Fatal("disable failed")
	}
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatal("revocation did not close websocket promptly")
			}
			break
		}
	}
	if w := authRequest(h, "GET", "/api/sessions/"+session.ID, nil, userCookie, session.AccessToken); w.Code != 401 {
		t.Fatal("disabled user accessed session")
	}
}
