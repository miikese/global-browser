package security

import "testing"

func TestParseOrigin(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"https://BROWSER.example.com:443", "https://browser.example.com"},
		{"http://localhost:80", "http://localhost"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"http://[0:0:0:0:0:0:0:1]:8080", "http://[::1]:8080"},
		{"https://[2001:db8::1]:443", "https://[2001:db8::1]"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseOrigin(tc.input)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	for _, invalid := range []string{"", "null", "https://*.trycloudflare.com", "https://example.com?", "https://example.com#", "https://example.com/", "https://example.com\\evil", "https://example.com https://other.example.com", "https://[::1%25eth0]", "http://::1", "https://[localhost]", "https://example.com:65536", "https://example.com:\n443"} {
		t.Run("invalid/"+invalid, func(t *testing.T) {
			if _, err := ParseOrigin(invalid); err == nil {
				t.Fatal("invalid origin accepted")
			}
		})
	}
}
