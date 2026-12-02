package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var subtitleMedia = regexp.MustCompile(`(?i)\.(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv|mp3|wav|flac|m4a|aac|ogg|opus|aiff)$`)
var subtitleCue = regexp.MustCompile(`(?m)^\d+\r?\n\d{2,}:\d{2}:\d{2},\d{3} --> \d{2,}:\d{2}:\d{2},\d{3}`)

type subtitleJob struct {
	jobTimes
	ID           string `json:"id"`
	OutputPolicy string `json:"-"`
	Input        string `json:"input"`
	Language     string `json:"language"`
	Mode         string `json:"mode"`
	Status       string `json:"status"`
	Uploaded     int64  `json:"uploaded"`
	Size         int64  `json:"size"`
	OutputSize   int    `json:"outputSize,omitempty"`
	Output       string `json:"output,omitempty"`
	Error        string `json:"error,omitempty"`
	HasLog       bool   `json:"hasLog,omitempty"`
}

func (job subtitleJob) MarshalJSON() ([]byte, error) {
	type snapshot subtitleJob
	var duration *int64
	if job.StartedAt > 0 && job.FinishedAt >= job.StartedAt {
		elapsed := job.FinishedAt - job.StartedAt
		duration = &elapsed
	}
	return json.Marshal(struct {
		snapshot
		DurationMs *int64 `json:"durationMs,omitempty"`
	}{snapshot(job), duration})
}

type subtitleJobs struct {
	mu                     sync.Mutex
	jobs                   []subtitleJob
	busy                   bool
	history                *jobHistory
	pending                map[string][]byte
	directory, asr, bridge string
}

func newSubtitleJobs(directory, asr, bridge string) *subtitleJobs {
	return &subtitleJobs{directory: directory, asr: asr, bridge: bridge, jobs: []subtitleJob{}}
}
func (s *subtitleJobs) restore(history *jobHistory) error {
	s.history = history
	s.pending = make(map[string][]byte)
	records, err := history.list("subtitle")
	if err != nil {
		return err
	}
	for _, record := range records {
		var job subtitleJob
		if err := json.Unmarshal(record, &job); err != nil {
			return err
		}
		if job.Status == "uploading" || job.Status == "processing" {
			job.Status, job.Error = "error", "Patool direstart saat memproses subtitle."
			if err := history.save("subtitle", job.ID, job.Status, job, nil, job.jobTimes); err != nil {
				return err
			}
		}
		s.jobs = append(s.jobs, job)
	}
	return nil
}

func (s *subtitleJobs) persist(job subtitleJob, output []byte) {
	if s.history == nil {
		return
	}
	if err := s.history.save("subtitle", job.ID, job.Status, job, output, job.jobTimes); err != nil {
		s.pending[job.ID] = output
		log.Printf("subtitle history %s: %v", job.ID, err)
	} else {
		delete(s.pending, job.ID)
	}
}

func (s *subtitleJobs) retryHistory(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		return nil
	}
	for _, job := range s.jobs {
		if output, pending := s.pending[job.ID]; pending {
			s.persist(job, output)
		}
	}
	return nil
}

func (s *subtitleJobs) update(id string, update func(*subtitleJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].ID == id {
			status := s.jobs[i].Status
			update(&s.jobs[i])
			if status != s.jobs[i].Status {
				s.persist(s.jobs[i], nil)
			}
			return
		}
	}
}
func (s *subtitleJobs) remove(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	if err := s.history.remove("subtitle", id); err != nil {
		historyRemovalError(w, err)
		return
	}
	s.jobs = slices.DeleteFunc(s.jobs, func(job subtitleJob) bool { return job.ID == id })
	delete(s.pending, id)
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"ok":true}`))
}

func (s *subtitleJobs) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.jobs)
		return
	}
	var input struct {
		Path         string `json:"path"`
		OutputPolicy string `json:"outputPolicy,omitempty"`
		Language     string `json:"language"`
		Mode         string `json:"mode"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		http.Error(w, "Permintaan tidak valid.", 400)
		return
	}
	languages := map[string]bool{"auto": true, "ja": true, "en": true, "id": true}
	if !languages[input.Language] || (input.Mode != "original" && input.Mode != "en" && input.Mode != "id") || (input.Mode == "id" && input.Language != "ja") {
		http.Error(w, "Pilihan bahasa/output tidak valid. JP → ID memerlukan sumber Jepang.", 400)
		return
	}
	if !validFilePath(input.Path) || !subtitleMedia.MatchString(input.Path) {
		http.Error(w, "Path audio/video tidak didukung.", 400)
		return
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		http.Error(w, "Downloads tidak tersedia.", 503)
		return
	}
	file, err := root.Open(input.Path)
	if err != nil {
		root.Close()
		http.Error(w, "File tidak tersedia.", 404)
		return
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		file.Close()
		root.Close()
		http.Error(w, "Pilih file audio/video yang tidak kosong.", 400)
		return
	}
	language := input.Mode
	if language == "original" && input.Language != "auto" {
		language = input.Language
	}
	if _, err := selectOutput(root, input.Path, "sub-"+language, ".srt", input.OutputPolicy, nil); err != nil {
		file.Close()
		root.Close()
		outputError(w, err)
		return
	}
	job := subtitleJob{ID: rand.Text(), OutputPolicy: input.OutputPolicy, Input: input.Path, Language: input.Language, Mode: input.Mode, Status: "uploading", Size: info.Size(), jobTimes: jobTimes{StartedAt: time.Now().UnixMilli()}}
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		file.Close()
		root.Close()
		http.Error(w, "Masih ada proses subtitle yang berjalan.", 409)
		return
	}
	if s.history != nil {
		if err := s.history.save("subtitle", job.ID, job.Status, job, nil, job.jobTimes); err != nil {
			s.mu.Unlock()
			file.Close()
			root.Close()
			http.Error(w, "Riwayat subtitle tidak bisa disimpan.", 503)
			return
		}
	}
	s.busy = true
	s.jobs = append([]subtitleJob{job}, s.jobs...)
	if s.history == nil && len(s.jobs) > 20 {
		s.jobs = s.jobs[:20]
	}
	s.mu.Unlock()
	go s.run(job, root, file)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(202)
	json.NewEncoder(w).Encode(job)
}

