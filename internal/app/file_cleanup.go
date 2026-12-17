package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"
)

type cleanupFile struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	info       fs.FileInfo
	output     string
	outputInfo fs.FileInfo
}

type cleanupPlan struct {
	Files   []cleanupFile `json:"files"`
	Folders int           `json:"folders"`
	Bytes   int64         `json:"bytes"`
	Token   string        `json:"token"`
}

func (h *jobHistory) cleanupProtectedFolders(ctx context.Context) (map[string]bool, error) {
	protected := map[string]bool{}
	protect := func(names ...string) {
		for _, name := range names {
			name = strings.TrimPrefix(name, "/downloads/")
			if mutablePath(name) {
				protected[path.Dir(name)] = true
			}
		}
	}
	rows, err := h.db.QueryContext(ctx, `SELECT data, 0 FROM jobs WHERE lower(status) IN
		('queued','uploading','processing','running','cancelling','pre_processing','post_processing')
		UNION ALL SELECT data, 1 FROM workflows WHERE running=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		var workflow bool
		if err := rows.Scan(&data, &workflow); err != nil {
			return nil, err
		}
		if workflow {
			var record workflowRecord
			if err := json.Unmarshal(data, &record); err != nil {
				return nil, err
			}
			if record.Run != nil {
				for _, node := range record.Run.Definition.Nodes {
					protect(node.Settings.Path)
				}
				for _, step := range record.Run.Steps {
					protect(step.Video, step.Subtitle, step.EnglishSubtitle)
					protect(step.Outputs...)
				}
			}
		} else {
			var job struct{ Input, Output, Path, Target, EnglishTarget string }
			if err := json.Unmarshal(data, &job); err != nil {
				return nil, err
			}
			protect(job.Input, job.Output, job.Path, job.Target, job.EnglishTarget)
		}
	}
	return protected, rows.Err()
}

func planCleanup(ctx context.Context, root *os.Root, history *jobHistory, cache *embeddedSubtitleCache) (cleanupPlan, error) {
	plan := cleanupPlan{Files: []cleanupFile{}}
	protected, err := history.cleanupProtectedFolders(ctx)
	if err != nil {
		return plan, err
	}
	evidence := readFileProgress(ctx, history)
	fingerprint := sha256.New()
	encoder := json.NewEncoder(fingerprint)
	err = fs.WalkDir(root.FS(), ".", func(folder string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() || folder == "." {
			return nil
		}
		if !mutablePath(folder) {
			return fs.SkipDir
		}
		if protected[folder] {
			return nil
		}
		kept := map[string]fs.FileInfo{}
		candidates := map[string]string{}
		if evidence.inspectFolder(ctx, root, folder, cache, func(output string, info fs.FileInfo, predecessors ...string) {
			kept[output] = info
			for _, name := range predecessors {
				candidates[name] = output
			}
		}) != "complete" {
			return ctx.Err()
		}
		children, err := fs.ReadDir(root.FS(), folder)
		if err != nil {
			return err
		}
		before := len(plan.Files)
		for _, child := range children {
			name := path.Join(folder, child.Name())
			if !child.Type().IsRegular() || !mutablePath(name) || !videoExtensions[strings.ToLower(path.Ext(name))] {
				continue
			}
			output := candidates[name]
			retained := kept[name]
			if retained == nil && output == "" {
				continue
			}
			info, err := child.Info()
			if err != nil {
				return err
			}
			if retained != nil && !sameCleanupFile(info, retained) {
				return fmt.Errorf("completed output changed during cleanup scan: %s", name)
			}
			stat := info.Sys().(*syscall.Stat_t)
			if err := encoder.Encode([]any{name, stat.Dev, stat.Ino, stat.Ctim, info.Size(), info.ModTime().UnixNano(), output}); err != nil {
				return err
			}
			if retained == nil {
				plan.Files = append(plan.Files, cleanupFile{
					Path: name, Size: info.Size(), info: info, output: output, outputInfo: kept[output],
				})
				plan.Bytes += info.Size()
			}
		}
		if len(plan.Files) > before {
			plan.Folders++
		}
		return nil
	})
	plan.Token = hex.EncodeToString(fingerprint.Sum(nil))
	return plan, err
}

func sameCleanupFile(current, scanned fs.FileInfo) bool {
	return os.SameFile(current, scanned) && current.Size() == scanned.Size() &&
		current.ModTime().Equal(scanned.ModTime()) &&
		current.Sys().(*syscall.Stat_t).Ctim == scanned.Sys().(*syscall.Stat_t).Ctim
}

func fileCleanupHandler(directory string, history *jobHistory, cache *embeddedSubtitleCache) http.HandlerFunc {
	var apply sync.Mutex
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			apply.Lock()
			defer apply.Unlock()
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Folder Downloads tidak tersedia.", http.StatusServiceUnavailable)
			return
		}
		defer root.Close()
		plan, err := planCleanup(ctx, root, history, cache)
		if err != nil {
			http.Error(w, "Pemindaian Cleanup gagal diselesaikan.", http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(plan)
			return
		}
		if r.URL.Query().Get("token") != plan.Token {
			http.Error(w, "Daftar file berubah. Buka ulang Cleanup untuk meninjau daftar terbaru.", http.StatusConflict)
			return
		}
		protected, err := history.cleanupProtectedFolders(ctx)
		if err != nil {
			http.Error(w, "Status job tidak tersedia.", http.StatusServiceUnavailable)
			return
		}
		result := actionResult{Completed: []string{}, Failed: map[string]string{}}
		now := time.Now()
		for _, file := range plan.Files {
			if protected[path.Dir(file.Path)] {
				result.Failed[file.Path] = "Folder sedang dipakai job aktif."
				continue
			}
			if ctx.Err() != nil {
				result.Failed[file.Path] = "Operasi terhenti."
				continue
			}
			info, err := root.Lstat(file.Path)
			if err != nil || !sameCleanupFile(info, file.info) {
				result.Failed[file.Path] = "File berubah."
				continue
			}
			output, err := root.Lstat(file.output)
			if err != nil || !sameCleanupFile(output, file.outputInfo) {
				result.Failed[file.Path] = "Video Complete berubah atau sudah tidak tersedia."
				continue
			}
			if err := moveToTrash(root, file.Path, now); err != nil {
				result.Failed[file.Path] = "File gagal dipindahkan ke Trash."
				continue
			}
			result.Completed = append(result.Completed, file.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}
