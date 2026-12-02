package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type brokenUpload struct{}

func (brokenUpload) Read(p []byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func TestUploadAtomicAndBounded(t *testing.T) {
	directory := t.TempDir()
	os.Mkdir(filepath.Join(directory, "folder"), 0700)
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := saveUpload(root, "folder", "字幕.txt", strings.NewReader("original")); err != nil {
		t.Fatal(err)
	}
	if err := saveUpload(root, "folder", "字幕.txt", strings.NewReader("overwrite")); !errors.Is(err, os.ErrExist) {
		t.Fatal("existing destination accepted", err)
	}
	data, _ := os.ReadFile(filepath.Join(directory, "folder", "字幕.txt"))
	if string(data) != "original" {
		t.Fatal("file overwritten")
	}
	if err := saveUpload(root, "folder", "broken.txt", brokenUpload{}); err == nil {
		t.Fatal("truncated upload accepted")
	}
	entries, _ := os.ReadDir(filepath.Join(directory, "folder"))
	if len(entries) != 1 {
		t.Fatal("partial upload left behind", entries)
	}
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(directory, "escape"))
	for _, test := range [][2]string{{"folder", "../escape.txt"}, {"../", "escape.txt"}, {"escape", "outside.txt"}, {"folder", ".hidden"}} {
		if err := saveUpload(root, test[0], test[1], strings.NewReader("bad")); err == nil {
			t.Fatal("invalid upload accepted", test)
		}
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("files", "hello.txt")
	part.Write([]byte("hello"))
	writer.Close()
	request := httptest.NewRequest("POST", "/api/files/upload?path=folder", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	uploadHandler(directory)(response, request)
	var result actionResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Completed) != 1 {
		t.Fatal(response.Code, response.Body.String(), err)
	}
}
func TestCreateAndRenameFolder(t *testing.T) {
	directory := t.TempDir()
	run := func(payload string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/files/action", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		fileActionHandler(directory)(w, r)
		return w
	}
	w := run(`{"action":"mkdir","paths":["."],"name":"new folder"}`)
	var result actionResult
	json.Unmarshal(w.Body.Bytes(), &result)
	if len(result.Completed) != 1 {
		t.Fatal(w.Body.String())
	}
	os.WriteFile(filepath.Join(directory, "new folder", "keep.txt"), []byte("keep"), 0600)
	w = run(`{"action":"rename","paths":["new folder"],"name":"renamed"}`)
	data, err := os.ReadFile(filepath.Join(directory, "renamed", "keep.txt"))
	if err != nil || string(data) != "keep" {
		t.Fatal(w.Body.String(), err)
	}
	for _, name := range []string{"../outside", ".", ".hidden", "a/b"} {
		payload, _ := json.Marshal(map[string]any{"action": "mkdir", "paths": []string{"."}, "name": name})
		if run(string(payload)).Code != 400 {
			t.Fatal("invalid folder name accepted", name)
		}
	}
}
