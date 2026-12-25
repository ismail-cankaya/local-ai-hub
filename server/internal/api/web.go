package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// web dosyayı sunar; uzantısız yollar arayüzün kendi adresleridir ve index.html alır.
func (s *server) web(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || path.Ext(name) == "" {
		name = "index.html"
	}
	if _, err := fs.Stat(s.Web, name); err != nil {
		if name == "index.html" {
			http.Error(w, "Web arayüzü derlenmemiş. Önce scripts/build.ps1 çalıştır.", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if path.Ext(name) == ".webmanifest" { // Windows bu türü bilmez
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	http.ServeFileFS(w, r, s.Web, name)
}
