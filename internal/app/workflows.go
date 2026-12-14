package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type workflowStore struct {
	db        *sql.DB
	directory string
	jobs      http.Handler
}

type workflowRecord struct {
	ID         string             `json:"id"`
	Version    int                `json:"version"`
	Definition workflowDefinition `json:"definition"`
	Run        *workflowRun       `json:"run,omitempty"`
}

type workflowRun struct {
	Status     string                  `json:"status"`
	Target     string                  `json:"target,omitempty"`
	Definition workflowDefinition      `json:"definition"`
	Steps      map[string]workflowStep `json:"steps"`
	StartedAt  int64                   `json:"startedAt"`
	FinishedAt int64                   `json:"finishedAt,omitempty"`
	FailedNode string                  `json:"failedNode,omitempty"`
	Outputs    []string                `json:"outputs,omitempty"`
}

type workflowStep struct {
	jobTimes
	Status          string   `json:"status"`
	JobID           string   `json:"jobId,omitempty"`
	JobStatus       string   `json:"jobStatus,omitempty"`
	Phase           string   `json:"phase,omitempty"`
	Video           string   `json:"video,omitempty"`
	Subtitle        string   `json:"subtitle,omitempty"`
	EnglishSubtitle string   `json:"englishSubtitle,omitempty"`
	Progress        *float64 `json:"progress,omitempty"`
	Outputs         []string `json:"outputs,omitempty"`
	Error           string   `json:"error,omitempty"`
}

type workflowJob struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Output        string   `json:"output"`
	Error         string   `json:"error"`
	EnglishOutput string   `json:"englishOutput"`
	Progress      *float64 `json:"progress"`
	Uploaded      int64    `json:"uploaded"`
	Size          int64    `json:"size"`
	Log           string   `json:"log"`
}

var workflowKiyoANSI = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
var workflowKiyoPercent = regexp.MustCompile(`(?:^|[\r\n])[ \t]*(preparing|detect|ltx|remaster|remux):[ \t]*(\d{1,3}(?:\.\d+)?)[ \t]*%`)

func (j workflowJob) progress(kind string) (*float64, string) {
	switch kind {
	case "compress":
		if j.Status != "QUEUED" && j.Progress != nil && *j.Progress >= 0 && *j.Progress <= 100 {
			return j.Progress, ""
		}
	case "subtitle":
		if j.Status == "uploading" && j.Size > 0 {
			progress := min(100, max(0, float64(j.Uploaded)*100/float64(j.Size)))
			return &progress, ""
		}
	case "kiyo":
		matches := workflowKiyoPercent.FindAllStringSubmatch(workflowKiyoANSI.ReplaceAllString(j.Log, ""), -1)
		for i := len(matches) - 1; i >= 0; i-- {
			if value, err := strconv.ParseFloat(matches[i][2], 64); err == nil && value <= 100 {
				return &value, matches[i][1]
			}
		}
	}
	return nil, ""
}

