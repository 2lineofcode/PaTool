package app

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
)

var (
	ltxFileStem      = regexp.MustCompile(`(?i)^(.+)-ltx(?:-[0-9]+)?$`)
	compressFileStem = regexp.MustCompile(`(?i)^(.+)-compress-(?:gpu|cpu)-(?:h264|h265|av1)(?:-[0-9]+)?$`)
	subtitleFileStem = regexp.MustCompile(`(?i)^(.+)-sub-(?:original|auto|ja|en|id)(?:-[0-9]+)?$`)
)

type fileProgressEvidence struct {
	subtitled, subtitleOutput, unfinished map[string]bool
	ltx                                   map[string]string
	compressed                            map[string]string
	muxed                                 map[string]subtitleMux
}

type subtitleMux struct {
	source      string
	size, modNS int64
}

func readFileProgress(ctx context.Context, history *jobHistory) fileProgressEvidence {
	e := fileProgressEvidence{
		ltx: map[string]string{}, subtitled: map[string]bool{}, subtitleOutput: map[string]bool{},
		unfinished: map[string]bool{}, compressed: map[string]string{}, muxed: map[string]subtitleMux{},
	}
	if history == nil {
		return e
	}
	rows, err := history.db.QueryContext(ctx, `SELECT engine, status, data FROM jobs
		WHERE engine IN ('kiyo', 'compress', 'subtitle') ORDER BY rowid`)
	if err == nil {
		for rows.Next() {
			var engine, status string
			var data []byte
			var job struct {
				Input, Output, Model, Target, EnglishOutput, EnglishTarget string
				Sample                                                     json.RawMessage
			}
			if rows.Scan(&engine, &status, &data) != nil || json.Unmarshal(data, &job) != nil {
				continue
			}
			done := status == "done" || status == "DONE_SUCCESSFUL"
			for _, name := range []string{job.Output, job.Target, job.EnglishOutput, job.EnglishTarget} {
				unfinished, known := e.unfinished[name]
				if name != "" && (done || !known || unfinished) {
					e.unfinished[name] = !done
				}
			}
			if !done || job.Output == "" || (len(job.Sample) > 0 && string(job.Sample) != "null") {
				continue
			}
			switch engine {
			case "kiyo":
				if job.Model == "kiyo-ltx-v1" {
					e.ltx[job.Output] = job.Input
				}
			case "compress":
				e.compressed[job.Output] = job.Input
			case "subtitle":
				e.subtitled[job.Input] = true
				e.subtitleOutput[job.Output] = true
				e.subtitleOutput[job.EnglishOutput] = job.EnglishOutput != ""
			}
		}
		rows.Close()
	}
	muxes, err := history.db.QueryContext(ctx, "SELECT output, source, size, modified_ns FROM file_subtitle_muxes")
	if err == nil {
		defer muxes.Close()
		for muxes.Next() {
			var output string
			var mux subtitleMux
			if muxes.Scan(&output, &mux.source, &mux.size, &mux.modNS) == nil {
				e.muxed[output] = mux
			}
		}
	}
	return e
}

func (h *jobHistory) recordSubtitleMux(ctx context.Context, root *os.Root, source, output string) {
	if h == nil || source == output {
		return
	}
	info, err := root.Lstat(output)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if _, err := h.db.ExecContext(ctx, `INSERT INTO file_subtitle_muxes(output, source, size, modified_ns) VALUES (?, ?, ?, ?)
		ON CONFLICT(output) DO UPDATE SET source=excluded.source, size=excluded.size, modified_ns=excluded.modified_ns`,
		output, source, info.Size(), info.ModTime().UnixNano()); err != nil {
		log.Printf("record subtitle mux: %v", err)
	}
}

type embeddedSubtitleCache struct {
	mu      sync.Mutex
	slots   chan struct{}
	results map[string]embeddedSubtitleResult
}

type embeddedSubtitleResult struct {
	info fs.FileInfo
	has  bool
}

