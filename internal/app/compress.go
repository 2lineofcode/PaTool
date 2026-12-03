package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const compressionLabel = "patool-compress"

var taskID = regexp.MustCompile(`^[a-f0-9-]{36}$`)
var videoExtensions = map[string]bool{".mp4": true, ".mkv": true, ".mov": true, ".webm": true, ".m4v": true, ".avi": true, ".ts": true, ".mpg": true, ".mpeg": true, ".ogv": true}

type ffmateTask struct {
	jobTimes
	ID       string   `json:"uuid"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Progress float64  `json:"progress"`
	Error    string   `json:"error"`
	Labels   []string `json:"labels"`
	Metadata struct {
		Options    *compressionOptions `json:"patoolCompression"`
		Sample     *compressionSample  `json:"patoolSample,omitempty"`
		CaptureLog bool                `json:"patoolLog"`
	} `json:"metadata"`
	Input struct {
		Raw      string `json:"raw"`
		Resolved string `json:"resolved"`
	} `json:"inputFile"`
	Output struct {
		Raw      string `json:"raw"`
		Resolved string `json:"resolved"`
	} `json:"outputFile"`
}
type compressionJob struct {
	jobTimes
	Sample     *compressionSample  `json:"sample,omitempty"`
	ID         string              `json:"id"`
	Input      string              `json:"input"`
	Output     string              `json:"output"`
	Status     string              `json:"status"`
	Progress   float64             `json:"progress"`
	Error      string              `json:"error,omitempty"`
	HasLog     bool                `json:"hasLog,omitempty"`
	InputSize  *int64              `json:"inputSize,omitempty"`
	OutputSize *int64              `json:"outputSize,omitempty"`
	Options    *compressionOptions `json:"options,omitempty"`
}

func (t ffmateTask) job() (compressionJob, bool) {
	input, output := t.Input.Resolved, t.Output.Resolved
	if input == "" {
		input = t.Input.Raw
	}
	if output == "" {
		output = t.Output.Raw
	}
	input = strings.TrimPrefix(input, "/downloads/")
	output = strings.TrimPrefix(output, "/downloads/")
	valid := strings.HasPrefix(t.Input.Raw, "/downloads/") && strings.HasPrefix(t.Output.Raw, "/downloads/") && slices.Contains(t.Labels, compressionLabel) && validFilePath(input) && validFilePath(output)
	return compressionJob{jobTimes: t.jobTimes, ID: t.ID, Input: input, Output: output, Status: t.Status, Progress: t.Progress, Error: t.Error, Options: t.Metadata.Options, Sample: t.Metadata.Sample}, valid
}

func compressionHandler(directory, upstream string) http.HandlerFunc {
	return compressionWithHistory(directory, upstream, nil)
}

func compressionWithHistory(directory, upstream string, history *jobHistory) http.HandlerFunc {
	var outputMu sync.Mutex
	return func(w http.ResponseWriter, r *http.Request) {
		call := func(method, endpoint string, payload any, result any) error {
			return callFFmate(r.Context(), upstream, method, endpoint, payload, result)
		}
		reply := func(value any) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(value)
		}
		if r.URL.Path == "/api/compress/presets" || r.PathValue("preset") != "" {
			handleCompressionPresets(w, r, call)
			return
		}
		if r.Method == http.MethodGet {
			if history != nil {
				jobs, err := history.list("compress")
				if err != nil {
					http.Error(w, "Riwayat Compress tidak bisa dibaca.", 503)
					return
				}
				reply(jobs)
				return
			}
			var tasks []ffmateTask
			// shortcut: show jobs among the 100 newest FFmate tasks; add pagination for larger histories.
			if err := call("GET", "/api/v1/tasks?perPage=100", nil, &tasks); err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			jobs := []compressionJob{}
			for _, task := range tasks {
				if job, ok := task.job(); ok {
					compressionSizes(directory, &job)
					jobs = append(jobs, job)
				}
			}
			reply(jobs)
			return
		}
		if id := r.PathValue("id"); id != "" {
			if !taskID.MatchString(id) {
				http.Error(w, "Task tidak valid.", 400)
				return
			}
			if history != nil && strings.HasSuffix(r.URL.Path, "/remove") {
				if err := history.remove("compress", id); err != nil {
					historyRemovalError(w, err)
					return
				}
				reply(map[string]bool{"ok": true})
				return
			}
			var task ffmateTask
			if err := call("GET", "/api/v1/tasks/"+id, nil, &task); err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			if _, ok := task.job(); !ok {
				http.Error(w, "Bukan job compress Patool.", 403)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/remove") {
				if !strings.HasPrefix(task.Status, "DONE_") {
					http.Error(w, "Job aktif tidak boleh dihapus. Gunakan Cancel terlebih dahulu.", 409)
					return
				}
				if err := call("DELETE", "/api/v1/tasks/"+id, nil, nil); err != nil {
					http.Error(w, err.Error(), 502)
					return
				}
				reply(map[string]bool{"ok": true})
				return
			}
			if !strings.HasPrefix(task.Status, "DONE_") {
				if err := call("PATCH", "/api/v1/tasks/"+id+"/cancel", nil, nil); err != nil {
					http.Error(w, err.Error(), 502)
					return
				}
				if history != nil {
					if err := history.event("compress", id, "cancel_requested"); err != nil {
						http.Error(w, "Cancel dikirim, riwayat gagal disimpan.", 503)
						return
					}
				}
			}
			reply(map[string]bool{"ok": true})
			return
		}
		var input struct {
			Path         string   `json:"path"`
			OutputPolicy string   `json:"outputPolicy,omitempty"`
			SampleStart  *float64 `json:"sampleStart"`
			compressionOptions
		}

		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			http.Error(w, "Permintaan tidak valid.", 400)
			return
		}
		options, err := normalizeCompression(input.compressionOptions)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		command, err := compressionCommand(options)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if !validFilePath(input.Path) || !videoExtensions[strings.ToLower(path.Ext(input.Path))] || strings.Contains(input.Path, "${") || strings.Contains(input.Path, "&&") || strings.ContainsFunc(input.Path, unicode.IsControl) {
			http.Error(w, "Path video tidak didukung.", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", 503)
			return
		}
		defer root.Close()
		// FFmate opens the same path in its own mount: reject symlink components there too.
		parts := strings.Split(input.Path, "/")
		for i := range parts {
			info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				http.Error(w, "Video tidak tersedia atau berupa symlink.", 400)
				return
			}
			if i == len(parts)-1 && !info.Mode().IsRegular() {
				http.Error(w, "Bukan file video.", 400)
				return
			}
		}
		var sourceDuration float64
		if input.SampleStart != nil || options.TargetSizeMB > 0 {
			sourceDuration, err = probeCompressionDuration(r.Context(), root, input.Path)
			if err != nil {
				http.Error(w, "Durasi video tidak bisa dibaca.", 400)
				return
			}
		}
		if options.TargetSizeMB > 0 {
			options, err = targetCompressionBitrate(options, sourceDuration)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			command, err = compressionCommand(options)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		}
		var sample *compressionSample
		taskName := "compress"
		if input.SampleStart != nil {
			duration, err := sampleDuration(sourceDuration, *input.SampleStart)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			sample = &compressionSample{Start: *input.SampleStart, Duration: duration, SourceDuration: sourceDuration}
			command = compressionSampleCommand(command, *sample)
			taskName = "sample"
		}
		// Unarchived tasks retain ownership of their output and report paths.
		outputMu.Lock()
		defer outputMu.Unlock()
		occupied := map[string]bool{}
		for page := 0; ; page++ {
			var tasks []ffmateTask
			if err := call("GET", fmt.Sprintf("/api/v1/tasks?perPage=100&page=%d", page), nil, &tasks); err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			for _, task := range tasks {
				occupied[strings.TrimPrefix(task.Output.Raw, "/downloads/")] = true
				occupied[strings.TrimPrefix(task.Output.Resolved, "/downloads/")] = true
			}
			if len(tasks) < 100 {
				break
			}
		}
		codec := options.Codec
		if codec == "hevc" {
			codec = "h265"
		}
		output, err := selectOutput(root, input.Path, taskName+"-"+options.Engine+"-"+codec, "."+options.Container, input.OutputPolicy, occupied)
		if err != nil {
			outputError(w, err)
			return
		}
		if input.OutputPolicy == "overwrite" {
			command = "--patool-overwrite " + command
		}
		payload := map[string]any{"name": path.Base(input.Path), "inputFile": "/downloads/" + input.Path, "outputFile": "/downloads/" + output, "command": command, "labels": []string{compressionLabel}, "priority": 0, "metadata": map[string]any{"patoolCompression": options, "patoolSample": sample, "patoolLog": history != nil}}
		var task ffmateTask
		if err := call("POST", "/api/v1/tasks", payload, &task); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		job, ok := task.job()
		if !ok {
			http.Error(w, "Respons job FFmate tidak valid.", 502)
			return
		}
		if history != nil {
			compressionSizes(directory, &job)
			data, err := json.Marshal(job)
			if err == nil {
				err = history.submitted("compress", job.ID, job.Status, data)
			}
			if err != nil {
				http.Error(w, "Job dikirim, riwayat gagal disimpan.", 503)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		reply(job)
	}
}

func callFFmate(ctx context.Context, upstream, method, endpoint string, payload any, result any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, upstream+endpoint, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("FFmate tidak bisa dihubungi.")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("FFmate menolak permintaan (%d).", response.StatusCode)
	}
	if result != nil {
		if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(result); err != nil {
			return fmt.Errorf("Respons FFmate tidak valid.")
		}
	}
	return nil
}

func compressionSizes(directory string, job *compressionJob) {
	if root, err := os.OpenRoot(directory); err == nil {
		if info, err := root.Stat(job.Input); err == nil && info.Mode().IsRegular() {
			size := info.Size()
			job.InputSize = &size
		}
		if job.Status == "DONE_SUCCESSFUL" {
			if info, err := root.Stat(job.Output); err == nil && info.Mode().IsRegular() {
				size := info.Size()
				job.OutputSize = &size
			}
		}
		root.Close()
	}
}

var compressionReportName = regexp.MustCompile(`^(compressed|sample)-[a-z0-9]+-[A-Z2-7]{26}\.mp4$`)
var namedCompressionReport = regexp.MustCompile(`^.+-(compress|sample)-(gpu|cpu)-(h264|h265|av1)(-[0-9]+)?\.(mp4|mkv)$`)

func compressionReportFile(output string) string {
	name := path.Base(output)
	if compressionReportName.MatchString(name) {
		return name + ".log"
	}
	if namedCompressionReport.MatchString(name) {
		return fmt.Sprintf("%x.log", sha256.Sum256([]byte("/downloads/"+output)))
	}
	return ""
}

func archiveCompress(ctx context.Context, history *jobHistory, directory, upstream, logDirectory string) error {
	var tasks []ffmateTask
	for page := 0; ; page++ {
		var batch []ffmateTask
		if err := callFFmate(ctx, upstream, "GET", fmt.Sprintf("/api/v1/tasks?perPage=100&page=%d", page), nil, &batch); err != nil {
			return err
		}
		tasks = append(tasks, batch...)
		if len(batch) < 100 {
			break
		}
	}
	var failures error
	for i := len(tasks) - 1; i >= 0; i-- {
		task := tasks[i]
		job, ok := task.job()
		if !ok || !taskID.MatchString(job.ID) {
			continue
		}
		terminal := strings.HasPrefix(job.Status, "DONE_")
		compressionSizes(directory, &job)
		var report []byte
		var reportPath string
		var reportErr error
		if terminal {
			if name := compressionReportFile(job.Output); name != "" {
				reportPath = filepath.Join(logDirectory, name)
				file, err := os.Open(reportPath)
				switch {
				case err == nil:
					// shortcut: oversized reports stay on disk, add streaming SQLite writes to archive them.
					report, err = io.ReadAll(io.LimitReader(file, (64<<20)+1))
					file.Close()
					if err != nil || len(report) > 64<<20 {
						reportErr = fmt.Errorf("compress report %s unreadable or oversized", job.ID)
					}
				case !os.IsNotExist(err) || (task.Metadata.CaptureLog && job.Status == "DONE_SUCCESSFUL"):
					reportErr = fmt.Errorf("compress report %s: %w", job.ID, err)
				}
			} else if task.Metadata.CaptureLog && job.Status == "DONE_SUCCESSFUL" {
				reportErr = fmt.Errorf("invalid compress log name for %s", job.ID)
			}
		}
		if reportErr != nil {
			failures = errors.Join(failures, reportErr)
			report = nil
		}
		job.HasLog = len(report) > 0
		if err := history.save("compress", job.ID, job.Status, job, report, task.jobTimes); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if !terminal || reportErr != nil {
			continue
		}
		if err := callFFmate(ctx, upstream, "DELETE", "/api/v1/tasks/"+job.ID, nil, nil); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if report != nil {
			if err := os.Remove(reportPath); err != nil && !os.IsNotExist(err) {
				failures = errors.Join(failures, err)
			}
		}
		if err := history.event("compress", job.ID, "engine_removed"); err != nil {
			failures = errors.Join(failures, err)
		}
	}
	return failures
}
