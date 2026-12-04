package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrashDeleteAndRestore(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.MkdirAll("videos/folder", 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"videos/clip.mkv", "videos/folder/sub.srt"} {
		if err := root.WriteFile(name, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/files/action", strings.NewReader(`{"action":"delete","paths":["videos/clip.mkv","videos/folder","missing"]}`))
	req.Header.Set("Content-Type", "application/json")
	fileActionHandler(directory)(w, req)
	var result actionResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); w.Code != 200 || err != nil || len(result.Completed) != 2 || result.Failed["missing"] == "" {
		t.Fatal(w.Code, w.Body.String(), err)
	}
	for _, name := range result.Completed {
		if _, err := root.Lstat(name); !os.IsNotExist(err) {
			t.Fatal("item still in Files", name, err)
		}
	}
	w = httptest.NewRecorder()
	listTrashHandler(directory)(w, httptest.NewRequest("GET", "/api/files/trash", nil))
	var items []trashEntry
	if err := json.Unmarshal(w.Body.Bytes(), &items); w.Code != 200 || err != nil || len(items) != 2 {
		t.Fatal(w.Code, w.Body.String(), err)
	}
	byPath := make(map[string]trashEntry)
	for _, item := range items {
		if item.ExpiresAt.Before(start.Add(trashRetention)) || item.ExpiresAt.After(time.Now().Add(trashRetention)) {
			t.Fatal("unexpected expiry", item)
		}
		byPath[item.Path] = item
	}
	clip := byPath["videos/clip.mkv"]
	folder := byPath["videos/folder"]
	if clip.ID == "" || folder.ID == "" || clip.Directory || !folder.Directory {
		t.Fatal(items)
	}
	w = httptest.NewRecorder()
	filesHandler(directory, "download")(w, httptest.NewRequest("GET", "/api/files/download?path=.patool-trash/"+clip.ID+"/item", nil))
	if w.Code != 400 {
		t.Fatal("trashed payload accessible through the Files download endpoint", w.Code)
	}
	restore := func(id, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("POST", "/api/files/trash/"+id+"/restore", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.SetPathValue("id", id)
		restoreTrashHandler(directory)(recorder, request)
		return recorder
	}
	if err := root.WriteFile(clip.Path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := restore(clip.ID, `{}`); got.Code != http.StatusConflict {
		t.Fatal(got.Code, got.Body.String())
	}
	if got := restore(clip.ID, `{"name":"../replacement"}`); got.Code != http.StatusBadRequest {
		t.Fatal(got.Code, got.Body.String())
	}
	if got := restore(clip.ID, `{"name":"restored.mkv"}`); got.Code != http.StatusNoContent {
		t.Fatal(got.Code, got.Body.String())
	}
	for name, want := range map[string]string{"videos/clip.mkv": "replacement", "videos/restored.mkv": "original"} {
		if data, err := root.ReadFile(name); err != nil || string(data) != want {
			t.Fatal(name, string(data), err)
		}
	}
	if err := root.Rename("videos", "renamed"); err != nil {
		t.Fatal(err)
	}
	if got := restore(folder.ID, `{}`); got.Code != http.StatusNoContent {
		t.Fatal(got.Code, got.Body.String())
	}
	if data, err := root.ReadFile("videos/folder/sub.srt"); err != nil || string(data) != "original" {
		t.Fatal(string(data), err)
	}
	if got := restore(folder.ID, `{}`); got.Code != http.StatusNotFound {
		t.Fatal(got.Code, got.Body.String())
	}
}

func TestTrashCleanupAfterRestart(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for name, deletedAt := range map[string]time.Time{"expired": now.Add(-trashRetention), "recent": now} {
		if err := root.WriteFile(name, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		if err := moveToTrash(root, name, deletedAt); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if err := purgeTrash(directory, now); err != nil {
		t.Fatal(err)
	}
	remaining, err := os.ReadDir(filepath.Join(directory, trashDirectory))
	if err != nil || len(remaining) != 1 {
		t.Fatal(remaining, err)
	}
	if data, err := os.ReadFile(filepath.Join(directory, trashDirectory, remaining[0].Name(), "item")); err != nil || string(data) != "recent" {
		t.Fatal(string(data), err)
	}
}
