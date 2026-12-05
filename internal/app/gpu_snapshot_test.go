package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGPUSnapshotRunsOneCommandPerRequest(t *testing.T) {
	directory := t.TempDir()
	command := filepath.Join(directory, "nvidia-smi")
	count := filepath.Join(directory, "count")
	t.Setenv("PATH", directory)
	t.Setenv("NVIDIA_SMI_TEST_COUNT", count)
	script := "#!/bin/sh\n[ \"$#\" = 0 ] || exit 2\nprintf x >> \"$NVIDIA_SMI_TEST_COUNT\"\nprintf 'NVIDIA-SMI test output\\n'\n"
	if err := os.WriteFile(command, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w := httptest.NewRecorder()
		gpuSnapshot(w, httptest.NewRequest(http.MethodGet, "/api/gpu/snapshot?args=ignored", nil))
		if w.Code != http.StatusOK || w.Body.String() != "NVIDIA-SMI test output\n" || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatal(w.Code, w.Body.String(), w.Header())
		}
	}
	if data, err := os.ReadFile(count); err != nil || string(data) != "xx" {
		t.Fatal(string(data), err)
	}
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	gpuSnapshot(w, httptest.NewRequest(http.MethodGet, "/api/gpu/snapshot", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code, w.Body.String())
	}
}
