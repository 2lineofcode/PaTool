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
	"time"
)

func TestCleanupMovesOnlyVideosFromCompleteIdleFolders(t *testing.T) {
	bin := t.TempDir()
	probe := `#!/bin/sh
printf '%s' '{"streams":[{"codec_type":"video","codec_name":"av1","width":640,"height":480},{"codec_type":"subtitle","codec_name":"subrip"}]}'
`
	if err := os.WriteFile(filepath.Join(bin, "ffprobe"), []byte(probe), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	const complete = "movie-ltx-compress-gpu-av1.mkv"
	const subtitle = "movie-ltx-compress-gpu-av1-sub-id.srt"
	for _, folder := range []string{"group/ready", "active", "unfinished"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"movie.mp4", "movie-ltx.mp4", complete, subtitle, "notes.txt"} {
			if folder == "unfinished" && name == subtitle {
				continue
			}
			if err := os.WriteFile(filepath.Join(root, folder, name), []byte("sample"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	history := &jobHistory{db: auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	if err := (workflowStore{db: auth.db}).init(); err != nil {
		t.Fatal(err)
	}
	if err := history.save("compress", "active", "RUNNING", map[string]string{"input": "active/movie.mp4"}, nil, jobTimes{}); err != nil {
		t.Fatal(err)
	}
	opened, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	if err := opened.Mkdir("discard", 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"discard/file.txt": "abc", "discard/.hidden": "de", ".hidden": "ignored",
		"group/ready/unrelated.mp4": "extra!",
	} {
		if err := opened.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if err := moveToTrash(opened, "discard", now); err != nil {
		t.Fatal(err)
	}
	cache := &embeddedSubtitleCache{slots: make(chan struct{}, 1), results: make(map[string]embeddedSubtitleResult)}
	handler := fileCleanupHandler(root, history, cache)
	totals := fileTotalsHandler(root, history, cache)
	checkTotals := func(downloads, cleanup, trash int64) {
		t.Helper()
		w := httptest.NewRecorder()
		totals(w, httptest.NewRequest(http.MethodGet, "/api/files/totals", nil))
		var actual fileTotals
		if err := json.Unmarshal(w.Body.Bytes(), &actual); err != nil || actual.Downloads == nil ||
			*actual.Downloads != downloads || actual.Cleanup == nil || *actual.Cleanup != cleanup ||
			actual.Trash == nil || *actual.Trash != trash {
			t.Fatalf("totals: %d %s (%v)", w.Code, w.Body, err)
		}
	}
	checkTotals(90, 12, 5)
	request := func(method, query string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest(method, "/api/files/cleanup"+query, nil))
		return response
	}
	preview := request(http.MethodGet, "")
	var plan cleanupPlan
	if err := json.Unmarshal(preview.Body.Bytes(), &plan); err != nil || len(plan.Files) != 2 || plan.Folders != 1 || plan.Bytes != 12 {
		t.Fatalf("preview: %d %s (%v)", preview.Code, preview.Body, err)
	}
	if response := request(http.MethodPost, "?token=wrong"); response.Code != http.StatusConflict {
		t.Fatalf("stale plan status: %d", response.Code)
	}
	// Replacing a file with the same size and timestamp invalidates the preview.
	original := filepath.Join(root, "group/ready/movie.mp4")
	info, err := os.Stat(original)
	if err != nil {
		t.Fatal(err)
	}
	replacement := original + ".tmp"
	if err := os.WriteFile(replacement, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, original); err != nil {
		t.Fatal(err)
	}
	if response := request(http.MethodPost, "?token="+plan.Token); response.Code != http.StatusConflict {
		t.Fatalf("replaced file: %d %s", response.Code, response.Body)
	}
	preview = request(http.MethodGet, "")
	if err := json.Unmarshal(preview.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	response := request(http.MethodPost, "?token="+plan.Token)
	var result actionResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Completed) != 2 || len(result.Failed) != 0 {
		t.Fatalf("cleanup: %d %s (%v)", response.Code, response.Body, err)
	}
	for _, name := range []string{"group/ready/" + complete, "group/ready/" + subtitle, "group/ready/notes.txt", "group/ready/unrelated.mp4", "unfinished/movie.mp4", "active/movie.mp4"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("expected to retain %s: %v", name, err)
		}
	}
	checkTotals(78, 0, 17)
	items, err := trashEntries(opened)
	if err != nil || len(items) != 3 {
		t.Fatalf("trash: %v %v", items, err)
	}
	if progress := readFileProgress(context.Background(), history).folder(context.Background(), opened, "group/ready", cache); progress != "complete" {
		t.Fatalf("progress after cleanup: %s", progress)
	}
	for _, item := range items {
		entry, err := readTrashEntry(opened, item.Name())
		if err != nil {
			t.Fatal(err)
		}
		if entry.Directory {
			continue
		}
		req := httptest.NewRequest(http.MethodPost, "/api/files/trash/restore", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", entry.ID)
		restored := httptest.NewRecorder()
		restoreTrashHandler(root)(restored, req)
		if data, err := opened.ReadFile(entry.Path); restored.Code != http.StatusNoContent || err != nil || string(data) != "sample" {
			t.Fatalf("restore %s: %d %q %v", entry.Path, restored.Code, data, err)
		}
	}
	checkTotals(90, 12, 5)
}
