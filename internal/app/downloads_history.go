package app

import (
	"context"
	"log"
	"time"
)

type downloadsDay struct {
	Date  string `json:"date"`
	Bytes int64  `json:"bytes"`
}

func (h *jobHistory) recordDownloads(ctx context.Context, directory string, at time.Time) error {
	size := downloadsSize(ctx, directory)
	if size == nil {
		return nil
	}
	_, err := h.db.ExecContext(ctx, `INSERT INTO downloads_history(day, bytes, sampled_at) VALUES (?, ?, ?)
		ON CONFLICT(day) DO UPDATE SET bytes=excluded.bytes, sampled_at=excluded.sampled_at
		WHERE excluded.sampled_at >= downloads_history.sampled_at`,
		at.In(dashboardLocation).Format(time.DateOnly), *size, at.UnixMilli())
	return err
}

func (h *jobHistory) sampleDownloads(ctx context.Context, directory string) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		sampleCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := h.recordDownloads(sampleCtx, directory, time.Now())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("downloads history: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h *jobHistory) downloadsHistory(ctx context.Context, from, to string) ([]downloadsDay, error) {
	rows, err := h.db.QueryContext(ctx, "SELECT day, bytes FROM downloads_history WHERE day BETWEEN ? AND ? ORDER BY day", from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	days := []downloadsDay{}
	for rows.Next() {
		var day downloadsDay
		if err := rows.Scan(&day.Date, &day.Bytes); err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	return days, rows.Err()
}
