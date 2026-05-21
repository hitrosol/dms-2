package httpserver

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// staticFS is populated by the Dockerfile copying React build output to webdist/.
// During Go-only dev (no React build), embed is empty.
//
//go:embed all:webdist
var staticFS embed.FS

// StaticHandler serves the React SPA. Routes that don't exist as a file
// fall back to index.html (for client-side routing).
func StaticHandler() http.Handler {
	sub, err := fs.Sub(staticFS, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try the requested path first.
		// If file does not exist (or is a directory), serve index.html for SPA routing.
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		f, err := sub.Open(path)
		if err != nil {
			r2 := *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, &r2)
			return
		}
		stat, _ := f.Stat()
		_ = f.Close()
		if stat != nil && stat.IsDir() {
			r2 := *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, &r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
