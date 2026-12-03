package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const sampleSRT = "1\n00:00:00,000 --> 00:00:02,000\nHello world.\n"

func submitSubtitle(s *subtitleJobs, payload string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	s.handler(response, httptest.NewRequest("POST", "/api/subtitles", strings.NewReader(payload)))
	return response
}
func waitSubtitle(t *testing.T, s *subtitleJobs) subtitleJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		busy := s.busy
		job := s.jobs[0]
		s.mu.Unlock()
		if !busy {
			return job
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("subtitle job did not finish")
	return subtitleJob{}
}
func TestSubtitleRoutingUploadAndOutput(t *testing.T) {
	directory := t.TempDir()
	source := []byte("synthetic media bytes")
	name := "日本 ' input.wav"
	if err := os.WriteFile(filepath.Join(directory, name), source, 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ language, mode, endpoint, field, task string }{{"ja", "en", "/asr", "audio_file", "translate"}, {"auto", "original", "/asr", "audio_file", "transcribe"}, {"ja", "original", "/asr", "audio_file", "transcribe"}, {"ja", "id", "/jp-to-id", "file", ""}} {
		t.Run(test.language+"-"+test.mode, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != test.endpoint {
					t.Error(r.URL)
				}
				if test.endpoint == "/asr" {
					if r.URL.Query().Get("task") != test.task || r.URL.Query().Get("output") != "srt" || r.URL.Query().Get("vad_filter") != "true" {
						t.Error(r.URL)
					}
					want := test.language
					if want == "auto" {
						want = ""
					}
					if r.URL.Query().Get("language") != want {
						t.Error(r.URL)
					}
				}
				reader, err := r.MultipartReader()
				if err != nil {
					t.Error(err)
					return
				}
				part, err := reader.NextPart()
				if err != nil {
					t.Error(err)
					return
				}
				if part.FormName() != test.field || part.FileName() != "media.wav" {
					t.Error(part.Header)
				}
				data, _ := io.ReadAll(part)
				if !bytes.Equal(data, source) {
					t.Error("media upload changed")
				}
				if _, err := reader.NextPart(); err != io.EOF {
					t.Error("extra multipart fields", err)
				}
				w.Write([]byte(sampleSRT))
			}))
			defer upstream.Close()
			s := newSubtitleJobs(directory, upstream.URL, upstream.URL)
			payload, _ := json.Marshal(map[string]string{"path": name, "language": test.language, "mode": test.mode})
			response := submitSubtitle(s, string(payload))
			if response.Code != 202 {
				t.Fatal(response.Code, response.Body.String())
			}
			job := waitSubtitle(t, s)
			if job.Status != "done" || job.OutputSize != len(sampleSRT) || job.Uploaded != int64(len(source)) {
				t.Fatal(job)
			}
			language := test.mode
			if language == "original" && test.language != "auto" {
				language = test.language
			}
			want := strings.TrimSuffix(name, ".wav") + "-sub-" + language + ".srt"
			if job.Output != want {
				t.Fatalf("output %q, want %q", job.Output, want)
			}
			output, err := os.ReadFile(filepath.Join(directory, job.Output))
			if err != nil || string(output) != sampleSRT {
				t.Fatal(err, string(output))
			}
			before, _ := os.ReadFile(filepath.Join(directory, name))
			if !bytes.Equal(before, source) {
				t.Fatal("source changed")
			}
			list := httptest.NewRecorder()
			s.handler(list, httptest.NewRequest("GET", "/api/subtitles", nil))
			if !strings.Contains(list.Body.String(), job.Output) {
				t.Fatal(list.Body.String())
			}
			ask, _ := json.Marshal(map[string]string{"path": name, "language": test.language, "mode": test.mode, "outputPolicy": "ask"})
			conflict := submitSubtitle(s, string(ask))
			if conflict.Code != 409 || !strings.Contains(conflict.Body.String(), `"canOverwrite":true`) {
				t.Fatal(conflict.Code, conflict.Body.String())
			}
			response = submitSubtitle(s, string(payload))
			if response.Code != 202 {
				t.Fatal(response.Code, response.Body.String())
			}
			again := waitSubtitle(t, s)
			if again.Status != "done" || again.Output != strings.TrimSuffix(want, ".srt")+"-2.srt" {
				t.Fatal(again)
			}
			previous, err := os.ReadFile(filepath.Join(directory, job.Output))
			if err != nil || string(previous) != sampleSRT {
				t.Fatal("existing subtitle changed", err)
			}
			overwrite, _ := json.Marshal(map[string]string{"path": name, "language": test.language, "mode": test.mode, "outputPolicy": "overwrite"})
			response = submitSubtitle(s, string(overwrite))
			if response.Code != 202 {
				t.Fatal(response.Code, response.Body.String())
			}
			replaced := waitSubtitle(t, s)
			if replaced.Status != "done" || replaced.Output != want {
				t.Fatal(replaced)
			}

		})
	}
}
func TestSubtitleValidationAndQueue(t *testing.T) {
	directory := t.TempDir()
	_ = os.WriteFile(filepath.Join(directory, "input.wav"), []byte("audio"), 0600)
	_ = os.WriteFile(filepath.Join(directory, "empty.wav"), nil, 0600)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "outside.wav"), []byte("private"), 0600)
	if err := os.Symlink(outside, filepath.Join(directory, "link")); err != nil {
		t.Fatal(err)
	}
	s := newSubtitleJobs(directory, "http://127.0.0.1:1", "http://127.0.0.1:1")
	for _, payload := range []string{`{"path":"../outside.wav","language":"ja","mode":"en"}`, `{"path":"link/outside.wav","language":"ja","mode":"en"}`, `{"path":"input.wav","language":"en","mode":"id"}`, `{"path":"input.wav","language":"ja","mode":"de"}`, `{"path":"input.wav","language":"ja","mode":"en","url":"http://example.invalid"}`, `{"path":"empty.wav","language":"ja","mode":"en"}`, `{"path":"input.txt","language":"ja","mode":"en"}`, `invalid`} {
		response := submitSubtitle(s, payload)
		if response.Code < 400 {
			t.Fatal("invalid accepted", payload, response.Code)
		}
	}
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	tasks := make(chan string, 3)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		task := r.URL.Query().Get("task")
		tasks <- task
		if task == "transcribe" {
			close(started)
			<-release
		}
		w.Write([]byte(sampleSRT))
	}))
	defer func() { once.Do(func() { close(release) }); upstream.Close() }()
	s = newSubtitleJobs(directory, upstream.URL, upstream.URL)
	payload := `{"path":"input.wav","language":"en","mode":"original"}`
	if response := submitSubtitle(s, payload); response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream not started")
	}
	waiting := submitSubtitle(s, payload)
	var queued subtitleJob
	if waiting.Code != 202 || json.Unmarshal(waiting.Body.Bytes(), &queued) != nil || queued.Status != "queued" || queued.StartedAt != 0 {
		t.Fatal(waiting.Code, waiting.Body.String())
	}
	if response := submitSubtitle(s, `{"path":"input.wav","language":"ja","mode":"en"}`); response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	if len(tasks) != 1 {
		t.Fatal("queued jobs started before the first one released")
	}
	cancel := httptest.NewRequest("POST", "/api/subtitles/"+queued.ID+"/cancel", nil)
	cancel.SetPathValue("id", queued.ID)
	cancelled := httptest.NewRecorder()
	s.cancel(cancelled, cancel)
	if cancelled.Code != 200 {
		t.Fatal(cancelled.Code, cancelled.Body.String())
	}
	once.Do(func() { close(release) })
	if job := waitSubtitle(t, s); job.Status != "done" {
		t.Fatal(job)
	}
	if len(tasks) != 2 || <-tasks != "transcribe" || <-tasks != "translate" {
		t.Fatal("queued jobs did not run in order with their saved options")
	}
	s.mu.Lock()
	if s.jobs[1].Status != "cancelled" || s.jobs[2].Status != "done" {
		t.Error(s.jobs)
	}
	s.mu.Unlock()
	protected := http.NewCrossOriginProtection().Handler(http.HandlerFunc(s.handler))
	request := httptest.NewRequest("POST", "/api/subtitles", strings.NewReader(payload))
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("cross-origin accepted")
	}
}

