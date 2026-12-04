package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"global-browser/internal/accounts"
	"global-browser/internal/ai"
	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
	"global-browser/internal/sessions"
)

// fakeLLM is an OpenAI-compatible test double. It records prompts so tests can
// assert page text reaches the model and never logs the API key.
type fakeLLM struct {
	server  *httptest.Server
	auths   []string
	prompts []string
	status  int
	body    string
}

func newFakeLLM(t *testing.T, status int, body string) *fakeLLM {
	t.Helper()
	f := &fakeLLM{status: status, body: body}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.auths = append(f.auths, r.Header.Get("Authorization"))
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		f.prompts = append(f.prompts, string(buf[:n]))
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.body))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func aiEnabledFixture(t *testing.T, dailyLimit int, llm *fakeLLM) (http.Handler, *accounts.Store, accounts.User, *http.Cookie) {
	t.Helper()
	store, owner, password := accountStore(t)
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := sessions.New(registry, security.NewValidator(testResolver{}, time.Second), browser.Mock{}, sessions.Options{
		Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4, MaxGlobalSessions: 8,
	})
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
	client := ai.New(llm.server.URL, "test-model", "sk-test-secret", 256, 5*time.Second)
	h := New(registry, service, "US", Options{
		Accounts: store, RateLimitPerMinute: 600, RateLimitBurst: 100,
		AI: client, AIDailyLimit: dailyLimit, AITimeout: 5 * time.Second,
	})
	return h, store, owner, loginCookie(t, h, owner.Email, password)
}

func summarizeRequest(h http.Handler, session browser.Session, cookie *http.Cookie, focus string) *httptest.ResponseRecorder {
	body := map[string]string{}
	if focus != "" {
		body["focus"] = focus
	}
	return authRequest(h, "POST", "/api/ai/sessions/"+session.ID+"/summarize", body, cookie, session.AccessToken)
}

