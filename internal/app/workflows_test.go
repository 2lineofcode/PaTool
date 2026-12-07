package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestWorkflowGraph(t *testing.T) {
	definition := workflowDefinition{
		Nodes: []workflowNode{
			{ID: "source", Kind: "input", Settings: workflowSettings{Path: "clip.mp4"}},
			{ID: "compress", Kind: "compress", Settings: workflowSettings{Compression: &compressionOptions{}}},
			{ID: "srt", Kind: "subtitle", Settings: workflowSettings{Language: "ja", Mode: "id"}},
			{ID: "sink", Kind: "sink", Settings: workflowSettings{Folder: "."}},
		},
		Edges: []workflowEdge{{"source", "compress", "video"}, {"compress", "srt", "video"}, {"compress", "sink", "video"}, {"srt", "sink", "subtitle"}},
	}
	order, err := definition.order(false)
	if err != nil || len(order) != 4 || order[0].ID != "source" || order[3].ID != "sink" {
		t.Fatalf("order: %v, %v", order, err)
	}
	definition.Edges[0].Source = "srt"
	if _, err := definition.order(false); err == nil {
		t.Fatal("cycle accepted")
	}
	definition.Edges[0].Source = "source"
	definition.Edges[3].Port = "video"
	if _, err := definition.order(false); err == nil {
		t.Fatal("multiple input edges accepted")
	}
	definition.Edges[3] = workflowEdge{"source", "sink", "subtitle"}
	if _, err := definition.order(false); err == nil {
		t.Fatal("video source accepted for SRT")
	}
}

