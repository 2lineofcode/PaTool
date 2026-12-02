package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"path"
	"regexp"
	"strings"
)

var kiyoJobID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func kiyoHandler(upstream string) http.HandlerFunc {
	return kiyoWithHistory(upstream, nil)
}

func kiyoWithHistory(upstream string, history *jobHistory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && history != nil {
			jobs, err := history.list("kiyo")
			if err != nil {
				http.Error(w, "Riwayat Kiyo tidak bisa dibaca.", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(jobs)
			return
		}
		method, endpoint := "GET", "/jobs"
		var body io.Reader
		if r.Method == "POST" {
			method = "POST"
			if id := r.PathValue("id"); id != "" {
				if !kiyoJobID.MatchString(id) {
					http.Error(w, "Job tidak valid.", 400)
					return
				}
				endpoint = "/jobs/" + id + "/cancel"
			} else {
				input := struct {
					Path         string   `json:"path"`
					SampleStart  *float64 `json:"sampleStart,omitempty"`
					OutputPolicy string   `json:"outputPolicy,omitempty"`
					Model        string   `json:"model"`
					Sensitivity  string   `json:"sensitivity"`
					Max1080      bool     `json:"max1080"`
					SkipCheck    bool     `json:"skipCheck,omitempty"`
				}{Model: "kiyo-v4", Sensitivity: "normal", Max1080: true}
				decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&input); err != nil {
					http.Error(w, "Permintaan tidak valid.", 400)
					return
				}
				if input.SampleStart != nil && (math.IsNaN(*input.SampleStart) || math.IsInf(*input.SampleStart, 0) || *input.SampleStart < 0) {
					http.Error(w, "Detik mulai sample tidak valid.", 400)
					return
				}
				if !validFilePath(input.Path) || !videoExtensions[strings.ToLower(path.Ext(input.Path))] || (input.Model != "kiyo-v4" && input.Model != "kiyo-ltx-v1") || (input.Sensitivity != "normal" && input.Sensitivity != "low" && input.Sensitivity != "high") {
					http.Error(w, "Video, model, atau opsi Kiyo tidak valid.", 400)
					return
				}
				encoded, _ := json.Marshal(input)
				body = bytes.NewReader(encoded)
			}
		}
		request, err := http.NewRequestWithContext(r.Context(), method, upstream+endpoint, body)
		if err != nil {
			http.Error(w, "Worker Kiyo tidak tersedia.", 502)
			return
		}
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response, err := client.Do(request)
		if err != nil {
			http.Error(w, "Worker Kiyo tidak bisa dihubungi.", 502)
			return
		}
		defer response.Body.Close()
		data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
		if err != nil || len(data) > 1<<20 || !json.Valid(data) {
			http.Error(w, "Respons worker Kiyo tidak valid.", 502)
			return
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			var conflict outputConflict
			if response.StatusCode == 409 && json.Unmarshal(data, &conflict) == nil && conflict.Code == "output_exists" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(409)
				w.Write(data)
				return
			}
			var result struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(data, &result)
			if result.Error == "" {
				result.Error = "Worker Kiyo gagal memproses permintaan."
			}
			code := response.StatusCode
			if code != 400 && code != 404 && code != 409 {
				code = 502
			}
			http.Error(w, result.Error, code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if history != nil {
			if id := r.PathValue("id"); id != "" {
				if err := history.event("kiyo", id, "cancel_requested"); err != nil {
					http.Error(w, "Cancel dikirim, riwayat gagal disimpan.", 503)
					return
				}
			} else {
				var job struct{ ID, Status string }
				if err := json.Unmarshal(data, &job); err != nil || !kiyoJobID.MatchString(job.ID) {
					http.Error(w, "Respons job Kiyo tidak valid.", 502)
					return
				}
				if err := history.event("kiyo", job.ID, "submitted"); err != nil {
					http.Error(w, "Job dikirim, riwayat gagal disimpan.", 503)
					return
				}
			}
		}
		w.WriteHeader(response.StatusCode)
		w.Write(data)
	}
}

func archiveKiyo(ctx context.Context, history *jobHistory, upstream string) error {
	data, err := engineRequest(ctx, "GET", upstream+"/jobs", 8<<20)
	if err != nil {
		return err
	}
	var jobs []json.RawMessage
	if err := json.Unmarshal(data, &jobs); err != nil {
		return err
	}
	var failures error
	for i := len(jobs) - 1; i >= 0; i-- {
		var job struct {
			ID, Status string
			jobTimes
		}
		if err := json.Unmarshal(jobs[i], &job); err != nil || !kiyoJobID.MatchString(job.ID) {
			continue
		}
		terminal := job.Status == "done" || job.Status == "error" || job.Status == "skipped" || job.Status == "cancelled"
		var output []byte
		var logErr error
		if terminal {
			// shortcut: oversized logs stay on the worker, add streaming SQLite writes to archive them.
			output, logErr = engineRequest(ctx, "GET", upstream+"/jobs/"+job.ID+"/log", 64<<20)
			if logErr != nil {
				failures = errors.Join(failures, logErr)
				output = nil
			}
		}
		if err := history.save("kiyo", job.ID, job.Status, jobs[i], output, job.jobTimes); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if terminal && logErr == nil {
			if _, err := engineRequest(ctx, "DELETE", upstream+"/jobs/"+job.ID, 8192); err != nil {
				failures = errors.Join(failures, err)
			} else if err := history.event("kiyo", job.ID, "engine_removed"); err != nil {
				failures = errors.Join(failures, fmt.Errorf("kiyo cleanup %s: %w", job.ID, err))
			}
		}
	}
	return failures
}
