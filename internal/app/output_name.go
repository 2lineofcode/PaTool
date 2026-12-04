package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
)

type outputConflict struct {
	Code         string   `json:"code"`
	Path         string   `json:"path"`
	CanOverwrite bool     `json:"canOverwrite"`
	Paths        []string `json:"paths,omitempty"`
}

func (e *outputConflict) Error() string { return "Nama file hasil sudah digunakan." }

func selectOutput(root *os.Root, source, task, extension, policy string, occupied map[string]bool) (string, error) {
	if policy != "" && policy != "ask" && policy != "new" && policy != "overwrite" {
		return "", fmt.Errorf("Pilihan file hasil tidak valid.")
	}
	if policy == "" || policy == "new" {
		return availableOutput(root, source, task, extension, occupied)
	}
	name := path.Join(path.Dir(source), strings.TrimSuffix(path.Base(source), path.Ext(source))+"-"+task+extension)
	info, err := root.Lstat(name)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	canOverwrite := !occupied[name] && (os.IsNotExist(err) || info.Mode().IsRegular())
	if occupied[name] || err == nil {
		if policy == "ask" || !canOverwrite {
			return "", &outputConflict{Code: "output_exists", Path: name, CanOverwrite: canOverwrite}
		}
	}
	return name, nil
}

func outputError(w http.ResponseWriter, err error) {
	var conflict *outputConflict
	if errors.As(err, &conflict) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(conflict)
		return
	}
	http.Error(w, "Nama file hasil tidak bisa dibuat.", http.StatusBadRequest)
}

func availableOutput(root *os.Root, source, task, extension string, occupied map[string]bool) (string, error) {
	stem := strings.TrimSuffix(path.Base(source), path.Ext(source)) + "-" + task
	for number := 1; ; number++ {
		name := stem
		if number > 1 {
			name += fmt.Sprintf("-%d", number)
		}
		candidate := path.Join(path.Dir(source), name+extension)
		if occupied[candidate] {
			continue
		}
		_, err := root.Lstat(candidate)
		if os.IsNotExist(err) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
}
