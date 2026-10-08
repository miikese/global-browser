package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthProbeChecksResponseAndNeverFollowsRedirects(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		pass   bool
	}{{200, `{"status":"ok"}`, true}, {200, `{"status":"down"}`, false}, {503, `{"status":"ok"}`, false}, {302, ``, false}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/health" {
				t.Error("unexpected probe path")
			}
			w.Header().Set("Location", "http://169.254.169.254/")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		err := healthCheck(strings.TrimPrefix(server.URL, "http://"))
		server.Close()
		if (err == nil) != tc.pass {
			t.Fatalf("status %d: %v", tc.status, err)
		}
	}
}