func (s workflowStore) init() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS workflows (
		id TEXT PRIMARY KEY, version INTEGER NOT NULL, running INTEGER NOT NULL,
		updated_at INTEGER NOT NULL, data BLOB NOT NULL
	)`)
	return err
}

func (s workflowStore) register(ctx context.Context, mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workflows", s.handle)
	mux.HandleFunc("GET /api/workflows/{id}", s.handle)
	guard := http.NewCrossOriginProtection()
	mux.Handle("POST /api/workflows/batch", guard.Handler(http.HandlerFunc(s.createBatch)))
	for _, pattern := range []string{"POST /api/workflows", "PUT /api/workflows/{id}", "POST /api/workflows/{id}/{action}", "DELETE /api/workflows/{id}"} {
		mux.Handle(pattern, guard.Handler(http.HandlerFunc(s.handle)))
	}
	go s.runLoop(ctx)
}

func (s workflowStore) read(ctx context.Context, id string) (workflowRecord, error) {
	var data []byte
	var record workflowRecord
	err := s.db.QueryRowContext(ctx, "SELECT data FROM workflows WHERE id=?", id).Scan(&data)
	if err == nil {
		err = json.Unmarshal(data, &record)
	}
	return record, err
}

func (s workflowStore) list(ctx context.Context, running bool) ([]workflowRecord, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM workflows WHERE NOT ? OR running=1 ORDER BY updated_at DESC", running)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := []workflowRecord{}
	for rows.Next() {
		var data []byte
		var record workflowRecord
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

var errWorkflowChanged = errors.New("Pipeline berubah. Muat ulang sebelum melanjutkan.")

func (s workflowStore) write(ctx context.Context, record *workflowRecord) error {
	return writeWorkflow(ctx, s.db, record)
}

func writeWorkflow(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, record *workflowRecord) error {
	previous := record.Version
	next := *record
	next.Version++
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	running := record.Run != nil && record.Run.Status == "running"
	var result sql.Result
	if previous == 0 {
		result, err = db.ExecContext(ctx, "INSERT INTO workflows (id, version, running, updated_at, data) VALUES (?,?,?,?,?)",
			record.ID, next.Version, running, time.Now().UnixMilli(), data)
	} else {
		result, err = db.ExecContext(ctx, "UPDATE workflows SET version=?,running=?,updated_at=?,data=? WHERE id=? AND version=?",
			next.Version, running, time.Now().UnixMilli(), data, record.ID, previous)
	}
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errWorkflowChanged
	}
	record.Version = next.Version
	return nil
}

func replyWorkflow(w http.ResponseWriter, value any, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "Pipeline tidak ditemukan.", http.StatusNotFound)
	case errors.Is(err, errWorkflowChanged):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, "Pipeline tidak bisa dibaca atau disimpan.", http.StatusServiceUnavailable)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(value)
	}
}

func (s workflowStore) handle(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	if id == "" && r.Method == http.MethodGet {
		records, err := s.list(ctx, false)
		for _, record := range records {
			s.fillArchivedStepTimes(ctx, record.Run)
		}
		replyWorkflow(w, records, err)
		return
	}
	record := workflowRecord{ID: rand.Text()}
	if id != "" {
		existing, err := s.read(ctx, id)
		if err != nil {
			replyWorkflow(w, nil, err)
			return
		}
		record = existing
	}
	if r.Method == http.MethodGet {
		s.fillArchivedStepTimes(ctx, record.Run)
		replyWorkflow(w, record, nil)
		return
	}
	if record.Run != nil && record.Run.Status == "running" {
		http.Error(w, "Pipeline sedang berjalan.", http.StatusConflict)
		return
	}
	if r.Method == http.MethodDelete {
		result, err := s.db.ExecContext(ctx, "DELETE FROM workflows WHERE id=? AND version=? AND running=0", id, r.URL.Query().Get("version"))
		if err == nil {
			count, countErr := result.RowsAffected()
			err = countErr
			if err == nil && count != 1 {
				err = errWorkflowChanged
			}
		}
		replyWorkflow(w, map[string]bool{"ok": true}, err)
		return
	}
	action := r.PathValue("action")
	var request struct {
		NodeID  string `json:"nodeId"`
		Version int    `json:"version"`
	}
	if action == "run" || action == "run-node" || action == "retry" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request); err != nil {
			http.Error(w, "Permintaan run tidak valid.", http.StatusBadRequest)
			return
		}
		if request.Version != record.Version {
			replyWorkflow(w, nil, errWorkflowChanged)
			return
		}
	}
	switch action {
	case "":
		var payload struct {
			Version    int                `json:"version"`
			Definition workflowDefinition `json:"definition"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			http.Error(w, "Definisi pipeline tidak valid.", http.StatusBadRequest)
			return
		}
		if payload.Version != record.Version {
			replyWorkflow(w, nil, errWorkflowChanged)
			return
		}
		payload.Definition.Name = strings.TrimSpace(payload.Definition.Name)
		if len(payload.Definition.Name) == 0 || len(payload.Definition.Name) > 240 {
			http.Error(w, "Masukkan nama pipeline.", http.StatusBadRequest)
			return
		}
		if _, err := payload.Definition.order(false); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		record.Definition = payload.Definition
	case "run":
		if _, err := record.Definition.order(true); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		record.Run = &workflowRun{Status: "running", Definition: record.Definition, Steps: map[string]workflowStep{}, StartedAt: time.Now().UnixMilli()}
	case "run-node":
		run, err := s.singleNodeRun(record, request.NodeID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		record.Run = run
	case "retry":
		run := record.Run
		if run == nil || run.Status != "failed" || (request.NodeID != "" && request.NodeID != run.FailedNode) ||
			!reflect.DeepEqual(record.Definition.Nodes, run.Definition.Nodes) ||
			!reflect.DeepEqual(record.Definition.Edges, run.Definition.Edges) {
			http.Error(w, "Run ini tidak bisa dicoba ulang.", http.StatusConflict)
			return
		}
		for _, edge := range run.Definition.Edges {
			if run.Target != "" && edge.Target != run.Target {
				continue
			}
			source, target := run.Steps[edge.Source], run.Steps[edge.Target]
			if source.Status != "done" || target.Status == "done" {
				continue
			}
			file := source.Video
			if edge.Port == "subtitle" {
				file = source.Subtitle
			}
			if !mutablePath(file) || s.checkInput(file) != nil {
				http.Error(w, fmt.Sprintf("File masukan %q tidak tersedia. Pulihkan file atau jalankan ulang node sebelumnya.", file), http.StatusConflict)
				return
			}
		}
		delete(run.Steps, run.FailedNode)
		run.Status, run.FailedNode, run.FinishedAt = "running", "", 0
	default:
		http.NotFound(w, r)
		return
	}
	s.fillArchivedStepTimes(ctx, record.Run)
	err := s.write(ctx, &record)
	replyWorkflow(w, record, err)
}

