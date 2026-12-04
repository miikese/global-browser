package api

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"global-browser/internal/security"
)

type requestInfoKey struct{}
type requestInfo struct{ scheme, host, clientIP string }

// Only the immediate, explicitly trusted peer can supply forwarding metadata.
// Untrusted forwarding headers never influence origin checks or cookie security.
func forwarded(trusted []netip.Prefix, next http.Handler) http.Handler {
	contains := func(ip netip.Addr) bool {
		for _, prefix := range trusted {
			if prefix.Contains(ip.Unmap()) {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		peer, _ := netip.ParseAddr(host)
		info := requestInfo{scheme: "http", host: r.Host, clientIP: host}
		if r.TLS != nil {
			info.scheme = "https"
		}
		if peer.IsValid() && contains(peer) {
			if raw := strings.Join(r.Header.Values("X-Forwarded-Proto"), ","); raw != "" {
				if raw != "http" && raw != "https" {
					writeError(w, 400, "invalid_forwarded_headers", "invalid forwarded protocol")
					return
				}
				info.scheme = raw
			}
			if raw := strings.Join(r.Header.Values("X-Forwarded-Host"), ","); raw != "" {
				origin, err := security.ParseOrigin(info.scheme + "://" + raw)
				if err != nil {
					writeError(w, 400, "invalid_forwarded_headers", "invalid forwarded host")
					return
				}
				info.host = strings.TrimPrefix(origin, info.scheme+"://")
			}
			if raw := strings.Join(r.Header.Values("X-Forwarded-For"), ","); raw != "" {
				chain := strings.Split(raw, ",")
				if len(chain) > 32 {
					writeError(w, 400, "invalid_forwarded_headers", "forwarded address chain too long")
					return
				}
				ips := make([]netip.Addr, len(chain))
				for i, item := range chain {
					ip, err := netip.ParseAddr(strings.TrimSpace(item))
					if err != nil || ip.Zone() != "" {
						writeError(w, 400, "invalid_forwarded_headers", "invalid forwarded address")
						return
					}
					ips[i] = ip.Unmap()
				}
				// Strip trusted hops from the right; a spoofed leftmost address
				// cannot replace the first untrusted client in the chain.
				for i := len(ips) - 1; i >= 0; i-- {
					info.clientIP = ips[i].String()
					if !contains(ips[i]) {
						break
					}
				}
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info)))
	})
}

// Bound both session creation and WebSocket handshakes, including attempts with
// invalid tokens. The map is capped and pruned without a background goroutine.
func rateLimited(next http.Handler, perMinute, burst int) http.Handler {
	if perMinute <= 0 {
		perMinute = 30
	}
	if burst <= 0 {
		burst = 10
	}
	type bucket struct {
		tokens  float64
		updated time.Time
	}
	var mu sync.Mutex
	clients := make(map[string]bucket)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limited := r.Method == "POST" && (r.URL.Path == "/api/sessions" || r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/signup") || strings.HasPrefix(r.URL.Path, "/api/sessions/") || strings.HasPrefix(r.URL.Path, "/api/admin/") || strings.HasPrefix(r.URL.Path, "/api/ai/")
		if !limited {
			next.ServeHTTP(w, r)
			return
		}
		info, _ := r.Context().Value(requestInfoKey{}).(requestInfo)
		key := info.clientIP
		requestBurst, requestRate := burst, perMinute
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/admin/") {
			key += "|admin-read"
			requestBurst *= 4
			requestRate *= 4
		}
		now := time.Now()
		mu.Lock()
		b, exists := clients[key]
		if !exists && len(clients) >= 4096 {
			for ip, old := range clients {
				if now.Sub(old.updated) > 10*time.Minute {
					delete(clients, ip)
				}
			}
		}
		allowed := exists || len(clients) < 4096
		if allowed {
			if !exists {
				b.tokens = float64(requestBurst)
			} else {
				b.tokens = min(float64(requestBurst), b.tokens+now.Sub(b.updated).Minutes()*float64(requestRate))
			}
			b.updated = now
			allowed = b.tokens >= 1
			if allowed {
				b.tokens--
			}
			clients[key] = b
		}
		mu.Unlock()
		if !allowed {
			w.Header().Set("Retry-After", "60")
			writeError(w, 429, "rate_limited", "too many requests; try again shortly")
			return
		}
		next.ServeHTTP(w, r)
	})
}
