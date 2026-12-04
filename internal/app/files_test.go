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

func TestFilesFolderCompletion(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Video")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	outputs := []string{"movie.mp4", "movie-ltx.mp4", "movie-ltx-compress-gpu-av1.mkv", "movie-ltx-compress-gpu-h265-sub-id.srt"}
	for _, name := range append(outputs, "other-ltx-compress-gpu-h265.mp4", "other-sub-id.srt") {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertComplete := func(query string, want bool) {
		t.Helper()
		w := httptest.NewRecorder()
		filesHandler(root, "list")(w, httptest.NewRequest("GET", "/api/files?path=."+query, nil))
		var entries []fileEntry
		if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || len(entries) != 1 || entries[0].Name != "Video" || entries[0].Complete != want {
			t.Fatalf("query %q: want Complete=%t, got %d %v", query, want, w.Code, entries)
		}
	}
	assertComplete("", true)
	assertComplete("&search=video", true)
	for _, name := range outputs {
		path := filepath.Join(folder, name)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		assertComplete("", false)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVideoStreamRangeAndBoundary(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "bad.html"), []byte("<script>bad</script>"), 0600)
	handler := filesHandler(root, "stream")
	for name, mediaType := range map[string]string{"sample.mp4": "video/mp4", "Sample.MKV": "video/matroska"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("0123456789"), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/files/stream?path="+name, nil)
		r.Header.Set("Range", "bytes=2-5")
		handler(w, r)
		if w.Code != 206 || w.Body.String() != "2345" || w.Header().Get("Content-Type") != mediaType ||
			!strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline;") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal(name, w.Code, w.Body.String(), w.Header())
		}
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/files/stream?path=bad.html", nil))
	if w.Code != 415 {
		t.Fatal("served HTML inline")
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/files/stream?path=../outside.mp4", nil))
	if w.Code != 400 {
		t.Fatal("invalid video path accepted")
	}
}

func TestImageStreamPreview(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct{ name, contentType, body string }{
		{"Photo #1.PNG", "image/png", "\x89PNG\r\n\x1a\n"},
		{"photo.jpg", "image/jpeg", "\xff\xd8\xff"},
		{"drawing.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"/>`},
	} {
		if err := os.WriteFile(filepath.Join(root, test.name), []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		filesHandler(root, "stream")(w, httptest.NewRequest("GET", "/api/files/stream?path="+url.QueryEscape(test.name), nil))
		if w.Code != 200 || w.Body.String() != test.body || w.Header().Get("Content-Type") != test.contentType ||
			!strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline;") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: %d %q %v", test.name, w.Code, w.Body.String(), w.Header())
		}
		if test.contentType == "image/svg+xml" && !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatal("SVG preview was not sandboxed")
		}
	}
}

func TestTextPreviewUsesContentAndLimitsSize(t *testing.T) {
	root := t.TempDir()
	prefix := strings.Repeat("a", textPreviewLimit-1)
	for _, test := range []struct {
		name, contents, text string
		code                 int
		truncated            bool
	}{
		{"without-extension", "GPU siap\r\n", "GPU siap\r\n", 200, false},
		{"source.html", "<script>alert(1)</script>", "<script>alert(1)</script>", 200, false},
		{"empty", "", "", 200, false},
		{"gpu.log", prefix + "界", prefix, 200, true},
		{"part000.h264", "\x00\x00\x01\x67", "", 415, false},
		{"binary.json", "\xff\xfe", "", 415, false},
	} {
		if err := os.WriteFile(filepath.Join(root, test.name), []byte(test.contents), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		filesHandler(root, "text")(w, httptest.NewRequest("GET", "/api/files/text?path="+url.QueryEscape(test.name), nil))
		if w.Code != test.code {
			t.Fatalf("%s: got status %d, want %d", test.name, w.Code, test.code)
		}
		if w.Code == 200 {
			var result struct {
				Text      string
				Truncated bool
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Text != test.text || result.Truncated != test.truncated {
				t.Fatalf("%s: preview mismatch (decode error %v)", test.name, err)
			}
		}
	}
}
