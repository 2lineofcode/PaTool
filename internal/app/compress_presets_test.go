package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompressionPresetLifecycle(t *testing.T) {
	var saved ffmatePreset
	removed := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			var p struct {
				Name        string   `json:"name"`
				Description string   `json:"description"`
				Command     string   `json:"command"`
				Labels      []string `json:"labels"`
			}
			_ = json.NewDecoder(r.Body).Decode(&p)
			if !strings.Contains(p.Command, "-b:v 1200k") {
				t.Error(p.Command)
			}
			saved = ffmatePreset{ID: testTaskID, Name: p.Name, Description: p.Description, Labels: p.Labels}
			json.NewEncoder(w).Encode(saved)
		case "DELETE":
			removed = true
			w.WriteHeader(204)
		case "GET":
			if strings.HasSuffix(r.URL.Path, testTaskID) {
				json.NewEncoder(w).Encode(saved)
			} else {
				other := saved
				other.Labels = nil
				json.NewEncoder(w).Encode([]ffmatePreset{saved, other})
			}
		}
	}))
	defer upstream.Close()
	handler := compressionHandler(t.TempDir(), upstream.URL)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/compress/presets", handler)
	mux.HandleFunc("POST /api/compress/presets", handler)
	mux.HandleFunc("POST /api/compress/presets/{preset}/remove", handler)
	payload := `{"name":"My preset","options":{"codec":"hevc","mode":"bitrate","videoBitrate":1200,"resolution":"720","audioBitrate":96,"fps":30}}`
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/presets", strings.NewReader(payload)))
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("GET", "/api/compress/presets", nil))
	var presets []compressionPreset
	_ = json.Unmarshal(response.Body.Bytes(), &presets)
	if len(presets) != 1 || presets[0].Options.VideoBitrate != 1200 {
		t.Fatal(response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/presets/"+testTaskID+"/remove", nil))
	if response.Code != 200 || !removed {
		t.Fatal(response.Code)
	}
	saved.Labels = nil
	removed = false
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/presets/"+testTaskID+"/remove", nil))
	if response.Code != 403 || removed {
		t.Fatal("unowned preset removed")
	}
}
