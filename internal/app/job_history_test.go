package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDashboardJobCounts(t *testing.T) {
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}
	workflows := workflowStore{db: auth.db}
	if err := workflows.init(); err != nil {
		t.Fatal(err)
	}
	for _, record := range []workflowRecord{{ID: "running", Run: &workflowRun{Status: "running"}}, {ID: "draft"}} {
		if err := workflows.write(context.Background(), &record); err != nil {
			t.Fatal(err)
		}
	}
	midnight := time.Date(2026, 12, 3, 17, 0, 0, 0, time.UTC)
	for _, job := range []struct {
		id, engine, status string
		end                int64
	}{
		{"before", "subtitle", "done", midnight.Add(-time.Millisecond).UnixMilli()},
		{"at-start", "subtitle", "done", midnight.UnixMilli()},
		{"failed", "compress", "DONE_ERROR", midnight.Add(time.Minute).UnixMilli()},
		{"legacy", "compress", "DONE_SUCCESSFUL", 0},
		{"hidden", "kiyo", "done", midnight.Add(time.Minute).UnixMilli()},
		{"after", "keep", "done", midnight.Add(24 * time.Hour).UnixMilli()},
		{"cancelled", "subtitle", "cancelled", midnight.UnixMilli()},
		{"queued", "kiyo", "queued", 0},
		{"active", "kiyo", "running", 0},
		{"cancelling", "kiyo", "cancelling", 0},
	} {
		if err := history.save(job.engine, job.id, job.status, map[string]string{"input": "clip.mp4"}, nil, jobTimes{FinishedAt: job.end}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := auth.db.Exec("UPDATE jobs SET hidden=1 WHERE id='hidden'"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.db.Exec("UPDATE job_events SET at=? WHERE id='legacy'", midnight.Add(2*time.Minute).Format(time.DateTime)); err != nil {
		t.Fatal(err)
	}
	trend, err := history.jobTrend(context.Background(), midnight.Add(time.Hour))
	if err != nil || len(trend) != 30 {
		t.Fatal(trend, err)
	}
	if trend[0] != (dailyJobCounts{Date: "2026-11-05"}) ||
		trend[28] != (dailyJobCounts{Date: "2026-12-03", Completed: 1}) ||
		trend[29] != (dailyJobCounts{Date: "2026-12-04", Completed: 2, Failed: 1}) {
		t.Fatal(trend)
	}
	response := httptest.NewRecorder()
	history.activeHandler(response, httptest.NewRequest("GET", "/api/job-history/active", nil))
	var activity map[string]struct{ Active, Running, Queued int }
	if err := json.Unmarshal(response.Body.Bytes(), &activity); err != nil || response.Code != 200 {
		t.Fatal(response.Code, response.Body.String(), err)
	}
	if got := activity["kiyo"]; got.Active != 3 || got.Running != 2 || got.Queued != 1 {
		t.Fatal(got)
	}
	if got := activity["workflow"]; got.Active != 1 || got.Running != 1 || got.Queued != 0 {
		t.Fatal(got)
	}
}

func TestDownloadsHistoryKeepsLatestDailySample(t *testing.T) {
	dbDir := t.TempDir()
	auth, err := openAuth(dbDir)
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	history := &jobHistory{auth.db}
	if err := history.init(); err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()
	midnight := time.Date(2026, 12, 3, 17, 0, 0, 0, time.UTC)
	media := filepath.Join(directory, "clip.mp4")
	if err := os.WriteFile(media, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	sample := func(at time.Time) {
		t.Helper()
		if err := history.recordDownloads(t.Context(), directory, at); err != nil {
			t.Fatal(err)
		}
	}
	sample(midnight.Add(-time.Second))
	sample(midnight)
	if err := os.WriteFile(media, []byte("two longer"), 0600); err != nil {
		t.Fatal(err)
	}
	sample(midnight.Add(time.Hour))
	if err := os.Remove(media); err != nil {
		t.Fatal(err)
	}
	sample(midnight.Add(time.Minute)) // An older sample cannot replace the newer measurement.
	sample(midnight.Add(48 * time.Hour))
	if err := history.recordDownloads(t.Context(), filepath.Join(directory, "missing"), midnight.Add(72*time.Hour)); err != nil {
		t.Fatal(err)
	}

	restored, err := openAuth(dbDir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.db.Close()
	days, err := (&jobHistory{restored.db}).downloadsHistory(t.Context(), "2026-12-03", "2026-12-07")
	if err != nil || len(days) != 3 ||
		days[0] != (downloadsDay{Date: "2026-12-03", Bytes: 3}) ||
		days[1] != (downloadsDay{Date: "2026-12-04", Bytes: 10}) ||
		days[2] != (downloadsDay{Date: "2026-12-06", Bytes: 0}) {
		t.Fatal(days, err)
	}
}