func (s workflowStore) createBatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var request struct {
		Sources    []string            `json:"sources"`
		Preset     string              `json:"preset"`
		Definition *workflowDefinition `json:"definition"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&request); err != nil ||
		len(request.Sources) < 2 || len(request.Sources) > 100 || (request.Preset == "") == (request.Definition == nil) {
		http.Error(w, "Pilih preset dan 2–100 video.", http.StatusBadRequest)
		return
	}
	definition := request.Definition
	if definition == nil {
		preset, err := s.read(ctx, request.Preset)
		if err != nil {
			replyWorkflow(w, nil, err)
			return
		}
		definition = &preset.Definition
	}
	var nodes []workflowNode
	edges := []workflowEdge{}
	input := -1
	for _, node := range definition.Nodes {
		if node.Kind == "input" {
			if input != -1 {
				http.Error(w, "Preset batch membutuhkan satu Input Source.", http.StatusBadRequest)
				return
			}
			input = len(nodes)
		}
		if node.Kind != "sink" {
			nodes = append(nodes, node)
		}
	}
	for _, edge := range definition.Edges {
		if definition.node(edge.Target).Kind != "sink" {
			edges = append(edges, edge)
		}
	}
	if input < 0 {
		http.Error(w, "Preset membutuhkan satu Input Source.", http.StatusBadRequest)
		return
	}
	if request.Preset != "" && len(nodes) < 2 {
		http.Error(w, "Preset tersimpan membutuhkan node proses.", http.StatusBadRequest)
		return
	}
	if _, err := (workflowDefinition{Nodes: nodes, Edges: edges}).order(false); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	records := make([]workflowRecord, 0, len(request.Sources))
	seen := make(map[string]bool)
	for _, source := range request.Sources {
		settings := workflowSettings{Path: source}
		if settings.validate("input") != nil || seen[source] || s.checkInput(source) != nil {
			http.Error(w, fmt.Sprintf("Video sumber %q tidak tersedia, tidak valid, atau dipilih dua kali.", source), http.StatusBadRequest)
			return
		}
		seen[source] = true
		name := []rune(strings.TrimSpace(strings.TrimSuffix(path.Base(source), path.Ext(source))))
		if len(name) == 0 {
			name = []rune("Pipeline baru")
		}
		copiedNodes := append([]workflowNode(nil), nodes...)
		copiedNodes[input].Settings = settings
		definition := workflowDefinition{Name: string(name[:min(60, len(name))]), Nodes: copiedNodes, Edges: edges}
		records = append(records, workflowRecord{ID: rand.Text(), Definition: definition})
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		replyWorkflow(w, nil, err)
		return
	}
	defer tx.Rollback()
	for i := range records {
		if err := writeWorkflow(ctx, tx, &records[i]); err != nil {
			replyWorkflow(w, nil, err)
			return
		}
	}
	replyWorkflow(w, records, tx.Commit())
}

func (s workflowStore) fillArchivedStepTimes(ctx context.Context, run *workflowRun) {
	if run == nil {
		return
	}
	for _, node := range run.Definition.Nodes {
		step := run.Steps[node.ID]
		if step.JobID == "" || (step.StartedAt != 0 && step.FinishedAt != 0) {
			continue
		}
		var start, end sql.NullInt64
		if err := s.db.QueryRowContext(ctx, "SELECT start_time,end_time FROM jobs WHERE engine=? AND id=?", node.Kind, step.JobID).Scan(&start, &end); err == nil {
			if step.StartedAt == 0 {
				step.StartedAt = start.Int64
			}
			if step.FinishedAt == 0 {
				step.FinishedAt = end.Int64
			}
			run.Steps[node.ID] = step
		}
	}
}

func (s workflowStore) singleNodeRun(record workflowRecord, target string) (*workflowRun, error) {
	definition := record.Definition
	targetNode := definition.node(target)
	if targetNode.ID == "" || targetNode.Kind == "input" || targetNode.Kind == "sink" {
		return nil, fmt.Errorf("Pilih node yang memproses video atau subtitle.")
	}
	if err := targetNode.Settings.validate(targetNode.Kind); err != nil {
		return nil, err
	}
	input := definition.videoSource(target)
	if input == "" {
		return nil, fmt.Errorf("Sambungkan node ini ke sumber video.")
	}
	subtitleInput := definition.source(target, "subtitle")
	if targetNode.Kind == "mux" && subtitleInput == "" {
		return nil, fmt.Errorf("Sambungkan node ini ke keluaran SRT dari Subtitle.")
	}
	steps := map[string]workflowStep{}
	previous := record.Run
	var collect func(string, bool) error
	collect = func(id string, direct bool) error {
		if id == "" {
			return nil
		}
		node := definition.node(id)
		if node.Kind == "input" {
			if err := node.Settings.validate(node.Kind); err != nil {
				return err
			}
			step := workflowStep{Status: "done", Video: node.Settings.Path}
			if !direct {
				if previous == nil || previous.Definition.node(id).Settings.Path != node.Settings.Path {
					return fmt.Errorf("Input Source berubah. Jalankan node sebelumnya dulu.")
				}
				step.jobTimes = previous.Steps[id].jobTimes
			}
			steps[id] = step
			return nil
		}
		if steps[id].Status == "done" {
			return nil
		}
		video, subtitle := definition.videoSource(id), definition.source(id, "subtitle")
		if previous != nil {
			old := previous.Definition.node(id)
			step := previous.Steps[id]
			if step.Status == "done" && mutablePath(step.Video) && old.Kind == node.Kind &&
				reflect.DeepEqual(old.Settings, node.Settings) && previous.Definition.videoSource(id) == video &&
				previous.Definition.source(id, "subtitle") == subtitle {
				if err := collect(video, false); err != nil {
					return err
				}
				if err := collect(subtitle, false); err != nil {
					return err
				}
				steps[id] = step
				return nil
			}
		}
		return fmt.Errorf("Jalankan node sebelumnya dulu agar hasil masukannya tersedia dan sesuai pengaturan.")
	}
	if err := collect(input, true); err != nil {
		return nil, err
	}
	if err := collect(subtitleInput, true); err != nil {
		return nil, err
	}
	if previous != nil {
		order, err := definition.order(false)
		if err != nil {
			return nil, err
		}
		invalidated := map[string]bool{target: true}
		for _, node := range order {
			id := node.ID
			if invalidated[id] || invalidated[definition.videoSource(id)] || invalidated[definition.source(id, "subtitle")] {
				invalidated[id] = true
				continue
			}
			if node.Kind != "input" && node.Kind != "sink" && previous.Steps[id].Status == "done" {
				// Keep reusable results from other branches so a later mux can use both inputs.
				_ = collect(id, false)
			}
		}
	}
	started := time.Now().UnixMilli()
	if err := s.checkInput(steps[input].Video); err != nil {
		return nil, err
	}
	if targetNode.Kind == "mux" {
		srt := steps[subtitleInput].Subtitle
		if !mutablePath(srt) || s.checkInput(srt) != nil {
			return nil, fmt.Errorf("Hasil SRT belum tersedia. Jalankan node Subtitle dulu.")
		}
	}
	if definition.node(input).Kind == "input" {
		step := steps[input]
		step.jobTimes = jobTimes{StartedAt: started, FinishedAt: time.Now().UnixMilli()}
		steps[input] = step
	}
	return &workflowRun{Status: "running", Target: target, Definition: definition, Steps: steps, StartedAt: time.Now().UnixMilli()}, nil
}

func (s workflowStore) runLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	muxDone := make(chan struct{}, 1)
	var muxing string
	advance := func(record *workflowRecord) {
		if err := s.advance(ctx, record); err != nil && ctx.Err() == nil && !errors.Is(err, errWorkflowChanged) {
			log.Printf("workflow %s: %v", record.ID, err)
		}
	}
	for ctx.Err() == nil {
		select {
		case <-muxDone:
			muxing = ""
		default:
		}
		records, err := s.list(ctx, true)
		if err != nil && ctx.Err() == nil {
			log.Printf("workflows: %v", err)
		}
		for _, record := range records {
			if ctx.Err() != nil {
				return
			}
			if record.ID == muxing {
				continue
			}
			if record.Run.readyToMux() {
				if muxing == "" {
					muxing = record.ID
					go func(record workflowRecord) {
						defer func() { muxDone <- struct{}{} }()
						advance(&record)
					}(record)
				}
				continue
			}
			advance(&record)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *workflowRun) fail(id, status, message string) {
	step := r.Steps[id]
	step.Status, step.Error, step.Progress, step.Phase = status, message, nil, ""
	r.Steps[id] = step
	r.Status, r.FailedNode, r.FinishedAt = status, id, time.Now().UnixMilli()
}

func (s workflowStore) advance(ctx context.Context, record *workflowRecord) error {
	run := record.Run
	order, err := run.order()
	if err != nil {
		return err
	}
	for _, node := range order {
		step := run.Steps[node.ID]
		if step.Status == "done" {
			continue
		}
		if step.Status == "submitting" {
			message := "Status pengiriman job tidak diketahui. Cek antrean sebelum memulai run baru."
			if node.Kind == "mux" {
				message = "Tanam subtitle terputus. Periksa file hasil sebelum menjalankan ulang node."
			}
			run.fail(node.ID, "blocked", message)
			return s.write(ctx, record)
		}
		var video, subtitle string
		for _, edge := range run.Definition.Edges {
			if edge.Target == node.ID {
				if edge.Port == "subtitle" {
					subtitle = run.Steps[edge.Source].Subtitle
				} else {
					video = run.Steps[edge.Source].Video
				}
			}
		}
		switch {
		case step.JobID != "":
			var job workflowJob
			var raw []byte
			var start, end sql.NullInt64
			err := s.db.QueryRowContext(ctx, "SELECT data,start_time,end_time FROM jobs WHERE engine=? AND id=?", node.Kind, step.JobID).Scan(&raw, &start, &end)
			if errors.Is(err, sql.ErrNoRows) {
				run.fail(node.ID, "blocked", "Job tidak ditemukan di riwayat. Cek antrean sebelum memulai run baru.")
				return s.write(ctx, record)
			}
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &job); err != nil {
				return err
			}
			timing := jobTimes{StartedAt: start.Int64, FinishedAt: end.Int64}
			timingChanged := timing != step.jobTimes
			step.jobTimes = timing
			run.Steps[node.ID] = step
			if job.Status == "done" || job.Status == "DONE_SUCCESSFUL" {
				if !mutablePath(job.Output) {
					run.fail(node.ID, "failed", "Job selesai tanpa path hasil yang valid.")
					return s.write(ctx, record)
				}
				step.Status, step.JobStatus, step.Video, step.Progress, step.Phase = "done", job.Status, job.Output, nil, ""
				if node.Kind == "subtitle" {
					step.Video, step.Subtitle = video, job.Output
					if mutablePath(job.EnglishOutput) {
						step.EnglishSubtitle = job.EnglishOutput
					}
				}
			} else if strings.HasPrefix(job.Status, "DONE_") || job.Status == "error" || job.Status == "cancelled" || job.Status == "skipped" {
				if job.Error == "" {
					job.Error = "Job berhenti dengan status " + job.Status + "."
				}
				step.JobStatus = job.Status
				run.Steps[node.ID] = step
				run.fail(node.ID, "failed", job.Error)
				return s.write(ctx, record)
			} else {
				progress, phase := job.progress(node.Kind)
				if !timingChanged && job.Status == step.JobStatus && phase == step.Phase && reflect.DeepEqual(progress, step.Progress) {
					return nil
				}
				step.JobStatus, step.Progress, step.Phase = job.Status, progress, phase
			}
		case node.Kind == "input":
			started := time.Now().UnixMilli()
			step.jobTimes = jobTimes{StartedAt: started}
			if err := s.checkInput(node.Settings.Path); err != nil {
				step.FinishedAt = time.Now().UnixMilli()
				run.Steps[node.ID] = step
				run.fail(node.ID, "failed", err.Error())
				return s.write(ctx, record)
			}
			step.Status, step.Video, step.FinishedAt = "done", node.Settings.Path, time.Now().UnixMilli()
		case node.Kind == "sink":
			// Existing graphs can keep their Sink Output as a reference to upstream files.
			started := time.Now().UnixMilli()
			step.Status, step.Outputs = "done", workflowPaths(video, subtitle)
			step.jobTimes = jobTimes{StartedAt: started, FinishedAt: time.Now().UnixMilli()}
		case node.Kind == "mux":
			source := run.Definition.source(node.ID, "subtitle")
			videoInput := run.Definition.videoSource(node.ID)
			if run.Definition.sampleSource(videoInput) != run.Definition.sampleSource(run.Definition.videoSource(source)) {
				run.fail(node.ID, "failed", "Video dan SRT harus berasal dari sample yang sama.")
				return s.write(ctx, record)
			}
			step = workflowStep{Status: "submitting", Phase: "muxing", jobTimes: jobTimes{StartedAt: time.Now().UnixMilli()}}
			run.Steps[node.ID] = step
			if err := s.write(ctx, record); err != nil {
				return err
			}
			producer := run.Definition.videoProducer(videoInput)
			compressed := producer.Kind == "compress" && run.Steps[producer.ID].Video == video
			options := subtitleMuxOptions{
				overwrite:             compressed && (node.Settings.OverwriteCompress == nil || *node.Settings.OverwriteCompress),
				replacePipelineTracks: compressed,
			}
			output, err := s.muxSubtitles(ctx, video, run.Steps[source], run.Definition.node(source).Settings, options)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			step.FinishedAt = time.Now().UnixMilli()
			if err != nil {
				run.Steps[node.ID] = step
				run.fail(node.ID, "failed", err.Error())
				return s.write(ctx, record)
			}
			step.Status, step.Phase, step.Video = "done", "", output
		default:
			// Reserve the dispatch before calling engines that do not support idempotency keys.
			run.Steps[node.ID] = workflowStep{Status: "submitting"}
			if err := s.write(ctx, record); err != nil {
				return err
			}
			job, status, err := s.submit(ctx, node, video)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				state, message := "failed", err.Error()
				if status >= 500 {
					state, message = "blocked", "Pengiriman job tidak bisa dikonfirmasi. Cek antrean sebelum memulai run baru. "+message
				}
				run.fail(node.ID, state, message)
				return s.write(ctx, record)
			}
			step = workflowStep{Status: "running", JobID: job.ID, JobStatus: job.Status}
		}
		run.Steps[node.ID] = step
		return s.write(ctx, record)
	}
	run.Status, run.FinishedAt = "done", time.Now().UnixMilli()
	if step := run.Steps[run.Target]; run.Target != "" {
		if order[0].Kind == "subtitle" {
			run.Outputs = workflowPaths(step.Subtitle, step.EnglishSubtitle)
		} else {
			run.Outputs = workflowPaths(step.Video)
		}
	} else {
		run.Outputs = run.outputPaths(order)
	}
	return s.write(ctx, record)
}

func (r *workflowRun) order() ([]workflowNode, error) {
	if r.Target != "" {
		return []workflowNode{r.Definition.node(r.Target)}, nil
	}
	return r.Definition.order(true)
}

func (r *workflowRun) readyToMux() bool {
	order, err := r.order()
	if err == nil {
		for _, node := range order {
			status := r.Steps[node.ID].Status
			if status != "done" {
				return node.Kind == "mux" && status == ""
			}
		}
	}
	return false
}

func (s workflowStore) muxSubtitles(ctx context.Context, video string, step workflowStep, settings workflowSettings, options subtitleMuxOptions) (string, error) {
	ext := strings.ToLower(path.Ext(video))
	if !mutablePath(video) || (ext != ".mkv" && ext != ".mp4") {
		return "", fmt.Errorf("Tanam Subtitle membutuhkan video MKV atau MP4.")
	}
	language := settings.Language
	if settings.Mode == "en" || settings.Mode == "id" {
		language = settings.Mode
	}
	code := map[string]string{"id": "ind", "en": "eng", "ja": "jpn"}[language]
	tracks := []subtitleMuxTrack{{path: step.Subtitle, language: code, preferred: true}}
	if step.EnglishSubtitle != "" && step.EnglishSubtitle != step.Subtitle {
		tracks = append(tracks, subtitleMuxTrack{path: step.EnglishSubtitle, language: "eng"})
	}
	for _, track := range tracks {
		if !mutablePath(track.path) || !strings.EqualFold(path.Ext(track.path), ".srt") || s.checkInput(track.path) != nil {
			return "", fmt.Errorf("File SRT tidak tersedia. Jalankan ulang node Subtitle.")
		}
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return "", fmt.Errorf("Downloads tidak tersedia.")
	}
	defer root.Close()
	destination := ""
	if !options.overwrite {
		name, err := availableOutput(root, video, "sub", ext, nil)
		if err != nil {
			return "", fmt.Errorf("Nama file hasil Tanam Subtitle tidak bisa dibuat.")
		}
		destination = path.Base(name)
	}
	output, err := embedSubtitleTracks(ctx, root, video, tracks, destination, options)
	if err != nil {
		return "", fmt.Errorf("Gagal menanam subtitle: %w", err)
	}
	(&jobHistory{db: s.db}).recordSubtitleMux(ctx, root, video, output)
	return output, nil
}

func workflowPaths(paths ...string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, name := range paths {
		if name != "" && !seen[name] {
			result = append(result, name)
			seen[name] = true
		}
	}
	return result
}

func (r *workflowRun) outputPaths(order []workflowNode) []string {
	kinds := make(map[string]string, len(order))
	for _, node := range order {
		kinds[node.ID] = node.Kind
	}
	consumed := make(map[string]bool)
	consumedVideo := make(map[string]bool)
	for _, edge := range r.Definition.Edges {
		step := r.Steps[edge.Source]
		switch kinds[edge.Target] {
		case "kiyo", "compress":
			consumedVideo[r.Definition.videoProducer(edge.Source).ID] = true
		case "mux":
			if edge.Port == "subtitle" {
				consumed[step.Subtitle], consumed[step.EnglishSubtitle] = true, true
			} else {
				consumedVideo[r.Definition.videoProducer(edge.Source).ID] = true
			}
		}
	}
	var paths []string
	for _, node := range order {
		step := r.Steps[node.ID]
		switch node.Kind {
		case "kiyo", "compress", "mux":
			if !consumedVideo[node.ID] {
				paths = append(paths, step.Video)
			}
		case "subtitle":
			for _, file := range workflowPaths(step.Subtitle, step.EnglishSubtitle) {
				if !consumed[file] {
					paths = append(paths, file)
				}
			}
		case "sink":
			paths = append(paths, step.Outputs...)
		}
	}
	return workflowPaths(paths...)
}

func (s workflowStore) submit(ctx context.Context, node workflowNode, video string) (workflowJob, int, error) {
	var job workflowJob
	endpoint := map[string]string{"kiyo": "/api/kiyo", "compress": "/api/compress", "subtitle": "/api/subtitles"}[node.Kind]
	var options any
	args := node.Settings
	switch node.Kind {
	case "kiyo":
		options = map[string]any{
			"model": args.Model, "sensitivity": args.Sensitivity, "max1080": args.Max1080,
			"skipCheck": args.SkipCheck == nil || *args.SkipCheck,
		}
	case "compress":
		options = args.Compression
	case "subtitle":
		options = map[string]string{"language": args.Language, "mode": args.Mode}
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return job, 400, err
	}
	payload := map[string]any{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return job, 400, err
	}
	payload["path"], payload["outputPolicy"] = video, "new"
	if node.Kind == "kiyo" || node.Kind == "compress" {
		if args.SampleStart != nil {
			payload["sampleStart"] = *args.SampleStart
		}
		if args.OutputPolicy != "" {
			payload["outputPolicy"] = args.OutputPolicy
		}
	}
	raw, err = json.Marshal(payload)
	if err != nil {
		return job, 400, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return job, 400, err
	}
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	s.jobs.ServeHTTP(response, req)
	if response.Code >= 300 {
		var conflict outputConflict
		if response.Code == http.StatusConflict && json.Unmarshal(response.Body.Bytes(), &conflict) == nil && conflict.Code == "output_exists" {
			return job, response.Code, fmt.Errorf("File hasil %q sudah ada. Ubah pengaturan nama output sebelum menjalankan kembali.", conflict.Path)
		}
		return job, response.Code, errors.New(strings.TrimSpace(response.Body.String()))
	}
	if err := json.Unmarshal(response.Body.Bytes(), &job); err != nil || job.ID == "" {
		return job, 502, fmt.Errorf("Respons antrean tidak valid.")
	}
	return job, response.Code, nil
}

func (s workflowStore) checkInput(name string) error {
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return fmt.Errorf("Downloads tidak tersedia.")
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("Video sumber tidak tersedia atau kosong.")
	}
	return nil
}
