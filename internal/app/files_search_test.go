package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveFileSearch(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"nested/deep", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"nested/deep/Movie.MP4", "nested/other.txt", ".hidden/movie.mp4", "nested/.movie.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "nested"), filepath.Join(dir, "movie-link")); err != nil {
		t.Fatal(err)
	}
	handler := filesHandler(dir, "list")
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/files?path=.&search=MOVIE", nil))
	if response.Code != 200 {
		t.Fatalf("%d: %s", response.Code, response.Body)
	}
	var results []searchEntry
	if err := json.Unmarshal(response.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Path != "nested/deep/Movie.MP4" {
		t.Fatalf("unexpected: %+v", results)
	}
	response = httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/files?path=nested/deep&search=other", nil))
	if response.Code != 200 || response.Body.String() != "[]\n" {
		t.Fatalf("search escaped folder: %s", response.Body)
	}
	response = httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/files?path=../&search=movie", nil))
	if response.Code != 400 {
		t.Fatal(response.Code)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := searchFiles(ctx, root, ".", "movie"); err == nil {
		t.Fatal("cancellation ignored")
	}
}