func TestSubtitleQueueSurvivesRestartWithOutputReservation(t *testing.T) {
	directory := t.TempDir()
	for name, content := range map[string]string{"input.wav": "audio", "input-sub-en.srt": "previous"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Write([]byte(sampleSRT))
	}))
	defer upstream.Close()
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	s := newSubtitleJobs(directory, upstream.URL, upstream.URL)
	if err := s.restore(history); err != nil {
		t.Fatal(err)
	}
	s.busy = true
	if response := submitSubtitle(s, `{"path":"input.wav","language":"en","mode":"original","outputPolicy":"overwrite"}`); response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	if response := submitSubtitle(s, `{"path":"input.wav","language":"en","mode":"original","outputPolicy":"ask"}`); response.Code != 409 ||
		!strings.Contains(response.Body.String(), `"canOverwrite":false`) {
		t.Fatal(response.Code, response.Body.String())
	}
	restored := newSubtitleJobs(directory, upstream.URL, upstream.URL)
	if err := restored.restore(history); err != nil {
		t.Fatal(err)
	}
	if err := restored.retryHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	job := waitSubtitle(t, restored)
	if job.Status != "done" || job.Output != "input-sub-en.srt" {
		t.Fatal(job)
	}
	data, err := os.ReadFile(filepath.Join(directory, job.Output))
	if err != nil || string(data) != sampleSRT {
		t.Fatal(err, string(data))
	}
}

