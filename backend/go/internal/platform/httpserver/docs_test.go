package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func docsFixture() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                    {Data: []byte("<html>HealthOS</html>")},
		"init.js":                       {Data: []byte("init")},
		"docs.css":                      {Data: []byte("styles")},
		"swagger-ui.css":                {Data: []byte("swagger styles")},
		"swagger-ui-bundle.js":          {Data: []byte("bundle")},
		"openapi/core-01-identity.yaml": {Data: []byte("openapi: 3.1.0")},
		"openapi/health.yaml":           {Data: []byte("openapi: 3.0.3")},
		"openapi/private.yaml":          {Data: []byte("unlisted")},
	}
}

func TestDocsDisabledOutsideDevelopment(t *testing.T) {
	for _, env := range []string{"production", "test", ""} {
		register, err := DevelopmentDocs(env, nil)
		if err != nil || register != nil {
			t.Fatalf("unexpected registration for %q", env)
		}
		for _, path := range []string{"/docs", "/docs/swagger-ui-bundle.js", "/openapi/identity.yaml", "/openapi/health.yaml"} {
			w := httptest.NewRecorder()
			New(nil, register).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("%q exposed %s", env, path)
			}
		}
	}
}

func TestDocsRequireCompleteAssets(t *testing.T) {
	files := docsFixture()
	delete(files, "openapi/health.yaml")
	if register, err := DevelopmentDocs("development", files); err == nil || register != nil {
		t.Fatal("missing contract accepted")
	}
	files["openapi/health.yaml"] = &fstest.MapFile{}
	if register, err := DevelopmentDocs("development", files); err == nil || register != nil {
		t.Fatal("empty contract accepted")
	}
}

func TestDocsRoutes(t *testing.T) {
	files := docsFixture()
	register, err := DevelopmentDocs("development", files)
	if err != nil {
		t.Fatal(err)
	}
	handler := New(nil, register)
	for _, tc := range []struct{ path, file, media string }{
		{"/docs", "index.html", "text/html"},
		{"/docs/", "index.html", "text/html"},
		{"/docs/init.js", "init.js", "text/javascript"},
		{"/docs/docs.css", "docs.css", "text/css"},
		{"/docs/swagger-ui.css", "swagger-ui.css", "text/css"},
		{"/docs/swagger-ui-bundle.js", "swagger-ui-bundle.js", "text/javascript"},
		{"/openapi/identity.yaml", "openapi/core-01-identity.yaml", "application/yaml"},
		{"/openapi/health.yaml", "openapi/health.yaml", "application/yaml"},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(method, tc.path, nil))
			want := string(files[tc.file].Data)
			h := w.Header()
			if w.Code != 200 || !strings.HasPrefix(h.Get("Content-Type"), tc.media) ||
				h.Get("Content-Length") != strconv.Itoa(len(want)) ||
				h.Get("Cache-Control") != "no-store" || h.Get(RequestIDHeader) == "" ||
				h.Get("Access-Control-Allow-Origin") != "" ||
				!strings.Contains(h.Get("Content-Security-Policy"), "connect-src 'self'") {
				t.Fatalf("%s %s: unexpected status or headers: %d %v", method, tc.path, w.Code, h)
			}
			if method == "HEAD" {
				want = ""
			}
			if w.Body.String() != want {
				t.Fatalf("%s %s: incorrect body", method, tc.path)
			}
		}
	}
	for _, path := range []string{"/docs/unknown", "/docs/../openapi/private.yaml", "/openapi/", "/openapi/private.yaml"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 || !strings.Contains(w.Body.String(), `"error_code":"not_found"`) {
			t.Fatalf("unexpected response for %s", path)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "/docs", nil))
	if w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("unexpected POST result: %d %v", w.Code, w.Header())
	}
}
