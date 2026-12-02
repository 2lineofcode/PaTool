package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type fileEntry struct {
	Name      string    `json:"name"`
	Directory bool      `json:"directory"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified"`
}

func validFilePath(path string) bool {
	if !fs.ValidPath(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part != "." && strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

type searchEntry struct {
	fileEntry
	Path string `json:"path"`
}

func searchFiles(ctx context.Context, root *os.Root, folder, query string) ([]searchEntry, error) {
	result := []searchEntry{}
	visited := 0
	err := fs.WalkDir(root.FS(), folder, func(name string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		visited++
		if visited > 100000 {
			return fmt.Errorf("Folder terlalu besar. Cari dari subfolder yang lebih spesifik.")
		}
		if name == folder {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.Contains(strings.ToLower(entry.Name()), query) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		if len(result) >= 1000 {
			return fmt.Errorf("Hasil lebih dari 1000 item. Persempit pencarian.")
		}
		result = append(result, searchEntry{fileEntry{entry.Name(), info.IsDir(), info.Size(), info.ModTime()}, name})
		return nil
	})
	return result, err
}

func filesHandler(directory string, mode string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		if path == "" {
			path = "."
		}
		if !validFilePath(path) {
			http.Error(w, "Invalid path", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads unavailable", 503)
			return
		}
		defer root.Close()
		file, err := root.Open(path)
		if err != nil {
			http.Error(w, "File or folder unavailable", 404)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.Error(w, "File unavailable", 404)
			return
		}
		if mode != "list" {
			if !info.Mode().IsRegular() {
				http.Error(w, "Not a regular file", 400)
				return
			}
			disposition := "attachment"
			if mode == "stream" {
				types := map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".ogv": "video/ogg"}
				contentType, ok := types[strings.ToLower(filepath.Ext(info.Name()))]
				if !ok {
					http.Error(w, "Unsupported video format", 415)
					return
				}
				disposition = "inline"
				w.Header().Set("Content-Type", contentType)
			}
			w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": info.Name()}))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			// Large video downloads may take longer than the API write timeout.
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
			http.ServeContent(w, r, info.Name(), info.ModTime(), file)
			return
		}
		if !info.IsDir() {
			http.Error(w, "Not a folder", 400)
			return
		}
		if query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search"))); query != "" {
			if len(query) > 256 {
				http.Error(w, "Pencarian terlalu panjang", 400)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			result, err := searchFiles(ctx, root, path, query)
			if err != nil {
				message := "Pencarian tidak selesai. Coba folder yang lebih spesifik."
				if strings.HasPrefix(err.Error(), "Hasil lebih") || strings.HasPrefix(err.Error(), "Folder terlalu") {
					message = err.Error()
				}
				http.Error(w, message, 422)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(result)
			return
		}
		entries, err := file.ReadDir(-1)
		if err != nil {
			http.Error(w, "Cannot read folder", 403)
			return
		}
		result := []fileEntry{}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				continue
			}
			result = append(result, fileEntry{entry.Name(), info.IsDir(), info.Size(), info.ModTime()})
		}
		sort.Slice(result, func(i, j int) bool {
			if result[i].Directory != result[j].Directory {
				return result[i].Directory
			}
			return result[i].Name < result[j].Name
		})
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(result)
	}
}
