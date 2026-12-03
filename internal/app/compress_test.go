package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testTaskID = "a15aad55-38b9-43d7-90f5-e87e96980d02"

func TestArchiveCompressSavesTerminalStatusWhenReportMissing(t *testing.T) {
	root, logs := t.TempDir(), t.TempDir()
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { auth.db.Close() })
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	if err := history.save("compress", testTaskID, "RUNNING", compressionJob{ID: testTaskID, Status: "RUNNING"}, nil, jobTimes{}); err != nil {
		t.Fatal(err)
	}

	const output = "movie-compress-gpu-av1.mkv"
	task := ffmateTask{ID: testTaskID, Status: "DONE_SUCCESSFUL", Labels: []string{compressionLabel}}
	task.Input.Raw, task.Output.Raw = "/downloads/movie.mp4", "/downloads/"+output
	task.Metadata.CaptureLog = true
	deleted := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/tasks":
			json.NewEncoder(w).Encode([]ffmateTask{task})
		case "DELETE /api/v1/tasks/" + testTaskID:
			deleted <- struct{}{}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	if err := archiveCompress(t.Context(), history, root, upstream.URL, logs); err == nil || len(deleted) != 0 {
		t.Fatalf("missing report: archive error %v, deleted %d", err, len(deleted))
	}
	jobs, err := history.list("compress")
	var job compressionJob
	if err != nil || len(jobs) != 1 || json.Unmarshal(jobs[0], &job) != nil || job.Status != "DONE_SUCCESSFUL" || job.HasLog {
		t.Fatalf("missing report: jobs %s, error %v", jobs, err)
	}

	report := filepath.Join(logs, compressionReportFile(output))
	if err := os.WriteFile(report, []byte("encode complete"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := archiveCompress(t.Context(), history, root, upstream.URL, logs); err != nil || len(deleted) != 1 {
		t.Fatalf("report available: archive error %v, deleted %d", err, len(deleted))
	}
	var archived []byte
	err = auth.db.QueryRow("SELECT log FROM jobs WHERE engine='compress' AND id=?", testTaskID).Scan(&archived)
	if err != nil || string(archived) != "encode complete" {
		t.Fatalf("report available: archived %q, error %v", archived, err)
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatalf("archived report still on disk: %v", err)
	}
}

func TestCompressionCommand(t *testing.T) {
	for _, codec := range []string{"h264", "hevc", "av1"} {
		command, err := compressionCommand(compressionOptions{Codec: codec, Quality: 28})
		if err != nil || !strings.Contains(command, "-n -i ${INPUT_FILE}") || strings.Contains(command, "-y") || !strings.HasSuffix(command, "${OUTPUT_FILE}") {
			t.Fatal(command, err)
		}
	}
	for _, codec := range []string{"hevc", "av1"} {
		command, err := compressionCommand(compressionOptions{Container: "mkv", Codec: codec, Quality: 28})
		if err != nil || strings.Contains(command, "-movflags") || strings.Contains(command, "-tag:v") {
			t.Fatal(command, err)
		}
	}
	for _, test := range []struct {
		codec   string
		quality int
	}{{"copy", 28}, {"hevc;sh", 28}, {"hevc", 0}, {"av1", 41}} {
		if _, err := compressionCommand(compressionOptions{Codec: test.codec, Quality: test.quality}); err == nil {
			t.Fatal("invalid encoder settings accepted", test)
		}
	}
}
func TestCompressionCreateBoundary(t *testing.T) {
	directory := t.TempDir()
	filename := "video ' 日本 $(example).MP4"
	if err := os.WriteFile(filepath.Join(directory, filename), []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "outside.mp4"), []byte("private"), 0600)
	if err := os.Symlink(outside, filepath.Join(directory, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bad&&name.mp4", "bad${OUTPUT_FILE}.mp4"} {
		_ = os.WriteFile(filepath.Join(directory, name), nil, 0600)
	}
	calls := 0
	var outputs []string
	stem := "/downloads/" + strings.TrimSuffix(filename, ".MP4")
	wantOutputs := []string{stem + "-compress-gpu-h265.mp4", stem + "-compress-gpu-h265-2.mp4", stem + "-compress-gpu-h265.mkv"}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method == "GET" && r.URL.Path == "/api/v1/tasks" {
			tasks := make([]ffmateTask, 0, len(outputs))
			for _, output := range outputs {
				var task ffmateTask
				task.Output.Raw = output
				tasks = append(tasks, task)
			}
			json.NewEncoder(w).Encode(tasks)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/v1/tasks" {
			t.Error("unexpected upstream request", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["inputFile"] != "/downloads/"+filename {
			t.Error(body)
		}
		if strings.Contains(body["command"].(string), filename) || !strings.Contains(body["command"].(string), "${INPUT_FILE}") {
			t.Error("input path inserted into command")
		}
		output := body["outputFile"].(string)
		if len(outputs) >= len(wantOutputs) || output != wantOutputs[len(outputs)] {
			t.Error(output)
		}
		outputs = append(outputs, output)
		if body["preProcessing"] != nil || body["postProcessing"] != nil {
			t.Error("unexpected scripts")
		}
		json.NewEncoder(w).Encode(map[string]any{"uuid": testTaskID, "status": "QUEUED", "labels": []string{compressionLabel}, "inputFile": map[string]string{"raw": body["inputFile"].(string)}, "outputFile": map[string]string{"raw": output}})
	}))
	defer upstream.Close()
	handler := compressionHandler(directory, upstream.URL)
	for _, payload := range []string{
		`{"path":"../outside.mp4","codec":"hevc","quality":28}`,
		`{"path":"link/outside.mp4","codec":"hevc","quality":28}`,
		`{"path":"missing.mp4","codec":"hevc","quality":28}`,
		`{"path":"bad&&name.mp4","codec":"hevc","quality":28}`,
		`{"path":"bad${OUTPUT_FILE}.mp4","codec":"hevc","quality":28}`,
		`{"path":"video.mp4","codec":"hevc","quality":28,"command":"rm -rf /"}`,
		`{"path":"video.mp4","codec":"hevc","quality":100}`,
		`{"path":"video.mp4","codec":"hevc","quality":28,"container":"mov"}`,
		`not json`,
	} {
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest("POST", "/api/compress", strings.NewReader(payload)))
		if response.Code != 400 {
			t.Errorf("%s: got %d", payload, response.Code)
		}
	}
	if calls != 0 {
		t.Fatal("invalid input reached FFmate")
	}
	payload, _ := json.Marshal(map[string]any{"path": filename, "codec": "hevc", "quality": 28})
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("POST", "/api/compress", strings.NewReader(string(payload))))
	if response.Code != 201 || response.Header().Get("Content-Type") != "application/json" {
		t.Fatal(response.Code, response.Body.String())
	}
	var job compressionJob
	_ = json.Unmarshal(response.Body.Bytes(), &job)
	if job.Input != filename || job.Output == filename || job.ID != testTaskID {
		t.Fatal(job)
	}
	second := httptest.NewRecorder()
	handler(second, httptest.NewRequest("POST", "/api/compress", strings.NewReader(string(payload))))
	if second.Code != 201 || len(outputs) != 2 || outputs[0] == outputs[1] {
		t.Fatal("queued output reused", second.Code, outputs)
	}
	for _, policy := range []string{"ask", "overwrite"} {
		request, _ := json.Marshal(map[string]any{"path": filename, "codec": "hevc", "quality": 28, "outputPolicy": policy})
		conflict := httptest.NewRecorder()
		handler(conflict, httptest.NewRequest("POST", "/api/compress", strings.NewReader(string(request))))
		if conflict.Code != 409 || !strings.Contains(conflict.Body.String(), `"canOverwrite":false`) {
			t.Fatal("queued output allowed overwrite", conflict.Code, conflict.Body.String())
		}
	}
	mkvPayload, _ := json.Marshal(map[string]any{"path": filename, "codec": "hevc", "quality": 28, "container": "mkv", "outputPolicy": "ask"})
	mkv := httptest.NewRecorder()
	handler(mkv, httptest.NewRequest("POST", "/api/compress", strings.NewReader(string(mkvPayload))))
	if mkv.Code != 201 || len(outputs) != 3 || outputs[2] != wantOutputs[2] {
		t.Fatal(mkv.Code, mkv.Body.String(), outputs)
	}
	original, _ := os.ReadFile(filepath.Join(directory, filename))
	if string(original) != "video" {
		t.Fatal("source changed")
	}
}
func TestCompressionListCancelAndUpstreamFailure(t *testing.T) {
	task := ffmateTask{ID: testTaskID, Status: "RUNNING", Labels: []string{compressionLabel}}
	task.Input.Raw = "/downloads/input.mp4"
	task.Output.Raw = "/downloads/compressed.mp4"
	cancelCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cancel") {
			if r.Method != "PATCH" {
				t.Error(r.Method)
			}
			cancelCalls++
			w.WriteHeader(204)
			return
		}
		if r.URL.Path == "/api/v1/tasks" {
			other := task
			other.Labels = nil
			json.NewEncoder(w).Encode([]ffmateTask{other, task})
			return
		}
		json.NewEncoder(w).Encode(task)
	}))
	defer upstream.Close()
	handler := compressionHandler(t.TempDir(), upstream.URL)
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/compress", nil))
	var jobs []compressionJob
	_ = json.Unmarshal(response.Body.Bytes(), &jobs)
	if len(jobs) != 1 || jobs[0].Input != "input.mp4" {
		t.Fatal(response.Body.String())
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/compress/{id}/cancel", http.NewCrossOriginProtection().Handler(handler))
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/"+testTaskID+"/cancel", nil))
	if response.Code != 200 || cancelCalls != 1 {
		t.Fatal(response.Code, response.Body.String())
	}
	task.Labels = nil
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/"+testTaskID+"/cancel", nil))
	if response.Code != 403 || cancelCalls != 1 {
		t.Fatal("cancelled non-Patool job")
	}
	request := httptest.NewRequest("POST", "/api/compress/"+testTaskID+"/cancel", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("cross-origin cancel accepted")
	}
	failed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer failed.Close()
	response = httptest.NewRecorder()
	compressionHandler(t.TempDir(), failed.URL)(response, httptest.NewRequest("GET", "/api/compress", nil))
	if response.Code != 502 {
		t.Fatal("upstream error hidden")
	}
}

