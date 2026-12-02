package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type brokenOutputReader struct{}

func (brokenOutputReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestOutputConflictAndAtomicOverwrite(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name := "movie-sub-en.srt"
	os.WriteFile(filepath.Join(directory, name), []byte("old"), 0600)
	_, err = selectOutput(root, "movie.mp4", "sub-en", ".srt", "ask", nil)
	var conflict *outputConflict
	if !errors.As(err, &conflict) || conflict.Path != name || !conflict.CanOverwrite {
		t.Fatal(err)
	}
	if got, err := selectOutput(root, "movie.mp4", "sub-en", ".srt", "new", nil); err != nil || got != "movie-sub-en-2.srt" {
		t.Fatal(got, err)
	}
	if got, err := selectOutput(root, "movie.mp4", "sub-en", ".srt", "overwrite", nil); err != nil || got != name {
		t.Fatal(got, err)
	}
	_, err = selectOutput(root, "movie.mp4", "sub-en", ".srt", "overwrite", map[string]bool{name: true})
	if !errors.As(err, &conflict) || conflict.CanOverwrite {
		t.Fatal("active output can be overwritten", err)
	}
	if err := saveOutput(root, ".", name, brokenOutputReader{}, true); err == nil {
		t.Fatal("accepted incomplete result")
	}
	data, _ := root.ReadFile(name)
	if string(data) != "old" {
		t.Fatal("failed result destroyed old file")
	}
	if err := saveOutput(root, ".", name, bytes.NewBufferString("new"), true); err != nil {
		t.Fatal(err)
	}
	data, _ = root.ReadFile(name)
	if string(data) != "new" {
		t.Fatal("result not replaced")
	}
	if _, err := selectOutput(root, "movie.mp4", "sub-en", ".srt", "invalid", nil); err == nil {
		t.Fatal("invalid policy accepted")
	}
}

func TestAvailableOutputKeepsFilesAndQueuedNames(t *testing.T) {
	directory := t.TempDir()
	os.Mkdir(filepath.Join(directory, "folder"), 0700)
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, task := range []string{"sub-en", "sub-id", "sample-gpu-av1", "sample-gpu-h265", "sample-gpu-h264", "sample-cpu-h265", "compress-gpu-h265"} {
		extension := ".mp4"
		if task[:3] == "sub" {
			extension = ".srt"
		}
		want := "folder/PPPD-868-" + task + extension
		got, err := availableOutput(root, "folder/PPPD-868.MP4", task, extension, nil)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
		if err := os.WriteFile(filepath.Join(directory, want), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		second := "folder/PPPD-868-" + task + "-2" + extension
		got, err = availableOutput(root, "folder/PPPD-868.MP4", task, extension, map[string]bool{second: true})
		if err != nil || got != "folder/PPPD-868-"+task+"-3"+extension {
			t.Fatal(got, err)
		}
		original, _ := os.ReadFile(filepath.Join(directory, want))
		if string(original) != "keep" {
			t.Fatal("existing file changed")
		}
	}
}

func TestCompressionReportSupportsOldAndReadableNames(t *testing.T) {
	old := "sample-av1-ABCDEFGHIJKLMNOPQRSTUVWXYZ.mp4"
	if got := compressionReportFile("folder/" + old); got != old+".log" {
		t.Fatal(got)
	}
	output := "folder/日本 %: movie-sample-gpu-h265-2.mp4"
	want := fmt.Sprintf("%x.log", sha256.Sum256([]byte("/downloads/"+output)))
	if got := compressionReportFile(output); got != want {
		t.Fatal(got)
	}
	if compressionReportFile("source.mp4") != "" {
		t.Fatal("accepted source as a report")
	}
}
