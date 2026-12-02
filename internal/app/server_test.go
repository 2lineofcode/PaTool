package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestServerFrontendHealthAndMutationProtection(t *testing.T) {
	server := NewServer(fstest.MapFS{"index.html": {Data: []byte("patool frontend")}, "assets/app.js": {Data: []byte("console.log('patool')")}})
	for _, test := range []struct{ path, body string }{{"/healthz", "ok"}, {"/", "patool frontend"}, {"/assets/app.js", "console.log('patool')"}} {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest("GET", test.path, nil))
		if response.Code != 200 || response.Body.String() != test.body {
			t.Fatalf("%s: %d %s", test.path, response.Code, response.Body.String())
		}
	}
	for _, path := range []string{"/api/files/upload", "/api/files/action", "/api/compress", "/api/compress/presets", "/api/compress/presets/a15aad55-38b9-43d7-90f5-e87e96980d02/remove", "/api/compress/a15aad55-38b9-43d7-90f5-e87e96980d02/remove", "/api/compress/a15aad55-38b9-43d7-90f5-e87e96980d02/cancel", "/api/subtitles", "/api/kiyo", "/api/kiyo/0123456789abcdef0123456789abcdef/cancel"} {
		request := httptest.NewRequest("POST", path, strings.NewReader("{}"))
		request.Header.Set("Sec-Fetch-Site", "cross-site")
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s: cross-origin mutation returned %d", path, response.Code)
		}
	}
}
