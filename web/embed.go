// Package web embeds the static UI so a built server has no frontend dependency.
package web

import (
	"embed"
	"net/http"
)

//go:embed public/*
var assets embed.FS

func Handler() http.Handler {
	files := map[string]string{
		"/": "index.html", "/index.html": "index.html", "/browser": "index.html",
		"/signup": "pages.html", "/login": "pages.html", "/pricing": "pages.html", "/account": "pages.html", "/notifications": "pages.html", "/pages.js": "pages.js", "/shared.js": "shared.js",
		"/styles.css": "styles.css", "/app.js": "app.js", "/country.js": "country.js", "/viewer.js": "viewer.js", "/routing.js": "routing.js", "/ai.js": "ai.js",
		"/admin": "admin.html", "/admin.html": "admin.html", "/admin.js": "admin.js",
		"/settings": "settings.html", "/settings.js": "settings.js",
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		data, err := assets.ReadFile("public/" + name)
		if err != nil {
			http.Error(w, "asset unavailable", http.StatusInternalServerError)
			return
		}
		switch name {
		case "index.html", "admin.html", "pages.html", "settings.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case "styles.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		default:
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	})
}
