package app

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path"
	"time"
)

type fileTotals struct {
	Downloads *int64 `json:"downloadsBytes"`
	Cleanup   *int64 `json:"cleanupBytes"`
	Trash     *int64 `json:"trashBytes"`
}

func trashSize(ctx context.Context, root *os.Root) (int64, error) {
	items, err := visibleTrashEntries(root, time.Now())
	if err != nil {
		return 0, err
	}
	var total int64
	for _, item := range items {
		size, err := fileTreeSize(ctx, root.FS(), path.Join(trashDirectory, item.ID, "item"), true)
		if os.IsNotExist(err) {
			continue // The item may have been restored or purged since listing.
		}
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

func fileTotalsHandler(directory string, history *jobHistory, cache *embeddedSubtitleCache) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", http.StatusServiceUnavailable)
			return
		}
		defer root.Close()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()

		var totals fileTotals
		if size, err := fileTreeSize(ctx, root.FS(), ".", false); err == nil {
			totals.Downloads = &size
		}
		if size, err := trashSize(ctx, root); err == nil {
			totals.Trash = &size
		}
		if plan, err := planCleanup(ctx, root, history, cache); err == nil {
			totals.Cleanup = &plan.Bytes
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(totals)
	}
}
