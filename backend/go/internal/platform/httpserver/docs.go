package httpserver

import (
	"fmt"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// DevelopmentDocs loads only public files at startup. Never serve the mounted
// contracts directory or derive a filesystem path from a request.
func DevelopmentDocs(environment string, files fs.FS) (RouteRegistrar, error) {
	if environment != "development" {
		return nil, nil
	}
	routes := make(map[string]http.HandlerFunc)
	for _, asset := range []struct{ path, file, mediaType string }{
		{"/docs", "index.html", "text/html; charset=utf-8"},
		{"/docs/init.js", "init.js", "text/javascript; charset=utf-8"},
		{"/docs/docs.css", "docs.css", "text/css; charset=utf-8"},
		{"/docs/swagger-ui.css", "swagger-ui.css", "text/css; charset=utf-8"},
		{"/docs/swagger-ui-bundle.js", "swagger-ui-bundle.js", "text/javascript; charset=utf-8"},
		{"/openapi/identity.yaml", "openapi/core-01-identity.yaml", "application/yaml"},
		{"/openapi/health.yaml", "openapi/health.yaml", "application/yaml"},
	} {
		body, err := fs.ReadFile(files, asset.file)
		if err != nil {
			return nil, fmt.Errorf("load development docs: %w", err)
		}
		if len(body) == 0 {
			return nil, fmt.Errorf("empty documentation file: %s", asset.file)
		}
		routes[asset.path] = func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", asset.mediaType)
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Referrer-Policy", "same-origin")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(body)
			}
		}
	}
	routes["/docs/"] = routes["/docs"]
	return func(r chi.Router) {
		for path, serve := range routes {
			r.Get(path, serve)
			r.Head(path, serve)
		}
	}, nil
}
