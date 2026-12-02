package app

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"time"

	"golang.org/x/sys/unix"
)

func saveUpload(root *os.Root, folder, name string, source io.Reader) error {
	return saveOutput(root, folder, name, source, false)
}

func saveOutput(root *os.Root, folder, name string, source io.Reader, overwrite bool) error {
	if !validFilePath(folder) || !mutablePath(name) || path.Base(name) != name {
		return fmt.Errorf("invalid filename")
	}
	parent, err := root.Open(folder)
	if err != nil {
		return err
	}
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a folder")
	}
	temporary := ".patool-upload-" + rand.Text()
	target := path.Join(folder, temporary)
	file, err := root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { file.Close(); root.Remove(target) }()
	if _, err := io.Copy(file, source); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Chmod(0644); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	flags := uint(unix.RENAME_NOREPLACE)
	if overwrite {
		flags = 0
	}
	return unix.Renameat2(int(parent.Fd()), temporary, int(parent.Fd()), name, flags)
}

func uploadHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		folder := r.URL.Query().Get("path")
		if folder == "" {
			folder = "."
		}
		if !validFilePath(folder) {
			http.Error(w, "Invalid folder", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads unavailable", 503)
			return
		}
		defer root.Close()
		// Stream large videos directly to disk; do not buffer multipart files in RAM.
		r.Body = http.MaxBytesReader(w, r.Body, 100<<30)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		reader, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "Multipart upload required", 400)
			return
		}
		result := actionResult{Completed: []string{}, Failed: map[string]string{}}
		for count := 0; ; count++ {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				http.Error(w, "Upload tidak lengkap atau melebihi 100 GiB", 400)
				return
			}
			if count >= 100 {
				part.Close()
				http.Error(w, "Maximum 100 files", 400)
				return
			}
			_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
			name := params["filename"]
			if err != nil || part.FormName() != "files" || !mutablePath(name) || path.Base(name) != name {
				http.Error(w, "Nama file tidak valid", 400)
				return
			}
			err = saveUpload(root, folder, name, part)
			if err != nil {
				message := "Upload gagal. Periksa izin, ruang disk, atau koneksi."
				if os.IsExist(err) {
					message = "Nama tersebut sudah digunakan. File lama tidak ditimpa."
				}
				result.Failed[name] = message
			} else {
				result.Completed = append(result.Completed, path.Join(folder, name))
			}
			if err := part.Close(); err != nil {
				http.Error(w, "Upload tidak lengkap", 400)
				return
			}
		}
		if len(result.Completed) == 0 && len(result.Failed) == 0 {
			http.Error(w, "No files uploaded", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}
