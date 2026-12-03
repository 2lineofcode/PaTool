package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProbe(t *testing.T) {
	for _, code := range []int{200, 302, 401, 403, 404, 500} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
			defer upstream.Close()
			online, _ := probe(context.Background(), upstream.URL)
			want := code == 200 || code == 302 || code == 401 || code == 403
			if online != want {
				t.Fatalf("status %d: online %v, want %v", code, online, want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if online, _ := probe(ctx, "http://127.0.0.1:1"); online {
		t.Fatal("cancelled probe marked online")
	}
}

func TestStatusCacheAndPrivateTargets(t *testing.T) {
	directory := t.TempDir()
	nested := filepath.Join(directory, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "video.mp4")
	if err := os.WriteFile(file, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".partial"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(directory, "link.mp4")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/version" {
			w.Write([]byte(`{"info":{"version":"1.2.3"}}`))
		}
	}))
	defer upstream.Close()
	handler := statusHandler([]service{{ID: "test", Name: "Test", target: upstream.URL, versionURL: upstream.URL + "/version"}}, directory)
	for range 2 {
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest("GET", "/api/services", nil))
		var result snapshot
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Services) != 1 || !result.Services[0].Online {
			t.Fatal("missing online service")
		}
		if result.Services[0].Version != "1.2.3" {
			t.Fatalf("missing version: %s", response.Body.String())
		}
		if strings.Contains(response.Body.String(), upstream.URL) {
			t.Fatal("private target leaked")
		}
		if result.DownloadsBytes == nil || *result.DownloadsBytes != 8 {
			t.Fatalf("expected 8 bytes: %s", response.Body.String())
		}
	}
	if calls != 2 {
		t.Fatalf("cache made %d upstream calls", calls)
	}
}

func TestDownloadsSizeEmptyOrMissing(t *testing.T) {
	directory := t.TempDir()
	if total := downloadsSize(t.Context(), directory); total == nil || *total != 0 {
		t.Fatal("empty directory should report zero bytes")
	}
	if total := downloadsSize(t.Context(), filepath.Join(directory, "missing")); total != nil {
		t.Fatal("missing directory should report an unavailable size")
	}
}