func (c *embeddedSubtitleCache) hasSubtitle(ctx context.Context, root *os.Root, name string, info fs.FileInfo) bool {
	c.mu.Lock()
	cached, ok := c.results[name]
	c.mu.Unlock()
	if ok && os.SameFile(cached.info, info) && cached.info.Size() == info.Size() && cached.info.ModTime().Equal(info.ModTime()) {
		return cached.has
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return false
	}
	file, err := openSubtitleMuxInput(root, name)
	if err != nil {
		return false
	}
	defer file.Close()
	metadata, err := probeMediaFile(ctx, file)
	if err != nil {
		return false
	}
	has := metadata.Video != nil && len(metadata.Subtitles) > 0
	c.mu.Lock()
	if len(c.results) >= 2048 {
		clear(c.results)
	}
	c.results[name] = embeddedSubtitleResult{info, has}
	c.mu.Unlock()
	return has
}

func (e fileProgressEvidence) folder(ctx context.Context, root *os.Root, folder string, cache *embeddedSubtitleCache) string {
	return e.inspectFolder(ctx, root, folder, cache, nil)
}

func (e fileProgressEvidence) inspectFolder(ctx context.Context, root *os.Root, folder string, cache *embeddedSubtitleCache, retain func(output string, info fs.FileInfo, predecessors ...string)) string {
	entries, err := fs.ReadDir(root.FS(), folder)
	if err != nil {
		return ""
	}
	type videoFile struct {
		name string
		info fs.FileInfo
	}
	var videos []videoFile
	sidecars := map[string]bool{}
	videoStems := map[string]string{}
	progress := ""
	for _, entry := range entries {
		name := path.Join(folder, entry.Name())
		if !entry.Type().IsRegular() || !mutablePath(name) || e.unfinished[name] {
			continue
		}
		ext := strings.ToLower(path.Ext(name))
		if ext != ".srt" && !videoExtensions[ext] {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() == 0 {
			continue
		}
		if ext == ".srt" {
			match := subtitleFileStem.FindStringSubmatch(fileStem(name))
			if match != nil && !e.subtitleOutput[name] {
				sidecars[match[1]] = true
			}
			if match != nil || e.subtitleOutput[name] {
				progress = "partial"
			}
			continue
		}
		videos = append(videos, videoFile{name, info})
		stem := fileStem(name)
		if _, exists := videoStems[stem]; exists {
			videoStems[stem] = ""
		} else {
			videoStems[stem] = name
		}
	}
	hasSidecar := func(stem string) bool {
		video, exists := videoStems[stem]
		return sidecars[stem] && (!exists || video != "")
	}
	complete := false
	for _, video := range videos {
		source := video.name
		if mux, ok := e.muxed[source]; ok && mux.size == video.info.Size() && mux.modNS == video.info.ModTime().UnixNano() {
			source = mux.source
		} else if stem, ok := strings.CutSuffix(fileStem(source), "-sub"); ok && compressFileStem.MatchString(stem) {
			source = stem + path.Ext(source)
		}
		input, compressed := e.compressed[source]
		inputStem := fileStem(input)
		if !compressed {
			if match := compressFileStem.FindStringSubmatch(fileStem(source)); match != nil {
				compressed = true
				inputStem = match[1]
				input = videoStems[inputStem]
			}
		}
		_, ltxOutput := e.ltx[source]
		if compressed || ltxOutput || isLTXStem(fileStem(source)) {
			progress = "partial"
		}
		original, ltx := e.ltx[input]
		subtitled := e.subtitled[source] || e.subtitled[input] || hasSidecar(fileStem(source)) || hasSidecar(inputStem)
		if compressed && (ltx || isLTXStem(inputStem)) && subtitled &&
			cache.hasSubtitle(ctx, root, video.name, video.info) {
			if retain == nil {
				return "complete"
			}
			complete = true
			if !ltx {
				if match := ltxFileStem.FindStringSubmatch(inputStem); match != nil {
					original = videoStems[match[1]]
				}
			}
			retain(video.name, video.info, source, input, original)
		}
	}
	if complete {
		return "complete"
	}
	return progress
}

func fileStem(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}

func isLTXStem(stem string) bool {
	match := ltxFileStem.FindStringSubmatch(stem)
	return match != nil && !strings.HasSuffix(strings.ToLower(match[1]), "-sample")
}