func TestSubtitleQueueRevalidatesFilesBeforeProcessing(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"source.wav", "target.wav"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("audio"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Write([]byte(sampleSRT))
	}))
	defer upstream.Close()
	s := newSubtitleJobs(directory, upstream.URL, upstream.URL)
	s.busy = true
	if response := submitSubtitle(s, `{"path":"source.wav","language":"en","mode":"original"}`); response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	if response := submitSubtitle(s, `{"path":"target.wav","language":"en","mode":"original","outputPolicy":"overwrite"}`); response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	source := filepath.Join(directory, "source.wav")
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(source, 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(directory, "target-sub-en.srt")
	if err := os.Symlink("source.wav", target); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.busy = false
	s.startNext()
	s.mu.Unlock()
	if job := waitSubtitle(t, s); job.Status != "error" || job.Output != "" {
		t.Fatal(job)
	}
	s.mu.Lock()
	sourceJob := s.jobs[1]
	s.mu.Unlock()
	if sourceJob.Status != "error" || !strings.Contains(sourceJob.Error, "File sumber") {
		t.Fatal(sourceJob)
	}
	if link, err := os.Readlink(target); err != nil || link != "source.wav" {
		t.Fatal(link, err)
	}
}
func TestSubtitleFailureDoesNotPublishOutput(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
	}{{503, "failure"}, {200, "<html>not subtitles</html>"}, {200, ""}, {200, strings.Repeat("x", (5<<20)+1)}} {
		directory := t.TempDir()
		_ = os.WriteFile(filepath.Join(directory, "input.mp3"), []byte("media"), 0600)
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(test.status)
			w.Write([]byte(test.body))
		}))
		s := newSubtitleJobs(directory, upstream.URL, upstream.URL)
		response := submitSubtitle(s, `{"path":"input.mp3","language":"auto","mode":"original"}`)
		if response.Code != 202 {
			t.Fatal(response.Body.String())
		}
		job := waitSubtitle(t, s)
		upstream.Close()
		if job.Status != "error" || job.Error == "" || job.Output != "" {
			t.Fatal(job)
		}
		files, _ := os.ReadDir(directory)
		if len(files) != 1 {
			t.Fatal("partial/invalid SRT published", files)
		}
	}
}