func TestCompressionAdvancedSettings(t *testing.T) {
	options := compressionOptions{Codec: "hevc", Mode: "bitrate", Quality: 30, VideoBitrate: 1200, Resolution: "720", FPS: 30, AudioBitrate: 96}
	command, err := compressionCommand(options)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-rc vbr", "-multipass fullres", "-b:v 1200k -maxrate 2400k -bufsize 4800k", "min(iw,1280)", "min(ih,720)", "min(source_fps,30)", "-map 0:a:0?", "-ac 2 -b:a 96k"} {
		if !strings.Contains(command, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, mutate := range []func(*compressionOptions){func(o *compressionOptions) { o.VideoBitrate = 0 }, func(o *compressionOptions) { o.VideoBitrate = 50001 }, func(o *compressionOptions) { o.Resolution = "720;bad" }, func(o *compressionOptions) { o.FPS = 120 }, func(o *compressionOptions) { o.AudioBitrate = 320 }, func(o *compressionOptions) { o.Mode = "shell" }} {
		invalid := options
		mutate(&invalid)
		if _, err := compressionCommand(invalid); err == nil {
			t.Fatal("invalid options accepted", invalid)
		}
	}
	options.AudioBitrate = -1
	command, err = compressionCommand(options)
	if err != nil || !strings.Contains(command, "-an") || strings.Contains(command, "-map 0:a") {
		t.Fatal(command, err)
	}
}
func TestCompressionRemovePreservesFilesAndRejectsActive(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"input.mp4", "output.mp4"} {
		_ = os.WriteFile(filepath.Join(directory, name), []byte("keep"), 0600)
	}
	task := ffmateTask{ID: testTaskID, Status: "DONE_SUCCESSFUL", Labels: []string{compressionLabel}}
	task.Input.Raw = "/downloads/input.mp4"
	task.Output.Raw = "/downloads/output.mp4"
	deleted := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deleted++
			w.WriteHeader(204)
			return
		}
		if r.URL.Path == "/api/v1/tasks" {
			json.NewEncoder(w).Encode([]ffmateTask{task})
			return
		}
		json.NewEncoder(w).Encode(task)
	}))
	defer upstream.Close()
	handler := compressionHandler(directory, upstream.URL)
	mux := http.NewServeMux()
	mux.Handle("POST /api/compress/{id}/remove", handler)
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/compress", nil))
	var jobs []compressionJob
	_ = json.Unmarshal(response.Body.Bytes(), &jobs)
	if len(jobs) != 1 || jobs[0].InputSize == nil || *jobs[0].InputSize != 4 || jobs[0].OutputSize == nil || *jobs[0].OutputSize != 4 {
		t.Fatal(response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/"+testTaskID+"/remove", nil))
	if response.Code != 200 || deleted != 1 {
		t.Fatal(response.Code)
	}
	for _, name := range []string{"input.mp4", "output.mp4"} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil || string(data) != "keep" {
			t.Fatal("media deleted", name)
		}
	}
	task.Status = "RUNNING"
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/compress/"+testTaskID+"/remove", nil))
	if response.Code != 409 || deleted != 1 {
		t.Fatal("active job removed")
	}
}
