package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

type jobHistory struct{ db *sql.DB }

type jobTimes struct {
	StartedAt  int64 `json:"startedAt,omitempty"`
	FinishedAt int64 `json:"finishedAt,omitempty"`
}

func (h *jobHistory) init() error {
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS jobs (
			engine TEXT NOT NULL, id TEXT NOT NULL, status TEXT NOT NULL, data BLOB NOT NULL,
			log BLOB, hidden INTEGER NOT NULL DEFAULT 0, UNIQUE(engine, id)
		);
		CREATE TABLE IF NOT EXISTS job_events (
			engine TEXT NOT NULL, id TEXT NOT NULL, action TEXT NOT NULL,
			at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`); err != nil {
		return err
	}
	for _, column := range []struct{ name, definition string }{
		{"start_time", "INTEGER"},
		{"end_time", "INTEGER"},
		{"duration", "INTEGER GENERATED ALWAYS AS (CASE WHEN end_time >= start_time THEN end_time - start_time END) VIRTUAL"},
	} {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_xinfo('jobs') WHERE name=?)", column.name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.Exec("ALTER TABLE jobs ADD COLUMN " + column.name + " " + column.definition); err != nil {
				return err
			}
		}
	}
	// KEEP jobs were stored under Kiyo before the workers were split.
	if _, err := tx.Exec(`
		UPDATE job_events SET engine='keep' WHERE engine='kiyo' AND id IN (
			SELECT id FROM jobs WHERE engine='kiyo' AND json_extract(CAST(data AS TEXT), '$.model')='keep'
		);
		UPDATE jobs SET engine='keep' WHERE engine='kiyo' AND json_extract(CAST(data AS TEXT), '$.model')='keep';`); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *jobHistory) save(engine, id, status string, job any, output []byte, timing jobTimes) error {
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO job_events(engine,id,action)
		SELECT ?,?,? WHERE NOT EXISTS(SELECT 1 FROM jobs WHERE engine=? AND id=? AND status=?)`,
		engine, id, status, engine, id, status); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO jobs(engine,id,status,data,log,start_time,end_time) VALUES(?,?,?,?,?,NULLIF(?,0),NULLIF(?,0))
		ON CONFLICT(engine,id) DO UPDATE SET status=excluded.status,data=excluded.data,log=COALESCE(excluded.log,jobs.log),
		start_time=COALESCE(excluded.start_time,jobs.start_time),end_time=COALESCE(excluded.end_time,jobs.end_time)`,
		engine, id, status, data, output, timing.StartedAt, timing.FinishedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *jobHistory) event(engine, id, action string) error {
	_, err := h.db.Exec("INSERT INTO job_events(engine,id,action) VALUES(?,?,?)", engine, id, action)
	return err
}

func (h *jobHistory) submitted(engine, id, status string, data []byte) error {
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The archive loop may already have saved a newer status.
	if _, err := tx.Exec("INSERT INTO jobs(engine,id,status,data) VALUES(?,?,?,?) ON CONFLICT(engine,id) DO NOTHING",
		engine, id, status, data); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO job_events(engine,id,action) VALUES(?,?,'submitted')", engine, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *jobHistory) remove(engine, id string) error {
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`DELETE FROM jobs WHERE engine=? AND id=? AND (
		(engine='subtitle' AND status IN ('done','error','cancelled')) OR
		(engine IN ('kiyo','keep','compress') AND EXISTS (
			SELECT 1 FROM job_events WHERE engine=jobs.engine AND id=jobs.id AND action='engine_removed'
		))
	)`, engine, id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		if err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	if _, err := tx.Exec("DELETE FROM job_events WHERE engine=? AND id=?", engine, id); err != nil {
		return err
	}
	return tx.Commit()
}

func historyRemovalError(w http.ResponseWriter, err error) {
	if err == sql.ErrNoRows {
		http.Error(w, "Riwayat tidak tersedia atau job belum selesai diarsipkan.", http.StatusConflict)
		return
	}
	http.Error(w, "Riwayat gagal dihapus.", http.StatusServiceUnavailable)
}

func (h *jobHistory) list(engine string) ([]json.RawMessage, error) {
	rows, err := h.db.Query(`SELECT CAST(json_patch(CAST(data AS TEXT), json_object(
		'startedAt', start_time, 'finishedAt', end_time, 'durationMs', duration
	)) AS BLOB) FROM jobs WHERE engine=? AND hidden=0 ORDER BY rowid DESC`, engine)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []json.RawMessage{}
	for rows.Next() {
		var job json.RawMessage
		if err := rows.Scan(&job); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (h *jobHistory) activeHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT engine, COUNT(*),
		SUM(CASE WHEN status IN ('uploading','processing','running','RUNNING','PRE_PROCESSING','POST_PROCESSING') THEN 1 ELSE 0 END)
		FROM jobs
		WHERE hidden=0 AND (
			(engine='subtitle' AND status IN ('queued','uploading','processing')) OR
			(engine IN ('kiyo','keep') AND status IN ('queued','running','cancelling')) OR
			(engine='compress' AND status IN ('QUEUED','RUNNING','PRE_PROCESSING','POST_PROCESSING'))
		) GROUP BY engine`)
	if err != nil {
		http.Error(w, "Status job tidak tersedia.", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	type activity struct {
		Active  int `json:"active"`
		Running int `json:"running"`
	}
	counts := map[string]activity{}
	for rows.Next() {
		var engine string
		var count activity
		if err := rows.Scan(&engine, &count.Active, &count.Running); err != nil {
			http.Error(w, "Status job tidak bisa dibaca.", http.StatusServiceUnavailable)
			return
		}
		counts[engine] = count
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Status job tidak bisa dibaca.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(counts)
}

func (h *jobHistory) recentHandler(w http.ResponseWriter, r *http.Request) {
	type recentJob struct {
		ID     string `json:"id"`
		Engine string `json:"engine"`
		Input  string `json:"input"`
		Status string `json:"status"`
		At     int64  `json:"at"`
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id, engine,
		COALESCE(json_extract(CAST(data AS TEXT), '$.input'), ''), status,
		COALESCE(end_time, start_time, (SELECT unixepoch(MAX(at))*1000 FROM job_events WHERE engine=jobs.engine AND id=jobs.id), 0) AS latest
		FROM jobs WHERE hidden=0 ORDER BY latest DESC, rowid DESC LIMIT 6`)
	if err != nil {
		http.Error(w, "Riwayat job tidak tersedia.", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	jobs := []recentJob{}
	for rows.Next() {
		var job recentJob
		if err := rows.Scan(&job.ID, &job.Engine, &job.Input, &job.Status, &job.At); err != nil {
			http.Error(w, "Riwayat job tidak bisa dibaca.", http.StatusServiceUnavailable)
			return
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Riwayat job tidak bisa dibaca.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(jobs)
}

func (h *jobHistory) logHandler(w http.ResponseWriter, r *http.Request) {
	var output []byte
	err := h.db.QueryRowContext(r.Context(), "SELECT log FROM jobs WHERE engine=? AND id=? AND hidden=0", r.PathValue("engine"), r.PathValue("id")).Scan(&output)
	if err == sql.ErrNoRows || (err == nil && len(output) == 0) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Log tidak bisa dibaca.", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(output)
}

func syncJobHistory(ctx context.Context, sync func(context.Context) error) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := sync(ctx); err != nil && ctx.Err() == nil {
			log.Printf("job history: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func engineRequest(ctx context.Context, method, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("%s %s: HTTP %d", method, url, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, err
}
