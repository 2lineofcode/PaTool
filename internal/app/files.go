package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const textPreviewLimit = 256 << 10

func serveTextPreview(w http.ResponseWriter, file io.Reader) {
	data, err := io.ReadAll(io.LimitReader(file, textPreviewLimit+1))
	if err != nil {
		http.Error(w, "Preview unavailable", 500)
		return
	}
	truncated := len(data) > textPreviewLimit
	if truncated {
		// Leave a partially read UTF-8 character out of the preview.
		end := textPreviewLimit
		for end > 0 && !utf8.RuneStart(data[end]) {
			end--
		}
		data = data[:end]
	}
	text := string(data)
	if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && !strings.ContainsRune("\t\n\r\f\x1b", r)
	}) {
		http.Error(w, "No text preview", 415)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(struct {
		Text      string `json:"text"`
		Truncated bool   `json:"truncated"`
	}{text, truncated})
}

type fileEntry struct {
	Name      string    `json:"name"`
	Directory bool      `json:"directory"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified"`
	Progress  string    `json:"progress,omitempty"`
}

func describeFile(info fs.FileInfo) fileEntry {
	return fileEntry{
		Name: info.Name(), Directory: info.IsDir(), Size: info.Size(), Modified: info.ModTime(),
	}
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
		result = append(result, searchEntry{describeFile(info), name})
		return nil
	})
	return result, err
}

func folderSizes(ctx context.Context, root fs.FS, folder string, entries []os.DirEntry) map[string]int64 {
	sizes := make(map[string]int64)
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		total, err := fileTreeSize(ctx, root, filepath.Join(folder, entry.Name()), false)
		if err == nil {
			sizes[entry.Name()] = total
		}
	}
	return sizes
}

// fileTreeSize counts regular file bytes without following symlinks.
func fileTreeSize(ctx context.Context, root fs.FS, start string, includeHidden bool) (int64, error) {
	var total int64
	err := fs.WalkDir(root, start, func(name string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) && name != start {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !includeHidden && name != start && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if os.IsNotExist(err) && name != start {
				return nil
			}
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

func filesHandler(directory string, mode string, histories ...*jobHistory) http.HandlerFunc {
	cache := embeddedSubtitleCache{slots: make(chan struct{}, 2), results: make(map[string]embeddedSubtitleResult)}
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
		if mode == "folder-sizes" {
			if !info.IsDir() {
				http.Error(w, "Not a folder", 400)
				return
			}
			entries, err := file.ReadDir(-1)
			if err != nil {
				http.Error(w, "Cannot read folder", 403)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(folderSizes(ctx, root.FS(), path, entries))
			return
		}
		if mode != "list" {
			if !info.Mode().IsRegular() {
				http.Error(w, "Not a regular file", 400)
				return
			}
			if mode == "text" {
				serveTextPreview(w, file)
				return
			}
			disposition := "attachment"
			if mode == "stream" {
				types := map[string]string{
					".mp4": "video/mp4", ".m4v": "video/mp4", ".mkv": "video/matroska", ".webm": "video/webm", ".mov": "video/quicktime", ".ogv": "video/ogg",
					".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
					".avif": "image/avif", ".svg": "image/svg+xml", ".bmp": "image/bmp", ".tif": "image/tiff", ".tiff": "image/tiff", ".heic": "image/heic",
				}
				contentType, ok := types[strings.ToLower(filepath.Ext(info.Name()))]
				if !ok {
					http.Error(w, "Unsupported preview format", 415)
					return
				}
				if contentType == "image/svg+xml" {
					// The stream URL can also be opened directly as a document.
					w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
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
		var history *jobHistory
		if len(histories) > 0 {
			history = histories[0]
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
			evidence := readFileProgress(ctx, history)
			for i := range result {
				if result[i].Directory {
					result[i].Progress = evidence.folder(ctx, root, result[i].Path, &cache)
				}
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
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		evidence := readFileProgress(ctx, history)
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
			entry := describeFile(info)
			if entry.Directory {
				entry.Progress = evidence.folder(ctx, root, filepath.Join(path, entry.Name), &cache)
			}
			result = append(result, entry)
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
