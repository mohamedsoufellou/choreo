// Package assets embeds the Studio web UI build output.
package assets

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist/*
var distEmbed embed.FS

// RegisterStatic serves the embedded Studio SPA from mux.
func RegisterStatic(mux *http.ServeMux) {
	sub, err := fs.Sub(distEmbed, "dist")
	if err != nil {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "studio UI not embedded; run make studio-frontend", http.StatusServiceUnavailable)
		})
		return
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws/") || strings.HasPrefix(r.URL.Path, "/reports/") {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			serveIndex(w, sub)
			return
		}
		if _, err := sub.Open(path); err != nil {
			serveIndex(w, sub)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func serveIndex(w http.ResponseWriter, sub fs.FS) {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "index.html missing; run make studio-frontend", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}
