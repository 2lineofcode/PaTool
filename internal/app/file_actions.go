package app

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func mutablePath(name string) bool { return name != "." && name != "" && validFilePath(name) }

// Rename or move without replacing an existing destination, even during concurrent edits.
func renameFile(root *os.Root, source, destination string) error {
	parent, err := root.OpenFile(path.Dir(source), unix.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer parent.Close()
	target := parent
	if path.Dir(source) != path.Dir(destination) {
		target, err = root.OpenFile(path.Dir(destination), unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		defer target.Close()
	}
	return unix.Renameat2(int(parent.Fd()), path.Base(source), int(target.Fd()), path.Base(destination), unix.RENAME_NOREPLACE)
}

type actionResult struct {
	Completed []string          `json:"completed"`
	Failed    map[string]string `json:"failed"`
}

func remuxPreview(ctx context.Context, root *os.Root, name string) (string, error) {
	ext := path.Ext(name)
	if !strings.EqualFold(ext, ".mp4") {
		return "", fmt.Errorf("MP4 required")
	}
	parent, err := root.OpenRoot(path.Dir(name))
	if err != nil {
		return "", err
	}
	defer parent.Close()
	destination := strings.TrimSuffix(path.Base(name), ext) + "-preview.mp4"
	if _, err := parent.Lstat(destination); err == nil {
		return "", fs.ErrExist
	} else if !os.IsNotExist(err) {
		return "", err
	}
	input, err := parent.OpenFile(path.Base(name), unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer input.Close()
	if info, err := input.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("regular MP4 required")
	}
	temporary := ".patool-preview-" + rand.Text()
	output, err := parent.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return "", err
	}
	defer parent.Remove(temporary)
	defer output.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-nostdin", "-y", "-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0", "-i", "/proc/self/fd/3", "-map", "0:V:0", "-map", "0:a?", "-map", "0:s?", "-c", "copy", "-movflags", "+faststart", "-f", "mp4", "/proc/self/fd/4")
	cmd.ExtraFiles = []*os.File{input, output}
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := renameFile(parent, temporary, destination); err != nil {
		return "", err
	}
	return path.Join(path.Dir(name), destination), nil
}

func fileActionHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "JSON required", 415)
			return
		}
		var request struct {
			Action      string   `json:"action"`
			Paths       []string `json:"paths"`
			Name        string   `json:"name"`
			Destination string   `json:"destination"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || len(request.Paths) == 0 || len(request.Paths) > 100 || (request.Action != "rename" && request.Action != "delete" && request.Action != "mkdir" && request.Action != "move" && request.Action != "remux") {
			http.Error(w, "Invalid action", 400)
			return
		}
		if request.Action == "remux" && len(request.Paths) != 1 {
			http.Error(w, "Select one MP4", 400)
			return
		}
		if request.Action == "move" && !validFilePath(request.Destination) {
			http.Error(w, "Folder tujuan tidak valid.", 400)
			return
		}
		if (request.Action == "rename" || request.Action == "mkdir") && (len(request.Paths) != 1 || !mutablePath(request.Name) || path.Base(request.Name) != request.Name) {
			http.Error(w, "Invalid name", 400)
			return
		}
		for _, name := range request.Paths {
			if !mutablePath(name) && !(request.Action == "mkdir" && name == ".") {
				http.Error(w, "Invalid path", 400)
				return
			}
		}
		for i, a := range request.Paths {
			for j, b := range request.Paths {
				if i != j && (a == b || strings.HasPrefix(a, b+"/")) {
					http.Error(w, "Select a folder or its contents, not both", 400)
					return
				}
			}
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads unavailable", 503)
			return
		}
		defer root.Close()
		result := actionResult{Completed: []string{}, Failed: map[string]string{}}
		for _, name := range request.Paths {
			completed := name
			info, err := root.Lstat(name)
			if err == nil && (!info.IsDir() && !info.Mode().IsRegular()) {
				err = fmt.Errorf("unsupported file")
			}
			if err == nil {
				switch request.Action {
				case "remux":
					_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
					completed, err = remuxPreview(r.Context(), root, name)
				case "mkdir":
					err = root.Mkdir(path.Join(name, request.Name), 0755)
				case "rename":
					err = renameFile(root, name, path.Join(path.Dir(name), request.Name))
				case "move":
					if request.Destination == name || strings.HasPrefix(request.Destination, name+"/") {
						result.Failed[name] = "Folder tidak bisa dipindahkan ke dalam dirinya sendiri."
						continue
					}
					if request.Destination == path.Dir(name) {
						result.Failed[name] = "Item sudah ada di folder tujuan."
						continue
					}
					err = renameFile(root, name, path.Join(request.Destination, path.Base(name)))
				case "delete":
					err = root.RemoveAll(name)
				}
			}
			if err != nil {
				message := "Operasi gagal. Periksa izin atau refresh folder."
				if request.Action == "remux" {
					message = "Salinan preview gagal dibuat. Periksa file MP4 dan ruang disk."
				}
				if os.IsExist(err) {
					message = "Nama tersebut sudah digunakan."
				}
				if request.Action == "move" && os.IsNotExist(err) {
					message = "Item atau folder tujuan sudah tidak tersedia."
				}
				result.Failed[name] = message
			} else {
				if request.Action == "mkdir" {
					completed = path.Join(name, request.Name)
				}
				result.Completed = append(result.Completed, completed)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

func archiveHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		names := r.URL.Query()["path"]
		if len(names) == 0 || len(names) > 100 {
			http.Error(w, "Select 1–100 items", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads unavailable", 503)
			return
		}
		defer root.Close()
		files := []string{}
		seen := map[string]bool{}
		for _, name := range names {
			if !mutablePath(name) {
				http.Error(w, "Invalid path", 400)
				return
			}
			err = fs.WalkDir(root.FS(), name, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if strings.HasPrefix(d.Name(), ".") || d.Type()&os.ModeSymlink != 0 {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				info, err := d.Info()
				if err != nil {
					return err
				}
				if !info.IsDir() && !info.Mode().IsRegular() {
					return nil
				}
				if len(files) >= 10000 {
					return fmt.Errorf("too many files")
				}
				if !seen[p] {
					seen[p] = true
					files = append(files, p)
				}
				return nil
			})
			if err != nil {
				http.Error(w, "Cannot archive selection (maximum 10000 files)", 400)
				return
			}
		}
		// Check readability before sending any archive bytes.
		for _, name := range files {
			f, err := root.Open(name)
			if err != nil {
				http.Error(w, "File unavailable", 403)
				return
			}
			f.Close()
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "Downloads.zip"}))
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		writer := zip.NewWriter(w)
		for _, name := range files {
			file, err := root.Open(name)
			if err != nil {
				log.Printf("archive read: %v", err)
				return
			}
			info, err := file.Stat()
			if err != nil {
				file.Close()
				return
			}
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				file.Close()
				return
			}
			header.Name = name
			if info.IsDir() {
				header.Name += "/"
			}
			header.Method = zip.Store
			entry, err := writer.CreateHeader(header)
			if err == nil && !info.IsDir() {
				_, err = io.Copy(entry, file)
			}
			file.Close()
			if err != nil {
				log.Printf("archive write: %v", err)
				return
			}
		}
		if err := writer.Close(); err != nil {
			log.Printf("archive close: %v", err)
		}
	}
}
