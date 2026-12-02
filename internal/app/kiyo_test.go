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
		if payload["outputPolicy"] != "ask" || payload["sampleStart"] != float64(0) || payload["skipCheck"] != true {
			t.Error(payload)
		}
		w.WriteHeader(409)
		w.Write([]byte(`{"code":"output_exists","path":"movie-ltx.mp4","canOverwrite":true}`))
	}))
	defer upstream.Close()
	response := httptest.NewRecorder()
	kiyoHandler(upstream.URL)(response, httptest.NewRequest("POST", "/api/kiyo", strings.NewReader(`{"path":"movie.mp4","model":"kiyo-ltx-v1","outputPolicy":"ask","sampleStart":0,"skipCheck":true}`)))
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

func TestArchiveKiyoSavesTerminalStatusWhenLogUnavailable(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { auth.db.Close() })
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	if err := history.save("kiyo", id, "running", map[string]string{"id": id, "status": "running"}, nil, jobTimes{}); err != nil {
		t.Fatal(err)
	}

	for _, logAvailable := range []bool{false, true} {
		deleted := make(chan struct{}, 1)
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /jobs":
				w.Write([]byte(`[{"id":"` + id + `","status":"done"}]`))
			case "GET /jobs/" + id + "/log":
				if !logAvailable {
					http.Error(w, "log unavailable", http.StatusServiceUnavailable)
					return
				}
				w.Write([]byte("restoration complete"))
			case "DELETE /jobs/" + id:
				deleted <- struct{}{}
				w.WriteHeader(http.StatusNoContent)
			default:
				http.NotFound(w, r)
			}
		}))
		err := archiveKiyo(t.Context(), history, upstream.URL)
		upstream.Close()
		if (err == nil) != logAvailable || (len(deleted) == 1) != logAvailable {
			t.Fatalf("log available %v: archive error %v, deleted %d", logAvailable, err, len(deleted))
		}
		var status string
		var log []byte
		if err := auth.db.QueryRow("SELECT status, log FROM jobs WHERE engine='kiyo' AND id=?", id).Scan(&status, &log); err != nil {
			t.Fatal(err)
		}
		if status != "done" || (string(log) == "restoration complete") != logAvailable {
			t.Fatalf("log available %v: saved status %q, log %q", logAvailable, status, log)
		}
	}
}
