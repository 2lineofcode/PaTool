package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type todoStore struct{ db *sql.DB }

type todoItem struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Completed bool   `json:"completed"`
	Priority  int    `json:"priority"`
	CreatedAt int64  `json:"createdAt"`
}

func (s todoStore) register(mux *http.ServeMux) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS todos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		completed INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		return err
	}
	for _, column := range []struct{ name, definition string }{
		{"priority", "INTEGER NOT NULL DEFAULT 3 CHECK(priority BETWEEN 0 AND 5)"},
		{"created_at", "INTEGER NOT NULL DEFAULT 0"},
	} {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_xinfo('todos') WHERE name=?)", column.name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.Exec("ALTER TABLE todos ADD COLUMN " + column.name + " " + column.definition); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	mux.HandleFunc("GET /api/todos", s.list)
	mux.HandleFunc("POST /api/todos", s.save)
	mux.HandleFunc("PATCH /api/todos/{id}", s.save)
	mux.HandleFunc("DELETE /api/todos/{id}", s.remove)
	return nil
}

func (s todoStore) list(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `SELECT id, title, completed, priority, created_at FROM todos ORDER BY priority, created_at DESC, completed, id DESC`)
	if err != nil {
		http.Error(w, "TODO gagal dimuat.", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := []todoItem{}
	for rows.Next() {
		var item todoItem
		if err := rows.Scan(&item.ID, &item.Title, &item.Completed, &item.Priority, &item.CreatedAt); err != nil {
			http.Error(w, "TODO gagal dimuat.", http.StatusInternalServerError)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "TODO gagal dimuat.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (s todoStore) save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Title     *string `json:"title"`
		Completed *bool   `json:"completed"`
		Priority  *int    `json:"priority"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Data tugas tidak valid.", http.StatusBadRequest)
		return
	}
	if input.Title != nil {
		*input.Title = strings.TrimSpace(*input.Title)
		if *input.Title == "" || utf8.RuneCountInString(*input.Title) > 200 {
			http.Error(w, "Judul tugas harus berisi 1–200 karakter.", http.StatusBadRequest)
			return
		}
	}
	id := r.PathValue("id")
	if input.Priority != nil && (*input.Priority < 0 || *input.Priority > 5) {
		http.Error(w, "Prioritas harus P0 sampai P5.", http.StatusBadRequest)
		return
	}
	if input.Title == nil && (id == "" || (input.Completed == nil && input.Priority == nil)) {
		http.Error(w, "Data tugas tidak lengkap.", http.StatusBadRequest)
		return
	}
	var row *sql.Row
	status := http.StatusOK
	if id == "" {
		row = s.db.QueryRowContext(r.Context(), `INSERT INTO todos (title, completed, priority, created_at)
			VALUES (?, COALESCE(?, 0), COALESCE(?, 3), ?) RETURNING id, title, completed, priority, created_at`,
			input.Title, input.Completed, input.Priority, time.Now().UnixMilli())
		status = http.StatusCreated
	} else {
		row = s.db.QueryRowContext(r.Context(), `UPDATE todos SET title = COALESCE(?, title), completed = COALESCE(?, completed), priority = COALESCE(?, priority)
			WHERE id = ? RETURNING id, title, completed, priority, created_at`, input.Title, input.Completed, input.Priority, id)
	}
	var item todoItem
	if err := row.Scan(&item.ID, &item.Title, &item.Completed, &item.Priority, &item.CreatedAt); err != nil {
		todoWriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(item)
}

func (s todoStore) remove(w http.ResponseWriter, r *http.Request) {
	var id int64
	err := s.db.QueryRowContext(r.Context(), `DELETE FROM todos WHERE id = ? RETURNING id`, r.PathValue("id")).Scan(&id)
	if err != nil {
		todoWriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func todoWriteError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Tugas sudah tidak tersedia.", http.StatusNotFound)
		return
	}
	http.Error(w, "Perubahan TODO gagal disimpan.", http.StatusInternalServerError)
}
