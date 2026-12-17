package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const trashDirectory = ".patool-trash"
const trashRetention = 72 * time.Hour

var trashID = regexp.MustCompile("^[A-Z2-7]{26,64}$")

type trashEntry struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Directory bool      `json:"directory"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func ensureTrashDirectory(root *os.Root, create bool) error {
	if create {
		if err := root.Mkdir(trashDirectory, 0700); err != nil && !os.IsExist(err) {
			return err
		}
	}
	info, err := root.Lstat(trashDirectory)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("invalid trash directory")
	}
	return nil
}

func trashParent(root *os.Root, name string, create bool) error {
	parent := path.Dir(name)
	if parent == "." {
		return nil
	}
	parts := strings.Split(parent, "/")
	for i := range parts {
		directory := strings.Join(parts[:i+1], "/")
		info, err := root.Lstat(directory)
		if create && os.IsNotExist(err) {
			if err := root.Mkdir(directory, 0755); err != nil && !os.IsExist(err) {
				return err
			}
			info, err = root.Lstat(directory)
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("invalid parent directory")
		}
	}
	return nil
}

func moveToTrash(root *os.Root, name string, now time.Time) error {
	if !mutablePath(name) {
		return fs.ErrInvalid
	}
	if err := trashParent(root, name, false); err != nil {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported trash item")
	}
	if err := ensureTrashDirectory(root, true); err != nil {
		return err
	}
	id := rand.Text()
	entry := path.Join(trashDirectory, id)
	if err := root.Mkdir(entry, 0700); err != nil {
		return err
	}
	metadata, err := json.Marshal(trashEntry{ID: id, Path: name, Directory: info.IsDir(), ExpiresAt: now.UTC().Add(trashRetention)})
	if err == nil {
		err = root.WriteFile(path.Join(entry, "info.json"), metadata, 0600)
	}
	if err == nil {
		err = renameFile(root, name, path.Join(entry, "item"))
	}
	if err != nil {
		_ = root.RemoveAll(entry)
	}
	return err
}

func readTrashEntry(root *os.Root, id string) (trashEntry, error) {
	var entry trashEntry
	if !trashID.MatchString(id) {
		return entry, fs.ErrNotExist
	}
	base := path.Join(trashDirectory, id)
	info, err := root.Lstat(base)
	if err != nil || !info.IsDir() {
		return entry, fs.ErrNotExist
	}
	file, err := root.OpenFile(path.Join(base, "info.json"), unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return entry, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return entry, fmt.Errorf("invalid trash metadata")
	}
	if err := json.NewDecoder(io.LimitReader(file, 64<<10)).Decode(&entry); err != nil {
		return entry, err
	}
	if id != entry.ID || !mutablePath(entry.Path) || entry.ExpiresAt.IsZero() {
		return entry, fmt.Errorf("invalid trash metadata")
	}
	return entry, nil
}

func trashEntries(root *os.Root) ([]fs.DirEntry, error) {
	if err := ensureTrashDirectory(root, false); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return fs.ReadDir(root.FS(), trashDirectory)
}

func visibleTrashEntries(root *os.Root, now time.Time) ([]trashEntry, error) {
	directories, err := trashEntries(root)
	if err != nil {
		return nil, err
	}
	items := []trashEntry{}
	for _, directory := range directories {
		entry, err := readTrashEntry(root, directory.Name())
		if err != nil || !now.Before(entry.ExpiresAt) {
			continue
		}
		item, err := root.Lstat(path.Join(trashDirectory, entry.ID, "item"))
		if err == nil && (item.IsDir() || item.Mode().IsRegular()) {
			items = append(items, entry)
		}
	}
	return items, nil
}

func listTrashHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", 503)
			return
		}
		defer root.Close()
		items, err := visibleTrashEntries(root, time.Now())
		if err != nil {
			http.Error(w, "Trash tidak tersedia.", 503)
			return
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].ExpiresAt.After(items[j].ExpiresAt) })
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(items)
	}
}

func restoreTrashHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "JSON required", 415)
			return
		}
		var request struct {
			Name string `json:"name"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || (request.Name != "" && (!mutablePath(request.Name) || path.Base(request.Name) != request.Name)) {
			http.Error(w, "Nama file atau folder tidak valid.", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", 503)
			return
		}
		defer root.Close()
		if err := ensureTrashDirectory(root, false); err != nil {
			http.Error(w, "Item Trash sudah tidak tersedia.", 404)
			return
		}
		entry, err := readTrashEntry(root, r.PathValue("id"))
		if err != nil {
			http.Error(w, "Item Trash sudah tidak tersedia atau kedaluwarsa.", 404)
			return
		}
		status, problem := restoreTrashItem(root, entry, request.Name)
		if problem != "" {
			http.Error(w, problem, status)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func restoreTrashItem(root *os.Root, entry trashEntry, newName string) (int, string) {
	if !time.Now().Before(entry.ExpiresAt) {
		return 404, "Item Trash sudah kedaluwarsa."
	}
	destination := entry.Path
	if newName != "" {
		destination = path.Join(path.Dir(destination), newName)
	}
	base := path.Join(trashDirectory, entry.ID)
	item := path.Join(base, "item")
	info, err := root.Lstat(item)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return 404, "Item Trash sudah tidak tersedia."
	}
	if err := trashParent(root, destination, true); err != nil {
		return 422, "Folder asal tidak bisa dipulihkan."
	}
	if !time.Now().Before(entry.ExpiresAt) {
		return 404, "Item Trash sudah kedaluwarsa."
	}
	if err := renameFile(root, item, destination); err != nil {
		switch {
		case os.IsExist(err):
			return 409, "Nama sudah dipakai di folder asal. Pilih nama lain."
		case os.IsNotExist(err):
			return 404, "Item Trash sudah tidak tersedia."
		default:
			return 422, "Item gagal dipulihkan."
		}
	}
	_ = root.RemoveAll(base)
	return http.StatusNoContent, ""
}

func restoreAllTrashHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", 503)
			return
		}
		defer root.Close()
		directories, err := trashEntries(root)
		if err != nil {
			http.Error(w, "Trash tidak tersedia.", 503)
			return
		}
		now := time.Now()
		var entries []trashEntry
		for _, directory := range directories {
			entry, err := readTrashEntry(root, directory.Name())
			if err == nil && now.Before(entry.ExpiresAt) {
				entries = append(entries, entry)
			}
		}
		// Restore parent folders before files that may recreate those folders.
		sort.SliceStable(entries, func(i, j int) bool {
			left, right := strings.Count(entries[i].Path, "/"), strings.Count(entries[j].Path, "/")
			if left != right {
				return left < right
			}
			return entries[i].ExpiresAt.After(entries[j].ExpiresAt)
		})
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		result := actionResult{Completed: []string{}, Failed: map[string]string{}}
		for _, entry := range entries {
			if r.Context().Err() != nil {
				return
			}
			if _, problem := restoreTrashItem(root, entry, ""); problem != "" {
				result.Failed[entry.ID] = problem
			} else {
				result.Completed = append(result.Completed, entry.ID)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

func emptyTrashHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := purgeTrash(directory, time.Now(), true); err != nil {
			log.Printf("empty trash: %v", err)
			http.Error(w, "Trash gagal dikosongkan sepenuhnya. Coba lagi.", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func purgeTrash(directory string, now time.Time, all bool) error {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	directories, err := trashEntries(root)
	if err != nil {
		return err
	}
	var failures error
	for _, directory := range directories {
		id := directory.Name()
		if !directory.IsDir() || !trashID.MatchString(id) {
			continue
		}
		base := path.Join(trashDirectory, id)
		expired := path.Join(base, "expired")
		if _, err := root.Lstat(expired); os.IsNotExist(err) {
			entry, err := readTrashEntry(root, id)
			if err != nil || (!all && now.Before(entry.ExpiresAt)) {
				continue
			}
			// Claim the payload atomically so a restore can never move a partially purged folder.
			if err := renameFile(root, path.Join(base, "item"), expired); err != nil {
				if !os.IsNotExist(err) && !os.IsExist(err) {
					failures = errors.Join(failures, err)
				}
				continue
			}
		} else if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if err := root.RemoveAll(expired); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		failures = errors.Join(failures, root.RemoveAll(base))
	}
	return failures
}

func runTrashCleanup(ctx context.Context, directory string) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := purgeTrash(directory, time.Now(), false); err != nil && !os.IsNotExist(err) {
			log.Printf("trash cleanup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
