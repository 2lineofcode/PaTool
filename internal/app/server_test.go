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
	for _, path := range []string{"/api/files/upload", "/api/files/action", "/api/compress", "/api/compress/presets", "/api/compress/presets/a15aad55-38b9-43d7-90f5-e87e96980d02/remove", "/api/compress/a15aad55-38b9-43d7-90f5-e87e96980d02/remove", "/api/compress/a15aad55-38b9-43d7-90f5-e87e96980d02/cancel", "/api/subtitles", "/api/subtitles/example/cancel", "/api/kiyo", "/api/kiyo/0123456789abcdef0123456789abcdef/cancel"} {
		request := httptest.NewRequest("POST", path, strings.NewReader("{}"))
		request.Header.Set("Sec-Fetch-Site", "cross-site")
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s: cross-origin mutation returned %d", path, response.Code)
		}
	}
	request := httptest.NewRequest(http.MethodDelete, "/api/files/trash", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Errorf("cross-origin Trash purge returned %d", response.Code)
	}
}

func TestFrontendGPUInfo(t *testing.T) {
	dist := fstest.MapFS{"index.html": {Data: []byte("<title>Patool</title>")}}
	for _, test := range []struct{ gpu, title, meta string }{
		{"NVIDIA RTX PRO 4000 Blackwell", "Patool — RTX PRO 4000", "NVIDIA RTX PRO 4000 Blackwell"},
		{"NVIDIA GeForce RTX 4070 SUPER", "Patool — RTX 4070 Super", "NVIDIA GeForce RTX 4070 SUPER"},
		{"NVIDIA H200", "Patool — H200", "NVIDIA H200"},
		{`NVIDIA "Test" <GPU>`, "Patool — &#34;Test&#34; &lt;GPU&gt;", "NVIDIA &#34;Test&#34; &lt;GPU&gt;"},
		{"", "Patool", ""},
	} {
		handler := frontendHandler(dist, test.gpu)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?folder=Zample", nil))
		want := "<title>" + test.title + "</title>"
		if test.meta != "" {
			want += "\n    " + `<meta name="patool-gpu" content="` + test.meta + `">`
		}
		if response.Code != http.StatusOK || response.Body.String() != want {
			t.Errorf("GPU %q: got %d %q, want 200 %q", test.gpu, response.Code, response.Body.String(), want)
		}
	}
}
