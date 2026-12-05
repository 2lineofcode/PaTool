package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func TestTodoLifecycle(t *testing.T) {
	directory := t.TempDir()
	open := func() (*authStore, http.Handler) {
		t.Helper()
		a, err := openAuth(directory)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.db.Close() })
		mux := http.NewServeMux()
		if err := (todoStore{a.db}).register(mux); err != nil {
			t.Fatal(err)
		}
		return a, a.protect(mux)
	}
	a, handler := open()
	const route = "/api/todos"
	if response := authRequest(handler, "GET", route, "", nil); response.Code != http.StatusUnauthorized {
		t.Fatal(response.Code)
	}
	setup, _ := json.Marshal(map[string]string{"username": "test", "password": "test", "setupKey": a.setupKey})
	created := authRequest(handler, "POST", "/api/auth/setup", string(setup), nil)
	if created.Code != http.StatusOK {
		t.Fatal(created.Code, created.Body.String())
	}
	cookie := created.Result().Cookies()[0]
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		response := authRequest(handler, method, path, body, cookie)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response.Body.Bytes()
	}
	request("POST", route, `{"title":"  "}`, http.StatusBadRequest)
	var item todoItem
	if err := json.Unmarshal(request("POST", route, `{"title":"  Backup  "}`, http.StatusCreated), &item); err != nil || item.ID == 0 || item.Title != "Backup" || item.Completed || item.Priority != 3 || item.CreatedAt <= 0 {
		t.Fatal(item, err)
	}
	itemRoute := route + "/" + strconv.FormatInt(item.ID, 10)
	request("PATCH", itemRoute, `{"completed":true}`, http.StatusOK)
	request("PATCH", itemRoute, `{"priority":6}`, http.StatusBadRequest)
	request("PATCH", itemRoute, `{"priority":0}`, http.StatusOK)
	request("PATCH", itemRoute, `{"title":"Backup selesai"}`, http.StatusOK)
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	_, handler = open()
	var items []todoItem
	if err := json.Unmarshal(request("GET", route, "", http.StatusOK), &items); err != nil || len(items) != 1 || items[0] != (todoItem{ID: item.ID, Title: "Backup selesai", Completed: true, Priority: 0, CreatedAt: item.CreatedAt}) {
		t.Fatal(items, err)
	}
	request("PATCH", itemRoute, `{"completed":false}`, http.StatusOK)
	request("DELETE", itemRoute, "", http.StatusNoContent)
	request("PATCH", itemRoute, `{"title":"Tidak ada"}`, http.StatusNotFound)
	if body := string(request("GET", route, "", http.StatusOK)); body != "[]\n" {
		t.Fatal(body)
	}
}

func TestTodoMigratesExistingTasks(t *testing.T) {
	a, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if _, err := a.db.Exec(`CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT NOT NULL, completed INTEGER NOT NULL DEFAULT 0);
		INSERT INTO todos (title, completed) VALUES ('Tugas lama', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := (todoStore{a.db}).register(http.NewServeMux()); err != nil {
		t.Fatal(err)
	}
	var item todoItem
	err = a.db.QueryRow(`SELECT id, title, completed, priority, created_at FROM todos`).Scan(&item.ID, &item.Title, &item.Completed, &item.Priority, &item.CreatedAt)
	if err != nil || item != (todoItem{ID: 1, Title: "Tugas lama", Completed: true, Priority: 3}) {
		t.Fatal(item, err)
	}
}
