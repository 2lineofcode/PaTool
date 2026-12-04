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
	"slices"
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
	Complete  bool      `json:"complete,omitempty"`
}

func describeFile(root *os.Root, path string, info fs.FileInfo) fileEntry {
	return fileEntry{
		Name: info.Name(), Directory: info.IsDir(), Size: info.Size(), Modified: info.ModTime(),
		Complete: info.IsDir() && folderComplete(root.FS(), path),
	}
}

func folderComplete(root fs.FS, path string) bool {
	entries, err := fs.ReadDir(root, path)
	if err != nil {
		return false
	}
	mp4s := make(map[string]bool)
	var ltx, compressed, subtitles []string
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if !entry.Type().IsRegular() || strings.HasPrefix(name, ".") {
			continue
		}
		ext := filepath.Ext(name)
		if ext == ".mp4" {
			mp4s[name] = true
			if base, ok := strings.CutSuffix(name, "-ltx.mp4"); ok {
				ltx = append(ltx, base)
			}
		}
		if (ext == ".mp4" || ext == ".mkv") && strings.Contains(name, "-ltx-compress-") {
			compressed = append(compressed, strings.TrimSuffix(name, ext))
		}
		if ext == ".srt" && strings.Contains(name, "-sub-") {
			subtitles = append(subtitles, strings.TrimSuffix(name, ext))
		}
	}
	for _, base := range ltx {
		if base == "" || !mp4s[base+".mp4"] {
			continue
		}
		prefix := base + "-"
		hasCompressed := slices.ContainsFunc(compressed, func(name string) bool {
			tail, ok := strings.CutPrefix(name, prefix+"ltx-compress-")
			return ok && tail != ""
		})
		hasSubtitle := slices.ContainsFunc(subtitles, func(name string) bool {
			marker := strings.LastIndex(name, "-sub-")
			return strings.HasPrefix(name, prefix) && marker >= len(base) && marker+len("-sub-") < len(name)
		})
		if hasCompressed && hasSubtitle {
			return true
		}
	}
	return false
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
		result = append(result, searchEntry{describeFile(root, name, info), name})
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
			result = append(result, describeFile(root, filepath.Join(path, entry.Name()), info))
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
