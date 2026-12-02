package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

const presetPrefix = "patool-compress-v1:"

type ffmatePreset struct {
	ID          string   `json:"uuid"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Labels      []string `json:"labels"`
}
type compressionPreset struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Options compressionOptions `json:"options"`
}

func (p ffmatePreset) preset() (compressionPreset, bool) {
	var options compressionOptions
	if !slices.Contains(p.Labels, compressionLabel) || !strings.HasPrefix(p.Description, presetPrefix) {
		return compressionPreset{}, false
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(p.Description, presetPrefix)), &options); err != nil {
		return compressionPreset{}, false
	}
	options, err := normalizeCompression(options)
	return compressionPreset{p.ID, p.Name, options}, err == nil
}
func handleCompressionPresets(w http.ResponseWriter, r *http.Request, call func(string, string, any, any) error) {
	reply := func(status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(value)
	}
	if r.Method == "GET" {
		var presets []ffmatePreset
		if err := call("GET", "/api/v1/presets?perPage=100", nil, &presets); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		result := []compressionPreset{}
		for _, p := range presets {
			if preset, ok := p.preset(); ok {
				result = append(result, preset)
			}
		}
		reply(200, result)
		return
	}
	if id := r.PathValue("preset"); id != "" {
		if !taskID.MatchString(id) {
			http.Error(w, "Preset tidak valid.", 400)
			return
		}
		var p ffmatePreset
		if err := call("GET", "/api/v1/presets/"+id, nil, &p); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		if _, ok := p.preset(); !ok {
			http.Error(w, "Bukan preset Patool.", 403)
			return
		}
		if err := call("DELETE", "/api/v1/presets/"+id, nil, nil); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		reply(200, map[string]bool{"ok": true})
		return
	}
	var input struct {
		Name    string             `json:"name"`
		Options compressionOptions `json:"options"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		http.Error(w, "Preset tidak valid.", 400)
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 100 || strings.ContainsFunc(input.Name, unicode.IsControl) {
		http.Error(w, "Nama preset wajib diisi, maksimal 100 byte.", 400)
		return
	}
	options, err := normalizeCompression(input.Options)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	command, _ := compressionCommand(options)
	description, _ := json.Marshal(options)
	payload := map[string]any{"name": input.Name, "description": presetPrefix + string(description), "command": command, "labels": []string{compressionLabel}}
	var p ffmatePreset
	if err := call("POST", "/api/v1/presets", payload, &p); err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	preset, ok := p.preset()
	if !ok {
		http.Error(w, "Respons preset tidak valid.", 502)
		return
	}
	reply(201, preset)
}
