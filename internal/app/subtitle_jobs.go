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

	"golang.org/x/sys/unix"
)

var subtitleMedia = regexp.MustCompile(`(?i)\.(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv|mp3|wav|flac|m4a|aac|ogg|opus|aiff)$`)
var subtitleCue = regexp.MustCompile(`(?m)^\d+\r?\n\d{2,}:\d{2}:\d{2},\d{3} --> \d{2,}:\d{2}:\d{2},\d{3}`)

type subtitleJob struct {
	jobTimes
	ID                string `json:"id"`
	OutputPolicy      string `json:"outputPolicy,omitempty"`
	Target            string `json:"target,omitempty"`
	Input             string `json:"input"`
	Language          string `json:"language"`
	Mode              string `json:"mode"`
	Status            string `json:"status"`
	Uploaded          int64  `json:"uploaded"`
	Size              int64  `json:"size"`
	OutputSize        int    `json:"outputSize,omitempty"`
	Output            string `json:"output,omitempty"`
	EnglishTarget     string `json:"englishTarget,omitempty"`
	EnglishOutput     string `json:"englishOutput,omitempty"`
	EnglishOutputSize int    `json:"englishOutputSize,omitempty"`
	Error             string `json:"error,omitempty"`
	HasLog            bool   `json:"hasLog,omitempty"`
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
	if len(s.pending) > 0 {
		for _, job := range s.jobs {
			if output, pending := s.pending[job.ID]; pending {
				s.persist(job, output)
			}
		}
	}
	s.startNext()
	return nil
}

// startNext is called with mu held; the slice stores the latest submission first.
func (s *subtitleJobs) startNext() {
	if s.busy {
		return
	}
	for i := len(s.jobs) - 1; i >= 0; i-- {
		job := s.jobs[i]
		if job.Status != "queued" {
			continue
		}
		job.Status = "uploading"
		job.StartedAt = time.Now().UnixMilli()
		if s.history != nil {
			if err := s.history.save("subtitle", job.ID, job.Status, job, nil, job.jobTimes); err != nil {
				log.Printf("subtitle start %s: %v", job.ID, err)
				return
			}
		}
		s.jobs[i] = job
		s.busy = true
		go s.run(job)
		return
	}
}

func (s *subtitleJobs) occupiedOutputs() map[string]bool {
	occupied := make(map[string]bool)
	for _, job := range s.jobs {
		if job.Status == "queued" || job.Status == "uploading" || job.Status == "processing" {
			occupied[job.Target] = true
			if job.EnglishTarget != "" {
				occupied[job.EnglishTarget] = true
			}
		}
	}
	return occupied
}

func (job subtitleJob) outputTask() string {
	if job.Mode == "original" && job.Language != "auto" {
		return "sub-" + job.Language
	}
	return "sub-" + job.Mode
}

func (job *subtitleJob) selectTargets(root *os.Root, occupied map[string]bool) error {
	var err error
	job.Target, err = selectOutput(root, job.Input, job.outputTask(), ".srt", job.OutputPolicy, occupied)
	if job.Mode != "id" {
		return err
	}
	var englishErr error
	job.EnglishTarget, englishErr = selectOutput(root, job.Input, "sub-en", ".srt", job.OutputPolicy, occupied)
	if primary, ok := err.(*outputConflict); ok {
		if english, ok := englishErr.(*outputConflict); ok {
			primary.Paths = []string{english.Path, primary.Path}
			primary.CanOverwrite = primary.CanOverwrite && english.CanOverwrite
		} else if englishErr != nil {
			return englishErr
		}
	}
	if err != nil {
		return err
	}
	return englishErr
}