func TestWorkflowRunsAndResumesFailedStage(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { auth.db.Close() })
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"clip.mp4", "kiyo.mp4", "compress.mp4", "subtitle.srt"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "final"), 0700); err != nil {
		t.Fatal(err)
	}
	var jobs []string
	store := workflowStore{db: auth.db, directory: dir, jobs: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		engine := filepath.Base(r.URL.Path)
		if engine == "subtitles" {
			engine = "subtitle"
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		input := map[string]string{"kiyo": "clip.mp4", "compress": "kiyo.mp4", "subtitle": "compress.mp4"}[engine]
		if payload["path"] != input || payload["outputPolicy"] != "new" {
			t.Fatalf("%s: unexpected payload %v", engine, payload)
		}
		jobs = append(jobs, engine)
		job := workflowJob{ID: engine, Status: "done", Output: engine + ".mp4"}
		if engine == "compress" {
			job.Status = "DONE_SUCCESSFUL"
		}
		if engine == "subtitle" {
			job.Output = "subtitle.srt"
			if len(jobs) == 3 {
				job.Status = "cancelled"
			}
		}
		// Existing submission handlers return a durable ID and the archive updates status.
		if err := history.save(engine, job.ID, job.Status, map[string]any{"id": job.ID, "status": job.Status, "output": job.Output, "error": job.Error}, nil, jobTimes{StartedAt: 1000, FinishedAt: 4500}); err != nil {
			t.Fatal(err)
		}
		if job.Status == "cancelled" {
			job.Status = "queued"
		}
		json.NewEncoder(w).Encode(job)
	})}
	if err := store.init(); err != nil {
		t.Fatal(err)
	}
	definition := workflowDefinition{Name: "Rilis",
		Nodes: []workflowNode{
			{ID: "source", Kind: "input", Settings: workflowSettings{Path: "clip.mp4"}},
			{ID: "kiyo", Kind: "kiyo", Settings: workflowSettings{Model: "kiyo-ltx-v1", Sensitivity: "high"}},
			{ID: "compress", Kind: "compress", Settings: workflowSettings{Compression: &compressionOptions{Codec: "hevc", Mode: "quality", Quality: 30, Resolution: "original", AudioBitrate: 128}}},
			{ID: "subtitle", Kind: "subtitle", Settings: workflowSettings{Language: "ja", Mode: "id"}},
			{ID: "sink", Kind: "sink", Settings: workflowSettings{Folder: "final", Name: "episode"}},
		},
		Edges: []workflowEdge{{"source", "kiyo", "video"}, {"kiyo", "compress", "video"}, {"compress", "subtitle", "video"}, {"compress", "sink", "video"}, {"subtitle", "sink", "subtitle"}},
	}
	request := func(method, id, action string, body any, expected int) workflowRecord {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/workflows", bytes.NewReader(data))
		req.SetPathValue("id", id)
		req.SetPathValue("action", action)
		w := httptest.NewRecorder()
		store.handle(w, req)
		if w.Code != expected {
			t.Fatalf("%s %s: %d %s", method, action, w.Code, w.Body.String())
		}
		var result workflowRecord
		if expected == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	record := request("POST", "", "", map[string]any{"version": 0, "definition": definition}, 200)
	request("PUT", record.ID, "", map[string]any{"version": 0, "definition": definition}, 409)
	request("POST", record.ID, "run-node", map[string]any{"version": record.Version, "nodeId": "compress"}, 400)
	single, err := store.singleNodeRun(record, "kiyo")
	if err != nil || single.Target != "kiyo" || single.Steps["source"].Video != "clip.mp4" {
		t.Fatalf("single node from direct input: %+v, %v", single, err)
	}
	request("POST", record.ID, "run", map[string]any{"version": record.Version - 1}, 409)
	record = request("POST", record.ID, "run", map[string]any{"version": record.Version}, 200)
	request("POST", record.ID, "run", map[string]any{"version": record.Version}, 409)
	remove := func(version, expected int) {
		t.Helper()
		req := httptest.NewRequest("DELETE", "/api/workflows/"+record.ID+"?version="+strconv.Itoa(version), nil)
		req.SetPathValue("id", record.ID)
		response := httptest.NewRecorder()
		store.handle(response, req)
		if response.Code != expected {
			t.Fatalf("delete: got %d, want %d: %s", response.Code, expected, response.Body.String())
		}
	}
	remove(record.Version, 409)
	drive := func() workflowRecord {
		t.Helper()
		for range 12 {
			// Read persisted state before every tick, as after a server restart.
			record, err := store.read(ctx, record.ID)
			if err != nil {
				t.Fatal(err)
			}
			if record.Run.Status != "running" {
				return record
			}
			if err := store.advance(ctx, &record); err != nil {
				t.Fatal(err)
			}
		}
		t.Fatal("run did not finish")
		return workflowRecord{}
	}
	failed := drive()
	cancelled := failed.Run.Steps["subtitle"]
	if failed.Run.FailedNode != "subtitle" || failed.Run.Steps["compress"].Status != "done" ||
		cancelled.Status != "failed" || cancelled.JobStatus != "cancelled" || cancelled.Error != "Job berhenti dengan status cancelled." {
		t.Fatalf("unexpected failure: %+v", failed.Run)
	}
	definition.Name = "Rilis baru"
	renamed := request("PUT", record.ID, "", map[string]any{"version": failed.Version, "definition": definition}, 200)
	request("POST", record.ID, "retry", map[string]any{"version": failed.Version}, 409)
	request("POST", record.ID, "retry", map[string]any{"version": renamed.Version, "nodeId": "compress"}, 409)
	video := filepath.Join(dir, "compress.mp4")
	if err := os.Rename(video, video+".missing"); err != nil {
		t.Fatal(err)
	}
	request("POST", record.ID, "retry", map[string]any{"version": renamed.Version, "nodeId": "subtitle"}, 409)
	if err := os.Rename(video+".missing", video); err != nil {
		t.Fatal(err)
	}
	request("POST", record.ID, "retry", map[string]any{"version": renamed.Version, "nodeId": "subtitle"}, 200)
	done := drive()
	if done.Run.Status != "done" || !reflect.DeepEqual(jobs, []string{"kiyo", "compress", "subtitle", "subtitle"}) ||
		!reflect.DeepEqual(done.Run.Outputs, []string{"compress.mp4", "subtitle.srt"}) {
		t.Fatalf("run: %+v; submissions: %v", done.Run, jobs)
	}
	if source := done.Run.Steps["source"]; source.StartedAt <= 0 || source.FinishedAt < source.StartedAt {
		t.Fatalf("input timing: %+v", source.jobTimes)
	}
	compress := done.Run.Steps["compress"]
	if compress.StartedAt != 1000 || compress.FinishedAt != 4500 {
		t.Fatalf("archived job timing: %+v", compress.jobTimes)
	}
	compress.jobTimes = jobTimes{}
	done.Run.Steps["compress"] = compress
	if err := store.write(ctx, &done); err != nil {
		t.Fatal(err)
	}
	list := httptest.NewRecorder()
	store.handle(list, httptest.NewRequest("GET", "/api/workflows", nil))
	var records []workflowRecord
	if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &records) != nil || len(records) != 1 {
		t.Fatal(list.Body.String())
	}
	if step := records[0].Run.Steps["compress"]; step.StartedAt != 1000 || step.FinishedAt != 4500 {
		t.Fatalf("legacy run timing in list: %+v", step.jobTimes)
	}
	legacy := request("GET", record.ID, "", nil, 200)
	if step := legacy.Run.Steps["compress"]; step.StartedAt != 1000 || step.FinishedAt != 4500 {
		t.Fatalf("legacy run timing: %+v", step.jobTimes)
	}
	done = request("PUT", record.ID, "", map[string]any{"version": done.Version, "definition": definition}, 200)
	if step := done.Run.Steps["compress"]; step.StartedAt != 1000 || step.FinishedAt != 4500 {
		t.Fatalf("legacy run timing after save: %+v", step.jobTimes)
	}
	if _, err := os.Stat(filepath.Join(dir, "final", "episode.mp4")); !os.IsNotExist(err) {
		t.Fatalf("legacy sink created another file: %v", err)
	}
	withoutSink := done
	withoutSink.Run.Status = "running"
	withoutSink.Run.Definition.Nodes = withoutSink.Run.Definition.Nodes[:4]
	withoutSink.Run.Definition.Edges = withoutSink.Run.Definition.Edges[:3]
	delete(withoutSink.Run.Steps, "sink")
	if err := store.advance(ctx, &withoutSink); err != nil || !reflect.DeepEqual(withoutSink.Run.Outputs, []string{"compress.mp4", "subtitle.srt"}) {
		t.Fatalf("sinkless workflow: %v, %v", withoutSink.Run.Outputs, err)
	}
	request("POST", record.ID, "run-node", map[string]any{"version": withoutSink.Version - 1, "nodeId": "subtitle"}, 409)
	targeted := request("POST", record.ID, "run-node", map[string]any{"version": withoutSink.Version, "nodeId": "subtitle"}, 200)
	if targeted.Run.Target != "subtitle" || len(targeted.Run.Steps) != 3 || targeted.Run.Steps["compress"].Video != "compress.mp4" {
		t.Fatalf("unexpected targeted run: %+v", targeted.Run)
	}
	targeted = drive()
	if targeted.Run.Status != "done" || !reflect.DeepEqual(targeted.Run.Outputs, []string{"subtitle.srt"}) ||
		!reflect.DeepEqual(jobs, []string{"kiyo", "compress", "subtitle", "subtitle", "subtitle"}) {
		t.Fatalf("targeted run: %+v; submissions: %v", targeted.Run, jobs)
	}
	definition.Nodes[0].Settings.Path = "other.mp4"
	changed := request("PUT", record.ID, "", map[string]any{"version": targeted.Version, "definition": definition}, 200)
	request("POST", record.ID, "run-node", map[string]any{"version": changed.Version, "nodeId": "subtitle"}, 400)
	remove(changed.Version-1, 409)
	remove(changed.Version, 200)
	request("GET", record.ID, "", nil, 404)
	for _, name := range []string{"clip.mp4", "compress.mp4", "subtitle.srt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkflowBatchCreatesDraftsFromPreset(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	store := workflowStore{db: auth.db, directory: t.TempDir()}
	if err := store.init(); err != nil {
		t.Fatal(err)
	}
	sources := []string{"first.cut.mp4", "second.mkv"}
	for _, source := range sources {
		if err := os.WriteFile(filepath.Join(store.directory, source), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	preset := workflowRecord{ID: "preset", Definition: workflowDefinition{
		Name: "Preset",
		Nodes: []workflowNode{
			{ID: "source", Kind: "input", Settings: workflowSettings{Path: "template.mp4"}},
			{ID: "subtitle", Kind: "subtitle", Settings: workflowSettings{Language: "ja", Mode: "id"}},
			{ID: "sink", Kind: "sink", Settings: workflowSettings{Folder: "."}},
		},
		Edges: []workflowEdge{{"source", "subtitle", "video"}, {"subtitle", "sink", "subtitle"}},
	}}
	if err := store.write(ctx, &preset); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	store.register(ctx, mux)
	post := func(paths []string, expected int) []workflowRecord {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"sources": paths, "preset": preset.ID})
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest("POST", "/api/workflows/batch", bytes.NewReader(body)))
		if res.Code != expected {
			t.Fatalf("batch: %d %s", res.Code, res.Body.String())
		}
		var records []workflowRecord
		if expected == 200 && json.Unmarshal(res.Body.Bytes(), &records) != nil {
			t.Fatal(res.Body.String())
		}
		return records
	}
	post([]string{sources[0], "missing.mkv"}, 400)
	post([]string{sources[0], sources[0]}, 400)
	if records, err := store.list(ctx, false); err != nil || len(records) != 1 {
		t.Fatalf("invalid batch partially saved: %v, %v", records, err)
	}
	records := post(sources, 200)
	if len(records) != 2 || records[0].ID == records[1].ID {
		t.Fatalf("unexpected drafts: %v", records)
	}
	for i, record := range records {
		saved, err := store.read(ctx, record.ID)
		if err != nil || !reflect.DeepEqual(record, saved) || record.Version != 1 || record.Run != nil ||
			record.Definition.Name != []string{"first.cut", "second"}[i] ||
			len(record.Definition.Nodes) != 2 || len(record.Definition.Edges) != 1 ||
			record.Definition.node("source").Settings.Path != sources[i] ||
			record.Definition.node("subtitle").Settings != preset.Definition.node("subtitle").Settings {
			t.Fatalf("unexpected batch draft: %+v, %v", record, err)
		}
	}
}

