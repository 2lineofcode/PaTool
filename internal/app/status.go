package app

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type service struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Category     string `json:"category"`
	Port         int    `json:"port"`
	Path         string `json:"path"`
	Internal     bool   `json:"internal"`
	Online       bool   `json:"online"`
	Latency      int64  `json:"latencyMs"`
	Version      string `json:"version,omitempty"`
	QueueEnabled bool   `json:"queueEnabled,omitempty"`
	target       string
	versionURL   string
}

var services = []service{
	{ID: "kiyo", Name: "Kiyo / LTX", Description: "Kukkiri video worker.", Category: "Video", target: "http://kiyo-worker:9010/health", versionURL: "http://kiyo-worker:9010/health"},
	{ID: "restore", Name: "Restorasi wajah", Description: "Worker restorasi wajah opsional.", Category: "Video", target: "http://restore-worker:9010/health", versionURL: "http://restore-worker:9010/health"},
	{ID: "ffmate", Name: "FFmate", Description: "Compress video dengan NVIDIA NVENC.", Category: "Video", target: "http://ffmate:3000/health", versionURL: "http://ffmate:3000/swagger/doc.json"},
	{ID: "browser", Name: "Chromium", Description: "Browser remote dengan extension.", Category: "Download", target: "http://browser:5800/", versionURL: "http://browser:5800/patool-version.json"},
	{ID: "whisper", Name: "Whisper ASR", Description: "Ubah audio dan video menjadi teks atau subtitle.", Category: "Audio", Port: 9000, Path: "/docs", target: "http://whisper:9000/docs", versionURL: "http://whisper:9000/openapi.json"},
	{ID: "subtitles", Name: "JP → ID", Description: "Audio Jepang menjadi subtitle bahasa Indonesia.", Category: "Subtitle", Port: 9001, Path: "/docs", target: "http://subtitles:9001/docs"},
	{ID: "translate", Name: "Translate", Description: "Penerjemah lokal Inggris → Indonesia.", Category: "Internal", Internal: true, target: "http://translate:5000/health"},
}

var client = &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}

func probe(ctx context.Context, url string) (bool, int64) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, 0
	}
	res, err := client.Do(req)
	if err != nil {
		return false, time.Since(start).Milliseconds()
	}
	defer res.Body.Close()
	return res.StatusCode >= 200 && res.StatusCode < 400 || res.StatusCode == 401 || res.StatusCode == 403, time.Since(start).Milliseconds()
}

func serviceMetadata(ctx context.Context, url string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", false
	}
	res, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", false
	}
	var metadata struct {
		Version      string `json:"version"`
		QueueEnabled bool   `json:"queueEnabled"`
		Info         struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&metadata); err != nil {
		return "", false
	}
	if metadata.Version != "" {
		return metadata.Version, metadata.QueueEnabled
	}
	return metadata.Info.Version, metadata.QueueEnabled
}

type snapshot struct {
	Services       []service `json:"services"`
	CheckedAt      time.Time `json:"checkedAt"`
	DownloadsBytes *int64    `json:"downloadsBytes"`
}

func downloadsSize(ctx context.Context, directory string) *int64 {
	var total int64
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) && path != directory {
			return nil // A download can be moved or deleted during the walk.
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return nil
	}
	return &total
}

func statusHandler(items []service, directory string) http.HandlerFunc {
	var mu sync.Mutex
	var cached snapshot
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(cached.CheckedAt) > 15*time.Second {
			results := append([]service(nil), items...)
			var wg sync.WaitGroup
			var size *int64
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(r.Context(), client.Timeout)
				defer cancel()
				size = downloadsSize(ctx, directory)
			})
			for i := range results {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					item := &results[i]
					item.Online, item.Latency = probe(r.Context(), item.target)
					if item.Online && item.versionURL != "" {
						item.Version, item.QueueEnabled = serviceMetadata(r.Context(), item.versionURL)
					}
				}(i)
			}
			wg.Wait()
			cached = snapshot{Services: results, CheckedAt: time.Now().UTC(), DownloadsBytes: size}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(cached); err != nil {
			log.Printf("status response: %v", err)
		}
	}
}