type subtitleReader struct {
	io.Reader
	count func(int)
}

func (r subtitleReader) Read(buffer []byte) (int, error) {
	n, err := r.Reader.Read(buffer)
	if n > 0 {
		r.count(n)
	}
	return n, err
}
func (s *subtitleJobs) run(job subtitleJob, root *os.Root, file *os.File) {
	defer root.Close()
	defer file.Close()
	var failure error
	var engineLog []byte
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.busy = false
		for i := range s.jobs {
			if s.jobs[i].ID == job.ID && failure != nil {
				s.jobs[i].Status = "error"
				s.jobs[i].FinishedAt = time.Now().UnixMilli()
				s.jobs[i].Error = failure.Error()
				s.jobs[i].HasLog = len(engineLog) > 0
				s.persist(s.jobs[i], engineLog)
			}
		}
	}()
	endpoint, field := s.asr+"/asr", "audio_file"
	if job.Mode == "id" {
		endpoint, field = s.bridge+"/jp-to-id", "file"
	} else {
		params := "?output=srt&vad_filter=true&task="
		if job.Mode == "en" {
			params += "translate"
		} else {
			params += "transcribe"
		}
		if job.Language != "auto" {
			params += "&language=" + job.Language
		}
		endpoint += params
	}
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	uploaded := make(chan error, 1)
	go func() {
		part, err := form.CreateFormFile(field, "media"+strings.ToLower(path.Ext(job.Input)))
		if err == nil {
			_, err = io.Copy(part, subtitleReader{file, func(n int) { s.update(job.ID, func(j *subtitleJob) { j.Uploaded += int64(n) }) }})
		}
		if err == nil {
			err = form.Close()
		}
		writer.CloseWithError(err)
		if err == nil {
			s.update(job.ID, func(j *subtitleJob) { j.Status = "processing" })
		}
		uploaded <- err
	}()
	request, err := http.NewRequest("POST", endpoint, reader)
	if err != nil {
		reader.CloseWithError(err)
		<-uploaded
		failure = fmt.Errorf("Endpoint Whisper tidak valid.")
		return
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	httpClient := &http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := httpClient.Do(request)
	reader.Close()
	uploadError := <-uploaded
	if err != nil {
		failure = fmt.Errorf("Koneksi Whisper terputus atau proses melebihi 2 jam.")
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		engineLog, _ = io.ReadAll(io.LimitReader(response.Body, 1<<20))
		failure = fmt.Errorf("Layanan subtitle gagal (HTTP %d). Periksa layanan Whisper/JP → ID.", response.StatusCode)
		return
	}
	if uploadError != nil {
		failure = fmt.Errorf("Pengiriman media ke Whisper tidak lengkap.")
		return
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (5<<20)+1))
	if err != nil {
		failure = fmt.Errorf("Hasil subtitle tidak bisa dibaca.")
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(bytes.TrimSpace(data)) == 0 {
		failure = fmt.Errorf("Tidak ada ucapan terdeteksi.")
		return
	}
	if len(data) > 5<<20 || !utf8.Valid(data) || !subtitleCue.Match(data) {
		failure = fmt.Errorf("Hasil bukan SRT valid atau melebihi 5 MiB.")
		return
	}
	language := job.Mode
	if language == "original" && job.Language != "auto" {
		language = job.Language
	}
	output, err := selectOutput(root, job.Input, "sub-"+language, ".srt", job.OutputPolicy, nil)
	for err == nil {
		err = saveOutput(root, path.Dir(job.Input), path.Base(output), bytes.NewReader(data), job.OutputPolicy == "overwrite")
		if !os.IsExist(err) || job.OutputPolicy == "ask" {
			break
		}
		output, err = selectOutput(root, job.Input, "sub-"+language, ".srt", job.OutputPolicy, nil)
	}
	if err != nil {
		failure = fmt.Errorf("Gagal menyimpan SRT. Periksa izin folder atau ruang disk.")
		return
	}
	s.update(job.ID, func(j *subtitleJob) {
		j.Status = "done"
		j.FinishedAt = time.Now().UnixMilli()
		j.Output = output
		j.OutputSize = len(data)
	})
}