func TestWorkflowDispatchInterrupted(t *testing.T) {
	ctx := context.Background()
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	store := workflowStore{db: auth.db}
	if err := store.init(); err != nil {
		t.Fatal(err)
	}
	definition := workflowDefinition{Name: "Dispatch",
		Nodes: []workflowNode{
			{ID: "source", Kind: "input", Settings: workflowSettings{Path: "clip.mp4"}},
			{ID: "kiyo", Kind: "kiyo", Settings: workflowSettings{Model: "kiyo-ltx-v1", Sensitivity: "high"}},
			{ID: "sink", Kind: "sink", Settings: workflowSettings{Folder: "."}},
		},
		Edges: []workflowEdge{{"source", "kiyo", "video"}, {"kiyo", "sink", "video"}},
	}
	record := workflowRecord{ID: "test", Definition: definition, Run: &workflowRun{Status: "running", Definition: definition,
		Steps: map[string]workflowStep{"source": {Status: "done", Video: "clip.mp4"}, "kiyo": {Status: "submitting"}}}}
	if err := store.write(ctx, &record); err != nil {
		t.Fatal(err)
	}
	if err := store.advance(ctx, &record); err != nil {
		t.Fatal(err)
	}
	if record.Run.Status != "blocked" || record.Run.FailedNode != "kiyo" {
		t.Fatalf("unsafe dispatch recovery: %+v", record.Run)
	}
}

func TestWorkflowProgress(t *testing.T) {
	percent := 38.5
	for _, test := range []struct {
		kind  string
		job   workflowJob
		want  float64
		phase string
	}{
		{"kiyo", workflowJob{Status: "running", Log: "\x1b[32mdetect: 36.5%\x1b[0m\rltx: 38.5%"}, 38.5, "ltx"},
		{"compress", workflowJob{Status: "RUNNING", Progress: &percent}, 38.5, ""},
		{"subtitle", workflowJob{Status: "uploading", Uploaded: 25, Size: 100}, 25, ""},
		{"subtitle", workflowJob{Status: "processing", Uploaded: 100, Size: 100}, -1, ""},
	} {
		got, phase := test.job.progress(test.kind)
		if phase != test.phase || test.want < 0 && got != nil || test.want >= 0 && (got == nil || *got != test.want) {
			t.Fatalf("%s progress: %v %q, want %v %q", test.kind, got, phase, test.want, test.phase)
		}
	}
}
