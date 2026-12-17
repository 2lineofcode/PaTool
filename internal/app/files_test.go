package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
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

func TestFileColumnFolderSizes(t *testing.T) {
	root := t.TempDir()
	for _, folder := range []string{"one/nested", "one/.hidden", "empty"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{"one/main": "abc", "one/nested/child": "de", "one/.hidden/child": "ignored", "one/.temp": "ignored", "outside": "ignored"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../outside", filepath.Join(root, "one/link")); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	filesHandler(root, "folder-sizes")(response, httptest.NewRequest("GET", "/api/files/folder-sizes", nil))
	var sizes map[string]int64
	if err := json.Unmarshal(response.Body.Bytes(), &sizes); err != nil {
		t.Fatal(err)
	}
	empty, found := sizes["empty"]
	if response.Code != 200 || len(sizes) != 2 || sizes["one"] != 5 || !found || empty != 0 {
		t.Fatalf("folder sizes: %d %v", response.Code, sizes)
	}
}

func TestFilesFolderProgress(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "Video")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	handler := filesHandler(dir, "list")
	assertProgress := func(query, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/files?path=."+query, nil))
		var entries []fileEntry
		if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || len(entries) != 1 || entries[0].Name != "Video" || entries[0].Progress != want {
			t.Fatalf("query %q: want progress=%q, got %d %v", query, want, w.Code, entries)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("movie.mp4", "source")
	write("movie-sample-ltx.mp4", "sample")
	assertProgress("", "")
	write("movie-ltx.mp4", "ltx")
	assertProgress("", "partial")
	if err := os.Remove(filepath.Join(folder, "movie-ltx.mp4")); err != nil {
		t.Fatal(err)
	}
	write("movie-compress-gpu-av1.mkv", "compressed")
	assertProgress("", "partial")
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	video := "movie-ltx-compress-gpu-av1.mkv"
	makeVideo := func(name string) {
		t.Helper()
		cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "color=size=64x64:duration=1",
			"-c:v", "libx264", "-threads", "1", filepath.Join(folder, name))
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	makeVideo(video)
	const srt = "1\n00:00:00,000 --> 00:00:00,500\nTest\n"
	write("movie-ltx-compress-gpu-h265-sub-id.srt", srt)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := embedSubtitle(context.Background(), root, "Video/"+video,
		[]string{"Video/movie-ltx-compress-gpu-h265-sub-id.srt"}, "", true); err != nil {
		t.Fatal(err)
	}
	assertProgress("", "partial") // A sidecar from another encode cannot complete this video.
	write("movie-ltx-compress-gpu-av1-sub-id.srt", srt)
	makeVideo(video)
	assertProgress("", "partial") // A matching SRT alone is not an embedded track.
	if _, err := embedSubtitle(context.Background(), root, "Video/"+video,
		[]string{"Video/movie-ltx-compress-gpu-av1-sub-id.srt"}, "", true); err != nil {
		t.Fatal(err)
	}
	assertProgress("", "complete")
	assertProgress("&search=video", "complete")
	makeVideo(video)
	assertProgress("", "partial") // Replacing the video invalidates cached track information.

	if err := os.Remove(filepath.Join(folder, "movie-ltx-compress-gpu-av1-sub-id.srt")); err != nil {
		t.Fatal(err)
	}
	write("movie-ltx-sub-id.srt", srt)
	assertProgress("", "partial")
	if _, err := embedSubtitle(context.Background(), root, "Video/"+video,
		[]string{"Video/movie-ltx-sub-id.srt"}, "", true); err != nil {
		t.Fatal(err)
	}
	assertProgress("", "complete") // Subtitle and Compress can share the same LTX input.
	makeVideo(video)

	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	history := &jobHistory{db: auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, job := range []struct{ engine, status, input, output string }{
		{"kiyo", "done", "Video/movie.mp4", "Video/restored.mp4"},
		{"compress", "DONE_SUCCESSFUL", "Video/restored.mp4", "Video/encoded.mkv"},
		{"subtitle", "done", "Video/restored.mp4", "Video/translation.srt"},
	} {
		data := map[string]string{"input": job.input, "output": job.output, "model": "kiyo-ltx-v1"}
		if err := history.save(job.engine, job.engine, job.status, data, nil, jobTimes{}); err != nil {
			t.Fatal(err)
		}
	}
	handler = filesHandler(dir, "list", history)
	makeVideo("encoded.mkv")
	write("translation.srt", srt)
	assertProgress("", "partial")
	output, err := embedSubtitle(ctx, root, "Video/encoded.mkv", []string{"Video/translation.srt"}, "final.mkv", false)
	if err != nil {
		t.Fatal(err)
	}
	history.recordSubtitleMux(ctx, root, "Video/encoded.mkv", output)
	assertProgress("", "complete")
	if err := history.save("compress", "cancelled-rerun", "DONE_CANCELED",
		map[string]string{"output": "Video/encoded.mkv"}, nil, jobTimes{}); err != nil {
		t.Fatal(err)
	}
	if err := history.save("subtitle", "cancelled-rerun", "cancelled",
		map[string]string{"target": "Video/translation.srt"}, nil, jobTimes{}); err != nil {
		t.Fatal(err)
	}
	assertProgress("", "complete") // A cancelled overwrite leaves the previous outputs intact.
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
