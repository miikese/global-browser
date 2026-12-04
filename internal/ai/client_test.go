package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompleteSuccessAndHeaders(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "  grounded answer  "}}},
		})
	}))
	defer server.Close()
	c := New(server.URL+"/v1", "test-model", "secret-key", 256, 5*time.Second)
	got, err := c.Complete(context.Background(), "system", "user")
	if err != nil || got != "grounded answer" {
		t.Fatalf("got %q, %v", got, err)
	}
	if gotAuth != "Bearer secret-key" || gotPath != "/v1/chat/completions" {
		t.Fatalf("auth=%q path=%q", gotAuth, gotPath)
	}
	if gotBody.Model != "test-model" || gotBody.MaxTokens != 256 || len(gotBody.Messages) != 2 {
		t.Fatalf("unexpected request: %+v", gotBody)
	}
	if c.Model() != "test-model" {
		t.Fatal("model mismatch")
	}
}

func TestCompleteOmitsEmptyKey(t *testing.T) {
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()
	c := New(server.URL, "m", "", 128, 5*time.Second)
	if _, err := c.Complete(context.Background(), "s", "u"); err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		t.Fatalf("empty key must not send Authorization, got %q", auth)
	}
}

func TestCompleteErrorMappingNeverLeaksKey(t *testing.T) {
	key := "sk-super-secret-key"
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{429, `{"error":{"message":"rate limited ` + key + `"}}`, ErrRateLimited},
		{500, `{"error":{"message":"boom ` + key + `"}}`, ErrUnavailable},
		{200, `not-json`, ErrInvalid},
		{200, `{"choices":[]}`, ErrInvalid},
		{200, `{"choices":[{"message":{"content":"  "}}]}`, ErrInvalid},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		c := New(server.URL, "m", key, 128, 5*time.Second)
		_, err := c.Complete(context.Background(), "s", "u")
		if !errors.Is(err, tc.want) {
			t.Fatalf("status %d: got %v, want %v", tc.status, err, tc.want)
		}
		if strings.Contains(err.Error(), key) {
			t.Fatalf("API key leaked in error: %v", err)
		}
		server.Close()
	}
}

func TestCompleteTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer server.Close()
	c := New(server.URL, "m", "k", 128, 10*time.Millisecond)
	if _, err := c.Complete(context.Background(), "s", "u"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}
