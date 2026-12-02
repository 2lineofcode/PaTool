package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKiyoOutputConflictReachesClient(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		json.NewDecoder(r.Body).Decode(&payload)
		if payload["outputPolicy"] != "ask" || payload["sampleStart"] != float64(0) {
			t.Error(payload)
		}
		w.WriteHeader(409)
		w.Write([]byte(`{"code":"output_exists","path":"movie-ltx.mp4","canOverwrite":true}`))
	}))
	defer upstream.Close()
	response := httptest.NewRecorder()
	kiyoHandler(upstream.URL)(response, httptest.NewRequest("POST", "/api/kiyo", strings.NewReader(`{"path":"movie.mp4","model":"kiyo-ltx-v1","outputPolicy":"ask","sampleStart":0}`)))
	var conflict outputConflict
	if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &conflict) != nil || conflict.Path != "movie-ltx.mp4" || !conflict.CanOverwrite {
		t.Fatal(response.Code, response.Body.String())
	}
}

func TestKiyoWorkerProxy(t *testing.T) {
	calls := []string{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == "GET" {
			w.Write([]byte(`[]`))
			return
		}
		if r.URL.Path == "/jobs" {
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["path"] != "movie.mp4" || payload["model"] != "kiyo-v4" || payload["max1080"] != true {
				t.Error(payload)
			}
			w.WriteHeader(202)
			w.Write([]byte(`{"id":"0123456789abcdef0123456789abcdef","status":"queued"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	handler := kiyoHandler(upstream.URL)
	mux := http.NewServeMux()
	mux.Handle("POST /api/kiyo", http.NewCrossOriginProtection().Handler(handler))
	mux.Handle("POST /api/kiyo/{id}/cancel", http.NewCrossOriginProtection().Handler(handler))
	for _, payload := range []string{`{"path":"../private.mp4"}`, `{"path":"file.wav"}`, `{"path":"movie.mp4","model":"shell"}`, `{"path":"movie.mp4","command":"anything"}`, `{"path":"movie.mp4","max1080":"yes"}`, `{"path":"movie.mp4","sampleStart":-1}`, `{"path":"movie.mp4","sampleStart":true}`, `{"path":"movie.mp4","sampleStart":"1"}`} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/kiyo", strings.NewReader(payload)))
		if response.Code != 400 {
			t.Fatal(payload, response.Code)
		}
	}
	if len(calls) != 0 {
		t.Fatal("invalid input reached worker")
	}
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/kiyo", nil))
	if response.Code != 200 || response.Body.String() != "[]" {
		t.Fatal(response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/kiyo", strings.NewReader(`{"path":"movie.mp4"}`)))
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/kiyo/0123456789abcdef0123456789abcdef/cancel", nil))
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if strings.Join(calls, "|") != "GET /jobs|POST /jobs|POST /jobs/0123456789abcdef0123456789abcdef/cancel" {
		t.Fatal(calls)
	}
	request := httptest.NewRequest("POST", "/api/kiyo", strings.NewReader(`{"path":"movie.mp4"}`))
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 403 || len(calls) != 3 {
		t.Fatal("cross-origin mutation accepted")
	}
}
func TestKiyoWorkerError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		w.Write([]byte(`{"error":"Masih ada job"}`))
	}))
	defer upstream.Close()
	response := httptest.NewRecorder()
	kiyoHandler(upstream.URL)(response, httptest.NewRequest("GET", "/api/kiyo", nil))
	if response.Code != 409 || !strings.Contains(response.Body.String(), "Masih ada job") {
		t.Fatal(response.Code, response.Body.String())
	}
}
