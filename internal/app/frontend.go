package app

import (
	"bytes"
	"context"
	"html"
	"io/fs"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

func detectGPUName() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name", "--format=csv,noheader").Output()
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	return strings.TrimSpace(name)
}

func shortGPUName(name string) string {
	name = strings.TrimPrefix(name, "NVIDIA ")
	name = strings.TrimPrefix(name, "GeForce ")
	name = strings.TrimSuffix(name, " Blackwell")
	if model, super := strings.CutSuffix(name, " SUPER"); super {
		name = model + " Super"
	}
	return name
}

func frontendHandler(dist fs.FS, gpuName string) http.Handler {
	files := http.FileServer(http.FS(dist))
	const defaultTitle = "<title>Patool</title>"
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil || !bytes.Contains(index, []byte(defaultTitle)) {
		return files
	}
	name := shortGPUName(gpuName)
	if name == "" {
		return files
	}
	title := "<title>Patool — " + html.EscapeString(name) + "</title>"
	gpuMeta := `<meta name="patool-gpu" content="` + html.EscapeString(gpuName) + `">`
	index = bytes.Replace(index, []byte(defaultTitle), []byte(title+"\n    "+gpuMeta), 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
			return
		}
		files.ServeHTTP(w, r)
	})
}
