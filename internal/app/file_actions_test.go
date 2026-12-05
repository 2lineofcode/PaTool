package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemuxPreview(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=32x32:d=0.2", "-c:v", "mpeg4", input).CombinedOutput(); err != nil {
		t.Fatalf("generate MP4: %v: %s", err, output)
	}
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	remux := func(name string) actionResult {
		payload, err := json.Marshal(map[string]any{"action": "remux", "paths": []string{name}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/files/action", bytes.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		fileActionHandler(dir)(w, r)
		var result actionResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); w.Code != 200 || err != nil {
			t.Fatalf("remux HTTP %d: %s", w.Code, w.Body)
		}
		return result
	}
	if result := remux("clip.mp4"); len(result.Completed) != 1 || result.Completed[0] != "clip-preview.mp4" {
		t.Fatalf("remux failed: %+v", result)
	}
	preview, err := os.ReadFile(filepath.Join(dir, "clip-preview.mp4"))
	moov, mdat := bytes.Index(preview, []byte("moov")), bytes.Index(preview, []byte("mdat"))
	if err != nil || moov < 0 || mdat <= moov {
		t.Fatalf("preview missing fast-start metadata: %v", err)
	}
	if result := remux("clip.mp4"); len(result.Completed) != 0 || result.Failed["clip.mp4"] != "Nama tersebut sudah digunakan." {
		t.Fatalf("destination conflict not reported: %+v", result)
	}
	if current, err := os.ReadFile(input); err != nil || !bytes.Equal(current, original) {
		t.Fatalf("source changed: %v", err)
	}
	cover := filepath.Join(dir, "cover.mp4")
	if output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=32x32", "-frames:v", "1", "-c:v", "mjpeg", "-disposition:v", "attached_pic", cover).CombinedOutput(); err != nil {
		t.Fatalf("generate MP4 with only cover art: %v: %s", err, output)
	}
	if result := remux("cover.mp4"); len(result.Completed) != 0 || result.Failed["cover.mp4"] == "" {
		t.Fatalf("cover art accepted as video: %+v", result)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("failed remux left a file: %v, %v", entries, err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	for _, fixture := range []struct {
		name, videoEncoder, audioEncoder string
	}{
		{"matroska.MKV", "libx264", "aac"},
		{"web.webm", "libvpx", "libopus"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			source := filepath.Join(dir, fixture.name)
			output := strings.TrimSuffix(fixture.name, filepath.Ext(fixture.name)) + "-preview.mp4"
			if data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=64x64:d=1",
				"-f", "lavfi", "-i", "sine=duration=1", "-c:v", fixture.videoEncoder, "-c:a", fixture.audioEncoder, source).CombinedOutput(); err != nil {
				t.Fatal(err, string(data))
			}
			if result := remux(fixture.name); len(result.Completed) != 1 || result.Completed[0] != output {
				t.Fatalf("preview failed: %+v", result)
			}
			file, err := os.Open(filepath.Join(dir, output))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			info, err := probeMediaFile(context.Background(), file)
			if err != nil || info.Video == nil || info.Video.Codec != "h264" || len(info.Audio) != 1 || info.Audio[0].Codec != "aac" {
				t.Fatal(info, err)
			}
			if fixture.videoEncoder == "libx264" {
				hash := func(name string) []byte {
					t.Helper()
					data, err := exec.Command("ffmpeg", "-v", "error", "-i", name,
						"-map", "0:v", "-map", "0:a", "-c", "copy", "-f", "streamhash", "-").CombinedOutput()
					if err != nil {
						t.Fatal(err, string(data))
					}
					return data
				}
				if !bytes.Equal(hash(source), hash(file.Name())) {
					t.Fatal("compatible streams were re-encoded")
				}
			}
		})
	}
}

func TestWrapVideo(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"nested/clip.final.MKV", "same.mp4", "same"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("same.mp4", filepath.Join(dir, "alias.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.mp4"), 0700); err != nil {
		t.Fatal(err)
	}
	action := func(paths ...string) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"action": "wrap-video", "paths": paths})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/files/action", bytes.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		fileActionHandler(dir)(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder) actionResult {
		t.Helper()
		var result actionResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); w.Code != 200 || err != nil {
			t.Fatalf("wrap HTTP %d: %s", w.Code, w.Body)
		}
		return result
	}
	const source = "nested/clip.final.MKV"
	if got := check(action(source)); len(got.Completed) != 1 || got.Completed[0] != "nested/clip.final" {
		t.Fatal(got)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "nested/clip.final/clip.final.MKV")); err != nil || string(content) != source {
		t.Fatal(string(content), err)
	}
	if _, err := os.Stat(filepath.Join(dir, source)); !os.IsNotExist(err) {
		t.Fatal("source still exists", err)
	}
	if got := check(action("same.mp4")); got.Failed["same.mp4"] != "Nama folder tujuan sudah digunakan." {
		t.Fatal(got)
	}
	for _, name := range []string{"same", "same.mp4"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != name {
			t.Fatal(name, string(data), err)
		}
	}
	for _, name := range []string{"alias.mp4", "folder.mp4"} {
		if got := check(action(name)); got.Failed[name] == "" {
			t.Fatal(got)
		}
	}
	if action("same").Code != 400 || action("same.mp4", "alias.mp4").Code != 400 {
		t.Fatal("invalid selection accepted")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := wrapVideo(root, "missing.mp4"); err == nil {
		t.Fatal("move of missing source succeeded")
	}
	if _, err := root.Stat("missing"); !os.IsNotExist(err) {
		t.Fatal("failed move left an empty folder", err)
	}
}

