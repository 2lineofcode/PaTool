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
	"strconv"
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

func wrapVideo(root *os.Root, name string) (string, error) {
	parent, err := root.OpenRoot(path.Dir(name))
	if err != nil {
		return "", err
	}
	defer parent.Close()
	dir, err := parent.Open(".")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	base := path.Base(name)
	folder := strings.TrimSuffix(base, path.Ext(base))
	if err := parent.Mkdir(folder, 0755); err != nil {
		return "", err
	}
	if err := renameFile(parent, base, path.Join(folder, base)); err != nil {
		// Roll back only an empty directory if the move failed.
		_ = unix.Unlinkat(int(dir.Fd()), folder, unix.AT_REMOVEDIR)
		return "", err
	}
	return path.Join(path.Dir(name), folder), nil
}

func remuxPreview(ctx context.Context, root *os.Root, name string) (string, error) {
	ext := path.Ext(name)
	format := strings.ToLower(ext)
	if !videoExtensions[format] {
		return "", fmt.Errorf("video required")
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
		return "", fmt.Errorf("regular video required")
	}
	args := []string{"-v", "error", "-nostdin", "-y", "-protocol_whitelist", "file"}
	if format == ".mp4" || format == ".m4v" || format == ".mov" {
		args = append(args, "-f", "mov", "-enable_drefs", "0")
	} else {
		args = append(args, "-format_whitelist", "matroska,webm,avi,mpegts,mpeg,ogg")
	}
	args = append(args, "-i", "/proc/self/fd/3", "-map", "0:V:0", "-map", "0:a?", "-c", "copy")
	if format == ".mp4" {
		args = append(args, "-map", "0:s?")
	} else {
		metadata, err := probeMediaFile(ctx, input)
		if err != nil || metadata.Video == nil {
			return "", fmt.Errorf("video tidak valid")
		}
		video := metadata.Video
		browserH264 := video.Codec == "h264" && (video.PixelFormat == "yuv420p" || video.PixelFormat == "yuvj420p")
		browserAV1OrVP9 := (video.Codec == "av1" || video.Codec == "vp9") && (video.PixelFormat == "yuv420p" || video.PixelFormat == "yuv420p10le")
		if !browserH264 && !browserAV1OrVP9 {
			args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20",
				"-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2,format=yuv420p")
		}
		for index, track := range metadata.Audio {
			if track.Codec != "aac" {
				args = append(args, "-c:a:"+strconv.Itoa(index), "aac")
			}
		}
		for index, track := range metadata.Subtitles {
			switch track.Codec {
			case "subrip", "ass", "ssa", "webvtt", "mov_text", "text":
				args = append(args, "-map", "0:s:"+strconv.Itoa(index))
			}
		}
		args = append(args, "-c:s", "mov_text")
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
	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "-movflags", "+faststart", "-f", "mp4", "/proc/self/fd/4")...)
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

func fileActionHandler(directory string, histories ...*jobHistory) http.HandlerFunc {
	var history *jobHistory
	if len(histories) > 0 {
		history = histories[0]
	}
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
			Overwrite   bool     `json:"overwrite"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || len(request.Paths) == 0 || len(request.Paths) > 100 {
			http.Error(w, "Invalid action", 400)
			return
		}
		switch request.Action {
		case "rename", "delete", "mkdir", "move", "remux", "embed-subtitle", "wrap-video":
		default:
			http.Error(w, "Invalid action", 400)
			return
		}
		if request.Action == "embed-subtitle" {
			ext := strings.ToLower(path.Ext(request.Paths[0]))
			const selectionError = "Pilih satu video MP4 atau MKV dan minimal satu file SRT."
			if len(request.Paths) < 2 || (ext != ".mp4" && ext != ".mkv") {
				http.Error(w, selectionError, 400)
				return
			}
			for _, subtitle := range request.Paths[1:] {
				if !strings.EqualFold(path.Ext(subtitle), ".srt") {
					http.Error(w, selectionError, 400)
					return
				}
			}
			if !request.Overwrite && (!mutablePath(request.Name) || path.Base(request.Name) != request.Name || !strings.EqualFold(path.Ext(request.Name), ext)) {
				http.Error(w, "Masukkan nama file hasil dengan ekstensi video sumber.", 400)
				return
			}
		}
		if request.Action == "remux" && len(request.Paths) != 1 {
			http.Error(w, "Pilih satu video.", 400)
			return
		}
		if request.Action == "wrap-video" {
			ext := strings.ToLower(path.Ext(request.Paths[0]))
			if len(request.Paths) != 1 || (ext != ".mp4" && ext != ".mkv") {
				http.Error(w, "Pilih satu video MP4 atau MKV.", 400)
				return
			}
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
		if request.Action == "embed-subtitle" {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
			video := request.Paths[0]
			output, err := embedSubtitle(r.Context(), root, video, request.Paths[1:], request.Name, request.Overwrite)
			switch {
			case err == nil:
				history.recordSubtitleMux(r.Context(), root, video, output)
				result.Completed = append(result.Completed, output)
			case os.IsExist(err):
				result.Failed[video] = "Nama tersebut sudah digunakan."
			case err == errSubtitleSourceChanged:
				result.Failed[video] = "Video sedang diproses atau sudah berubah. Refresh folder lalu coba lagi."
			default:
				result.Failed[video] = "Gagal menanam subtitle. Periksa video, file SRT, dan ruang disk."
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
			return
		}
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
				case "wrap-video":
					if !info.Mode().IsRegular() {
						err = fs.ErrInvalid
						break
					}
					completed, err = wrapVideo(root, name)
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
					err = moveToTrash(root, name, time.Now())
				}
			}
			if err != nil {
				message := "Operasi gagal. Periksa izin atau refresh folder."
				if request.Action == "remux" {
					message = "Salinan preview gagal dibuat. Periksa file video dan ruang disk."
				}
				if request.Action == "delete" {
					message = "Item gagal dipindahkan ke Trash. Periksa izin atau refresh folder."
				}
				if os.IsExist(err) {
					message = "Nama tersebut sudah digunakan."
					if request.Action == "wrap-video" {
						message = "Nama folder tujuan sudah digunakan."
					}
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