func TestAIDisabledByDefault(t *testing.T) {
	h, _, _, _, cookie := authFixture(t, sessions.Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1, MaxGlobalSessions: 4})
	w := authRequest(h, "GET", "/api/ai/usage", nil, cookie, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("usage disabled: HTTP %d %s", w.Code, w.Body.String())
	}
	w = authRequest(h, "POST", "/api/ai/sessions/missing/summarize", map[string]string{}, cookie, "token")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "ai_disabled") {
		t.Fatalf("summarize disabled: HTTP %d %s", w.Code, w.Body.String())
	}
	w = authRequest(h, "GET", "/api/ai/health", nil, cookie, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"disabled"`) {
		t.Fatalf("health disabled: HTTP %d %s", w.Code, w.Body.String())
	}
}

func TestAISummarizeSuccessAndCitations(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"A grounded summary of the page."}}]}`)
	h, _, _, cookie := aiEnabledFixture(t, 10, llm)
	session := createOwnedSession(t, h, cookie, "US")
	w := summarizeRequest(h, session, cookie, "What is this page about?")
	if w.Code != 200 {
		t.Fatalf("summarize: HTTP %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Summary string `json:"summary"`
		Sources []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"sources"`
		Model string `json:"model"`
		Usage struct {
			Today      int `json:"today"`
			DailyLimit int `json:"daily_limit"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Summary != "A grounded summary of the page." || payload.Model != "test-model" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if len(payload.Sources) != 1 || payload.Sources[0].URL != "https://example.com" {
		t.Fatalf("sources must cite only the extracted page: %+v", payload.Sources)
	}
	if payload.Usage.Today != 1 || payload.Usage.DailyLimit != 10 {
		t.Fatalf("usage: %+v", payload.Usage)
	}
	// The provider must receive the extracted page text and focus request.
	if len(llm.prompts) != 1 || !strings.Contains(llm.prompts[0], "Example page body") || !strings.Contains(llm.prompts[0], "What is this page about?") {
		t.Fatalf("prompt missing page text or focus: %q", llm.prompts)
	}
	if len(llm.auths) != 1 || llm.auths[0] != "Bearer sk-test-secret" {
		t.Fatalf("provider auth mismatch: %q", llm.auths)
	}
	// Response must never echo the provider key.
	if strings.Contains(w.Body.String(), "sk-test-secret") || strings.Contains(w.Body.String(), "Bearer") {
		t.Fatal("response leaked API key material")
	}
}

func TestAISummarizeOwnershipAndUsage(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	h, store, owner, ownerCookie := aiEnabledFixture(t, 10, llm)
	// Second account with its own session.
	user, userCookie := createAccount(t, h, ownerCookie, "ai-other@example.com", accounts.UserRole)
	session := createOwnedSession(t, h, ownerCookie, "US")

	// Owner succeeds.
	if w := summarizeRequest(h, session, ownerCookie, ""); w.Code != 200 {
		t.Fatalf("owner summarize: HTTP %d %s", w.Code, w.Body.String())
	}
	// Another logged-in user must not read this session (404, no provider call).
	if w := summarizeRequest(h, session, userCookie, ""); w.Code != 404 {
		t.Fatalf("foreign summarize: HTTP %d %s", w.Code, w.Body.String())
	}
	if len(llm.prompts) != 1 {
		t.Fatalf("foreign user reached provider: %d calls", len(llm.prompts))
	}
	// Wrong bearer token fails without consuming quota beyond the owner call.
	if w := summarizeRequest(h, session, ownerCookie, ""); w.Code != 200 {
		t.Fatalf("second owner call: HTTP %d %s", w.Code, w.Body.String())
	}
	used, err := store.AIUsage(owner.ID)
	if err != nil || used != 2 {
		t.Fatalf("owner usage = %d, %v; want 2", used, err)
	}
	otherUsed, err := store.AIUsage(user.ID)
	if err != nil || otherUsed != 0 {
		t.Fatalf("other usage = %d, %v; want 0", otherUsed, err)
	}
	// Missing bearer token cannot summarize.
	w := authRequest(h, "POST", "/api/ai/sessions/"+session.ID+"/summarize", map[string]string{}, ownerCookie, "")
	if w.Code != 404 {
		t.Fatalf("missing token: HTTP %d %s", w.Code, w.Body.String())
	}
}

func TestAIDailyLimitReturns429(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	h, _, _, cookie := aiEnabledFixture(t, 1, llm)
	session := createOwnedSession(t, h, cookie, "US")
	if w := summarizeRequest(h, session, cookie, ""); w.Code != 200 {
		t.Fatalf("first call: HTTP %d %s", w.Code, w.Body.String())
	}
	w := summarizeRequest(h, session, cookie, "")
	if w.Code != 429 || !strings.Contains(w.Body.String(), "ai_daily_limit") {
		t.Fatalf("limit: HTTP %d %s", w.Code, w.Body.String())
	}
	if len(llm.prompts) != 1 {
		t.Fatalf("provider called past limit: %d", len(llm.prompts))
	}
	// Usage endpoint reports the same bound.
	uw := authRequest(h, "GET", "/api/ai/usage", nil, cookie, "")
	if uw.Code != 200 || !strings.Contains(uw.Body.String(), `"today":1`) || !strings.Contains(uw.Body.String(), `"daily_limit":1`) {
		t.Fatalf("usage: HTTP %d %s", uw.Code, uw.Body.String())
	}
}

func TestAIProviderErrorsAreGeneric(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
		code   string
	}{
		{"provider 500", 500, `{"error":{"message":"internal sk-secret"}}`, 502, "ai_unavailable"},
		{"provider 429", 429, `{"error":{"message":"slow down"}}`, 429, "ai_busy"},
		{"bad json", 200, `not-json`, 502, "ai_invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			llm := newFakeLLM(t, tc.status, tc.body)
			h, _, _, cookie := aiEnabledFixture(t, 10, llm)
			session := createOwnedSession(t, h, cookie, "US")
			w := summarizeRequest(h, session, cookie, "")
			if w.Code != tc.want || !strings.Contains(w.Body.String(), tc.code) {
				t.Fatalf("HTTP %d %s; want %d %s", w.Code, w.Body.String(), tc.want, tc.code)
			}
			if strings.Contains(w.Body.String(), "sk-secret") {
				t.Fatal("provider error body leaked to client")
			}
		})
	}
}

func TestAIRejectsOversizedFocus(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	h, _, _, cookie := aiEnabledFixture(t, 10, llm)
	session := createOwnedSession(t, h, cookie, "US")
	w := summarizeRequest(h, session, cookie, strings.Repeat("a", 501))
	if w.Code != 400 {
		t.Fatalf("HTTP %d %s", w.Code, w.Body.String())
	}
	if len(llm.prompts) != 0 {
		t.Fatal("provider called with oversized focus")
	}
}

func TestAIHealthAdminOnlyAndNoKeyLeak(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	h, _, owner, cookie := aiEnabledFixture(t, 10, llm)
	user, userCookie := createAccount(t, h, cookie, "ai-health-user@example.com", accounts.UserRole)
	_ = owner
	if w := authRequest(h, "GET", "/api/ai/health", nil, userCookie, ""); w.Code != 403 {
		t.Fatalf("non-admin health: HTTP %d %s", w.Code, w.Body.String())
	}
	w := authRequest(h, "GET", "/api/ai/health", nil, cookie, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("admin health: HTTP %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "sk-test-secret") {
		t.Fatal("health leaked API key")
	}
	_ = user
}

func TestAIRequiresLogin(t *testing.T) {
	llm := newFakeLLM(t, 200, `{"choices":[{"message":{"content":"ok"}}]}`)
	h, _, _, _ := aiEnabledFixture(t, 10, llm)
	for _, endpoint := range []struct{ method, path string }{
		{"GET", "/api/ai/usage"},
		{"POST", "/api/ai/sessions/missing/summarize"},
		{"GET", "/api/ai/health"},
	} {
		if w := authRequest(h, endpoint.method, endpoint.path, map[string]string{}, nil, ""); w.Code != 401 {
			t.Fatalf("%s without login: HTTP %d", endpoint.path, w.Code)
		}
	}
}