func TestFileActionsAndArchive(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "one.txt"), []byte("one"), 0600)
	os.WriteFile(filepath.Join(dir, "two.txt"), []byte("two"), 0600)
	os.Mkdir(filepath.Join(dir, "folder"), 0700)
	os.WriteFile(filepath.Join(dir, "folder", "child"), []byte("child"), 0600)
	action := func(payload string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/files/action", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		fileActionHandler(dir)(w, r)
		return w
	}
	var result actionResult
	w := action(`{"action":"rename","paths":["one.txt"],"name":"two.txt"}`)
	json.Unmarshal(w.Body.Bytes(), &result)
	if len(result.Failed) != 1 {
		t.Fatal("existing file overwritten", w.Body.String())
	}
	data, _ := os.ReadFile(filepath.Join(dir, "two.txt"))
	if string(data) != "two" {
		t.Fatal("destination changed")
	}
	w = action(`{"action":"rename","paths":["one.txt"],"name":"new.txt"}`)
	result = actionResult{}
	json.Unmarshal(w.Body.Bytes(), &result)
	if len(result.Completed) != 1 {
		t.Fatal(w.Body.String())
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("safe"), 0600)
	os.Symlink(outside, filepath.Join(dir, "escape"))
	for _, payload := range []string{
		`{"action":"delete","paths":["."]}`,
		`{"action":"delete","paths":["../keep.txt"]}`,
		`{"action":"rename","paths":["two.txt"],"name":"../overwrite"}`,
		`{"action":"delete","paths":["folder","folder/child"]}`,
	} {
		if action(payload).Code != 400 {
			t.Fatal("invalid request accepted", payload)
		}
	}
	w = action(`{"action":"delete","paths":["escape/keep.txt"]}`)
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Fatal("escaped root")
	}
	query := url.Values{"path": []string{"new.txt", "folder"}}
	archive := httptest.NewRecorder()
	archiveHandler(dir)(archive, httptest.NewRequest("GET", "/api/files/archive?"+query.Encode(), nil))
	reader, err := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != 3 {
		t.Fatal("archive missing selection", len(reader.File))
	}
	w = action(`{"action":"delete","paths":["new.txt","folder","missing"]}`)
	result = actionResult{}
	result = actionResult{}
	json.Unmarshal(w.Body.Bytes(), &result)
	if len(result.Completed) != 2 || len(result.Failed) != 1 {
		t.Fatal("partial delete not reported", w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Fatal("folder not removed")
	}
	r := httptest.NewRequest("POST", "http://patool/api/files/action", strings.NewReader(`{"action":"delete","paths":["two.txt"]}`))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	http.NewCrossOriginProtection().Handler(fileActionHandler(dir)).ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin mutation allowed")
	}
}

func TestMoveFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"source", "source/album", "source/album/nested", "target"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, contents := range map[string]string{
		"source/album/nested/image.jpg": "image",
		"source/one.txt":                "one",
		"source/conflict.txt":           "original source",
		"target/conflict.txt":           "original target",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "target"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	move := func(payload string, status int) actionResult {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/files/action", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		fileActionHandler(dir)(w, r)
		if w.Code != status {
			t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body)
		}
		var result actionResult
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	move(`{"action":"move","paths":["source/one.txt"],"destination":"../outside"}`, 400)
	for _, payload := range []string{
		`{"action":"move","paths":["source/one.txt"],"destination":"link"}`,
		`{"action":"move","paths":["source/one.txt"],"destination":"alias"}`,
		`{"action":"move","paths":["source/one.txt"],"destination":"source"}`,
		`{"action":"move","paths":["source/album"],"destination":"source/album/nested"}`,
	} {
		result := move(payload, 200)
		if len(result.Completed) != 0 || len(result.Failed) != 1 {
			t.Fatalf("invalid move accepted: %s: %+v", payload, result)
		}
	}
	result := move(`{"action":"move","paths":["source/one.txt","source/conflict.txt","source/album"],"destination":"target"}`, 200)
	if len(result.Completed) != 2 || result.Failed["source/conflict.txt"] != "Nama tersebut sudah digunakan." {
		t.Fatalf("unexpected batch result: %+v", result)
	}
	result = move(`{"action":"move","paths":["target/one.txt"],"destination":"."}`, 200)
	if len(result.Completed) != 1 || len(result.Failed) != 0 {
		t.Fatalf("root move failed: %+v", result)
	}
	for name, want := range map[string]string{
		"one.txt":                       "one",
		"target/album/nested/image.jpg": "image",
		"source/conflict.txt":           "original source",
		"target/conflict.txt":           "original target",
	} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Fatalf("%s: got %q, want %q (%v)", name, got, want, err)
		}
	}
	for _, name := range []string{"source/one.txt", "source/album", "target/one.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("source still present: %s (%v)", name, err)
		}
	}
}
