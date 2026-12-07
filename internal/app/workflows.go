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
		Sources []string `json:"sources"`
		Preset  string   `json:"preset"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&request); err != nil ||
		len(request.Sources) < 2 || len(request.Sources) > 100 || request.Preset == "" {
		http.Error(w, "Pilih preset dan 2–100 video.", http.StatusBadRequest)
		return
	}
	preset, err := s.read(ctx, request.Preset)
	if err != nil {
		replyWorkflow(w, nil, err)
		return
	}
	var nodes []workflowNode
	var edges []workflowEdge
	input := -1
	for _, node := range preset.Definition.Nodes {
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
	for _, edge := range preset.Definition.Edges {
		if preset.Definition.node(edge.Target).Kind != "sink" {
			edges = append(edges, edge)
		}
	}
	if input < 0 || len(nodes) < 2 {
		http.Error(w, "Preset membutuhkan Input Source dan node proses.", http.StatusBadRequest)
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
		if _, err := definition.order(false); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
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
		return nil, fmt.Errorf("Pilih node Kiyo / LTX, Compress, atau Subtitle.")
	}
	if err := targetNode.Settings.validate(targetNode.Kind); err != nil {
		return nil, err
	}
	input := definition.videoSource(target)
	if input == "" {
		return nil, fmt.Errorf("Sambungkan node ini ke sumber video.")
	}
	steps := map[string]workflowStep{}
	previous := record.Run
	for id := input; id != ""; id = definition.videoSource(id) {
		node := definition.node(id)
		if node.Kind == "input" {
			if err := node.Settings.validate(node.Kind); err != nil {
				return nil, err
			}
			if id != input && previous.Definition.node(id).Settings.Path != node.Settings.Path {
				return nil, fmt.Errorf("Input Source berubah. Jalankan node sebelumnya dulu.")
			}
			steps[id] = workflowStep{Status: "done", Video: node.Settings.Path}
			if id != input {
				step := steps[id]
				step.jobTimes = previous.Steps[id].jobTimes
				steps[id] = step
			}
			break
		}
		if previous != nil {
			old := previous.Definition.node(id)
			step := previous.Steps[id]
			if step.Status == "done" && mutablePath(step.Video) && old.Kind == node.Kind &&
				reflect.DeepEqual(old.Settings, node.Settings) && previous.Definition.videoSource(id) == definition.videoSource(id) {
				steps[id] = step
				continue
			}
		}
		return nil, fmt.Errorf("Jalankan node sebelumnya dulu agar hasil masukannya tersedia dan sesuai pengaturan.")
	}
	started := time.Now().UnixMilli()
	if err := s.checkInput(steps[input].Video); err != nil {
		return nil, err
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
	for ctx.Err() == nil {
		records, err := s.list(ctx, true)
		if err != nil && ctx.Err() == nil {
			log.Printf("workflows: %v", err)
		}
		for _, record := range records {
			if ctx.Err() != nil {
				return
			}
			if err := s.advance(ctx, &record); err != nil && ctx.Err() == nil && !errors.Is(err, errWorkflowChanged) {
				log.Printf("workflow %s: %v", record.ID, err)
			}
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
	order := []workflowNode{run.Definition.node(run.Target)}
	if run.Target == "" {
		var err error
		order, err = run.Definition.order(true)
		if err != nil {
			return err
		}
	}
	for _, node := range order {
		step := run.Steps[node.ID]
		if step.Status == "done" {
			continue
		}
		if step.Status == "submitting" {
			run.fail(node.ID, "blocked", "Status pengiriman job tidak diketahui. Cek antrean sebelum memulai run baru.")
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
	for _, edge := range r.Definition.Edges {
		if kind := kinds[edge.Target]; kind == "kiyo" || kind == "compress" {
			consumed[r.Steps[edge.Source].Video] = true
		}
	}
	var paths []string
	for _, node := range order {
		step := r.Steps[node.ID]
		switch node.Kind {
		case "kiyo", "compress":
			if !consumed[step.Video] {
				paths = append(paths, step.Video)
			}
		case "subtitle":
			paths = append(paths, step.Subtitle, step.EnglishSubtitle)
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
		options = map[string]any{"model": args.Model, "sensitivity": args.Sensitivity, "max1080": args.Max1080}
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
