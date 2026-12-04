package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbedSubtitle(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not installed")
		}
	}
	for _, format := range []struct{ extension, encoder, codec string }{
		{"mkv", "srt", "subrip"}, {"mp4", "mov_text", "mov_text"},
	} {
		t.Run(format.extension, func(t *testing.T) {
			dir := t.TempDir()
			video, output := "clip."+format.extension, "clip-sub."+format.extension
			for name, content := range map[string]string{
				"old.srt":   "1\n00:00:00,000 --> 00:00:00,800\nTrack lama\n\n",
				"new.srt":   "1\n00:00:00,100 --> 00:00:00,900\nTrack baru\n\n",
				"extra.SRT": "1\n00:00:00,200 --> 00:00:00,950\nExtra track\n\n",
				"bad.srt":   "invalid subtitles",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ffmpeg := func(args ...string) []byte {
				t.Helper()
				cmd := exec.Command("ffmpeg", append([]string{"-nostdin", "-v", "error"}, args...)...)
				cmd.Dir = dir
				data, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatal(err, string(data))
				}
				return data
			}
			ffmpeg("-f", "lavfi", "-i", "color=size=64x64:duration=1", "-f", "lavfi", "-i", "sine=duration=1",
				"-i", "old.srt", "-c:v", "mpeg4", "-c:a", "aac", "-c:s", format.encoder,
				"-metadata:s:s:0", "language=ind", "-disposition:s:0", "default", video)
			submit := func(name string, overwrite bool, subtitles ...string) actionResult {
				t.Helper()
				body, err := json.Marshal(map[string]any{"action": "embed-subtitle", "paths": append([]string{video}, subtitles...), "name": name, "overwrite": overwrite})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("POST", "/api/files/action", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				fileActionHandler(dir)(w, req)
				var result actionResult
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
					t.Fatalf("HTTP %d: %s", w.Code, w.Body)
				}
				return result
			}
			if result := submit(output, false, "new.srt", "bad.srt"); len(result.Completed) != 0 || result.Failed[video] == "" {
				t.Fatal(result)
			}
			single := "clip-single." + format.extension
			if result := submit(single, false, "new.srt"); len(result.Completed) != 1 || result.Completed[0] != single {
				t.Fatal(result)
			}
			if result := submit(output, false, "new.srt", "extra.SRT"); len(result.Completed) != 1 || result.Completed[0] != output {
				t.Fatal(result)
			}
			if result := submit(output, false, "new.srt", "extra.SRT"); result.Failed[video] != "Nama tersebut sudah digunakan." {
				t.Fatal(result)
			}
			streamHash := func(name string) []byte {
				return ffmpeg("-i", name, "-map", "0:v", "-map", "0:a", "-c", "copy", "-f", "streamhash", "-")
			}
			if !bytes.Equal(streamHash(video), streamHash(output)) {
				t.Fatal("video or audio packets changed")
			}
			file, err := os.Open(filepath.Join(dir, output))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			metadata, err := probeMediaFile(context.Background(), file)
			if err != nil || len(metadata.Subtitles) != 3 || metadata.Subtitles[0].Language != "ind" ||
				!metadata.Subtitles[0].Default || metadata.Subtitles[1].Default || metadata.Subtitles[2].Default ||
				metadata.Subtitles[1].Codec != format.codec || metadata.Subtitles[2].Codec != format.codec {
				t.Fatal(metadata.Subtitles, err)
			}
			if got := ffmpeg("-i", output, "-map", "0:s:1", "-f", "srt", "-"); !bytes.Contains(got, []byte("Track baru")) {
				t.Fatalf("missing new subtitle: %s", got)
			}
			if got := ffmpeg("-i", output, "-map", "0:s:2", "-f", "srt", "-"); !bytes.Contains(got, []byte("Extra track")) {
				t.Fatalf("missing extra subtitle: %s", got)
			}
			videoPath := filepath.Join(dir, video)
			if err := os.Chmod(videoPath, 0640); err != nil {
				t.Fatal(err)
			}
			original, err := os.ReadFile(videoPath)
			if err != nil {
				t.Fatal(err)
			}
			if result := submit("", true, "new.srt", "bad.srt"); len(result.Completed) != 0 || result.Failed[video] == "" {
				t.Fatal(result)
			}
			if unchanged, err := os.ReadFile(videoPath); err != nil || !bytes.Equal(original, unchanged) {
				t.Fatal("failed overwrite changed the source", err)
			}
			if result := submit(single, true, "new.srt", "extra.SRT"); len(result.Completed) != 1 || result.Completed[0] != video {
				t.Fatal(result)
			}
			if info, err := os.Stat(videoPath); err != nil || info.Mode().Perm() != 0640 {
				t.Fatal("overwrite did not preserve permissions", info, err)
			}
			if !bytes.Equal(streamHash(video), streamHash(output)) {
				t.Fatal("overwrite changed video or audio packets")
			}
			if got := ffmpeg("-i", video, "-map", "0:s:2", "-f", "srt", "-"); !bytes.Contains(got, []byte("Extra track")) {
				t.Fatalf("overwrite is missing the extra track: %s", got)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".patool-subtitle-") {
					t.Fatal("temporary output left behind:", entry.Name())
				}
			}
		})
	}
}