func (s *subtitleJobs) update(id string, update func(*subtitleJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].ID == id {
			status := s.jobs[i].Status
			englishOutput := s.jobs[i].EnglishOutput
			update(&s.jobs[i])
			if status != s.jobs[i].Status || englishOutput != s.jobs[i].EnglishOutput {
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

func (s *subtitleJobs) cancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, job := range s.jobs {
		if job.ID != r.PathValue("id") {
			continue
		}
		if job.Status != "queued" && job.Status != "cancelled" {
			http.Error(w, "Hanya subtitle yang masih menunggu bisa dibatalkan.", http.StatusConflict)
			return
		}
		if job.Status == "queued" {
			job.Status, job.FinishedAt = "cancelled", time.Now().UnixMilli()
			if s.history != nil {
				if err := s.history.save("subtitle", job.ID, job.Status, job, nil, job.jobTimes); err != nil {
					http.Error(w, "Pembatalan gagal disimpan.", http.StatusServiceUnavailable)
					return
				}
			}
			s.jobs[i] = job
			s.startNext()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
		return
	}
	http.NotFound(w, r)
}

func validSubtitleOptions(language, mode string) bool {
	return (language == "auto" || language == "ja" || language == "en" || language == "id") &&
		(mode == "original" || mode == "en" || (mode == "id" && language == "ja"))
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
	if !validSubtitleOptions(input.Language, input.Mode) {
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
	defer root.Close()
	info, err := root.Stat(input.Path)
	if err != nil {
		http.Error(w, "File tidak tersedia.", 404)
		return
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		http.Error(w, "Pilih file audio/video yang tidak kosong.", 400)
		return
	}
	job := subtitleJob{ID: rand.Text(), OutputPolicy: input.OutputPolicy, Input: input.Path, Language: input.Language, Mode: input.Mode, Status: "queued", Size: info.Size()}
	s.mu.Lock()
	err = job.selectTargets(root, s.occupiedOutputs())
	if err != nil {
		s.mu.Unlock()
		outputError(w, err)
		return
	}
	if s.history != nil {
		if err := s.history.save("subtitle", job.ID, job.Status, job, nil, job.jobTimes); err != nil {
			s.mu.Unlock()
			http.Error(w, "Riwayat subtitle tidak bisa disimpan.", 503)
			return
		}
	}
	s.jobs = append([]subtitleJob{job}, s.jobs...)
	s.startNext()
	s.mu.Unlock()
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
func (s *subtitleJobs) run(job subtitleJob) {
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
		s.startNext()
	}()
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		failure = fmt.Errorf("Downloads tidak tersedia.")
		return
	}
	defer root.Close()
	file, err := root.OpenFile(job.Input, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		failure = fmt.Errorf("File sumber tidak tersedia.")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		failure = fmt.Errorf("File sumber harus berupa audio/video yang tidak kosong.")
		return
	}
	s.update(job.ID, func(j *subtitleJob) { j.Size = info.Size() })
	endpoint, field := s.asr+"/asr", "audio_file"
	if job.Mode == "id" {
		endpoint, field = s.bridge+"/jp-to-id?include_english=true", "file"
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
	readLimit := 5 << 20
	if job.Mode == "id" {
		readLimit = 16 << 20
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(readLimit)+1))
	if err != nil || len(data) > readLimit {
		failure = fmt.Errorf("Hasil subtitle tidak bisa dibaca atau terlalu besar.")
		return
	}
	var english []byte
	if job.Mode == "id" {
		var pair struct {
			English    string `json:"en"`
			Indonesian string `json:"id"`
		}
		if !utf8.Valid(data) || json.Unmarshal(data, &pair) != nil {
			failure = fmt.Errorf("Hasil JP → ID tidak berisi pasangan SRT Inggris dan Indonesia.")
			return
		}
		english, failure = validateSubtitle([]byte(pair.English))
		if failure != nil {
			return
		}
		data = []byte(pair.Indonesian)
	}
	data, failure = validateSubtitle(data)
	if failure != nil {
		return
	}
	if english != nil {
		if failure = checkSubtitleOutput(root, job.Target, job.OutputPolicy); failure != nil {
			return
		}
		if failure = s.saveSubtitle(root, job, true, english); failure != nil {
			return
		}
	}
	if failure = s.saveSubtitle(root, job, false, data); failure != nil {
		return
	}
	s.update(job.ID, func(j *subtitleJob) {
		j.Status = "done"
		j.FinishedAt = time.Now().UnixMilli()
	})
}

func validateSubtitle(data []byte) ([]byte, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("Tidak ada ucapan terdeteksi.")
	}
	if len(data) > 5<<20 || !utf8.Valid(data) || !subtitleCue.Match(data) {
		return nil, fmt.Errorf("Hasil bukan SRT valid atau melebihi 5 MiB.")
	}
	return data, nil
}

func checkSubtitleOutput(root *os.Root, output, policy string) error {
	if output == "" || (policy != "overwrite" && policy != "ask") {
		return nil
	}
	info, err := root.Lstat(output)
	if os.IsNotExist(err) || (err == nil && policy == "overwrite" && info.Mode().IsRegular()) {
		return nil
	}
	return fmt.Errorf("File hasil berubah saat menunggu. Periksa nama atau izin folder.")
}

func (s *subtitleJobs) saveSubtitle(root *os.Root, job subtitleJob, english bool, data []byte) error {
	output, task, policy := job.Target, job.outputTask(), job.OutputPolicy
	if english {
		output, task = job.EnglishTarget, "sub-en"
		if output == "" {
			// Jobs queued before dual output was added have no overwrite consent for English.
			policy = "new"
		}
	}
	retarget := func() (string, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		target, err := selectOutput(root, job.Input, task, ".srt", policy, s.occupiedOutputs())
		if err == nil {
			for i := range s.jobs {
				if s.jobs[i].ID == job.ID {
					if english {
						s.jobs[i].EnglishTarget = target
					} else {
						s.jobs[i].Target = target
					}
					break
				}
			}
		}
		return target, err
	}
	var err error
	if output == "" {
		output, err = retarget()
	}
	if err == nil {
		if err := checkSubtitleOutput(root, output, policy); err != nil {
			return err
		}
	}
	for err == nil {
		err = saveOutput(root, path.Dir(job.Input), path.Base(output), bytes.NewReader(data), policy == "overwrite")
		if !os.IsExist(err) || policy == "ask" {
			break
		}
		output, err = retarget()
	}
	if err != nil {
		return fmt.Errorf("Gagal menyimpan %s.srt. Periksa nama file, izin folder, atau ruang disk.", task)
	}
	s.update(job.ID, func(j *subtitleJob) {
		if english {
			j.EnglishOutput, j.EnglishOutputSize = output, len(data)
		} else {
			j.Output, j.OutputSize = output, len(data)
		}
	})
	return nil
}
