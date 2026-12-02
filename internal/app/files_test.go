package app

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesBrowseDownloadAndBoundary(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	name := "字幕 test.srt"
	if err := os.WriteFile(filepath.Join(root, name), []byte("subtitle"), 0600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, ".secret"), []byte("secret"), 0600)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "private"), []byte("private"), 0600)
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	request := func(path string, download bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		filesHandler(root, map[bool]string{true: "download", false: "list"}[download])(w, httptest.NewRequest("GET", "/api/files?path="+url.QueryEscape(path), nil))
		return w
	}
	w := request(".", false)
	var entries []fileEntry
	if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "folder" || entries[1].Name != name {
		t.Fatal(entries)
	}
	w = request(name, true)
	if w.Code != 200 || w.Body.String() != "subtitle" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal(w)
	}
	for _, path := range []string{"../private", "/etc/passwd", "escape/private", ".secret", "folder/../../private"} {
		if w := request(path, true); w.Code == 200 {
			t.Fatal("escaped root", path)
		}
	}
	if request("folder", true).Code != 400 {
		t.Fatal("downloaded directory")
	}
	if request(name, false).Code != 400 {
		t.Fatal("listed regular file")
	}
	if request("folder", false).Body.String() != "[]\n" {
		t.Fatal("empty directory not array")
	}
}

func TestVideoStreamRangeAndBoundary(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "sample.mp4"), []byte("0123456789"), 0600)
	os.WriteFile(filepath.Join(root, "bad.html"), []byte("<script>bad</script>"), 0600)
	handler := filesHandler(root, "stream")
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/files/stream?path=sample.mp4", nil)
	r.Header.Set("Range", "bytes=2-5")
	handler(w, r)
	if w.Code != 206 || w.Body.String() != "2345" || w.Header().Get("Content-Type") != "video/mp4" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline;") {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/files/stream?path=bad.html", nil))
	if w.Code != 415 {
		t.Fatal("served nonvideo inline")
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/files/stream?path=../outside.mp4", nil))
	if w.Code != 400 {
		t.Fatal("invalid video path accepted")
	}
}
