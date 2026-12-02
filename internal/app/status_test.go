package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(200) }))
	defer upstream.Close()
	handler := statusHandler([]service{{ID: "test", Name: "Test", target: upstream.URL}})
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
		if strings.Contains(response.Body.String(), upstream.URL) {
			t.Fatal("private target leaked")
		}
	}
	if calls != 1 {
		t.Fatalf("cache made %d upstream calls", calls)
	}
}
