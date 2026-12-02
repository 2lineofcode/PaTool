package app

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeMediaMetadata(t *testing.T) {
	data := `{"format":{"duration":"65.25","bit_rate":"1234567","format_name":"mov,mp4"},"streams":[{"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"avg_frame_rate":"30000/1001","pix_fmt":"yuv420p10le"},{"codec_type":"audio","codec_name":"aac","channels":2,"sample_rate":"48000","bit_rate":"96000"},{"codec_type":"audio","codec_name":"opus","channels":6,"sample_rate":"48000"}]}`
	got, err := decodeMediaMetadata([]byte(data))
	if err != nil || got.Duration != 65.25 || got.BitRate != 1234567 || got.Video == nil || got.Video.Codec != "hevc" || math.Abs(got.Video.FPS-29.97002997) > .001 || len(got.Audio) != 2 || got.Audio[0].SampleRate != 48000 {
		t.Fatal(got, err)
	}
	for _, value := range []string{"N/A", "0/0", "30/0", "-1/1", "NaN", "Inf", "1/2/3"} {
		if mediaFPS(value) != 0 {
			t.Fatal(value)
		}
	}
	for _, data := range []string{`not json`, `{"streams":[]}`} {
		if _, err := decodeMediaMetadata([]byte(data)); err == nil {
			t.Fatal(data)
		}
	}
	var output probeBuffer
	if _, err := output.Write(make([]byte, (1<<20)+1)); err == nil {
		t.Fatal("unbounded metadata")
	}
}
func TestMetadataFileBoundary(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.mp4"), []byte("private"), 0600)
	os.Symlink(outside, filepath.Join(dir, "link"))
	os.Mkdir(filepath.Join(dir, "folder"), 0700)
	handler := mediaMetadataHandler(dir)
	for _, name := range []string{"", ".", "../secret.mp4", ".hidden.mp4", "link/secret.mp4", "folder", "missing.mp4"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/files/metadata?"+url.Values{"path": {name}}.Encode(), nil))
		if w.Code == 200 || strings.Contains(w.Body.String(), "private") {
			t.Fatal(name, w.Code)
		}
	}
}
func TestRealMediaMetadata(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	name := "日本 ' clip.mp4"
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=30000/1001:duration=4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4", "-c:v", "libx264", "-preset", "ultrafast", "-threads", "2", "-c:a", "aac", "-ac", "2", filepath.Join(dir, name))
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	w := httptest.NewRecorder()
	mediaMetadataHandler(dir)(w, httptest.NewRequest("GET", "/api/files/metadata?"+url.Values{"path": {name}}.Encode(), nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var got mediaMetadata
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Video == nil || got.Video.Width != 160 || got.Video.Height != 90 || got.Video.Codec != "h264" || math.Abs(got.Video.FPS-29.97) > .01 || math.Abs(got.Duration-4) > .1 || got.Size <= 0 || got.BitRate <= 0 || len(got.Audio) != 1 || got.Audio[0].Channels != 2 {
		t.Fatal(got)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	duration, err := probeCompressionDuration(context.Background(), root, name)
	if err != nil || math.Abs(duration-got.Duration) > .01 {
		t.Fatal(duration, err)
	}
	os.WriteFile(filepath.Join(dir, "broken.mp4"), []byte("not media"), 0600)
	w = httptest.NewRecorder()
	mediaMetadataHandler(dir)(w, httptest.NewRequest("GET", "/api/files/metadata?path=broken.mp4", nil))
	if w.Code != 422 {
		t.Fatal(w.Code)
	}
}
