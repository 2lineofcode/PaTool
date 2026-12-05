package app

import (
	"context"
	"net/http"
	"os/exec"
	"time"
)

func gpuSnapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "nvidia-smi").Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			http.Error(w, "nvidia-smi tidak merespons dalam 5 detik.", http.StatusGatewayTimeout)
			return
		}
		http.Error(w, "nvidia-smi gagal dijalankan.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(output)
}
