package app

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"time"
)

// NewServer serves the embedded frontend and Patool APIs.
func NewServer(dist fs.FS) *http.Server {
	return newServer(dist, nil, "", nil)
}

func newServer(dist fs.FS, history *jobHistory, logDirectory string, subtitle *subtitleJobs) *http.Server {
	mux := http.NewServeMux()
	ctx, cancel := context.WithCancel(context.Background())
	go runTrashCleanup(ctx, "/host/disk")
	if history != nil {
		go history.sampleDownloads(ctx, "/host/disk")
		go syncJobHistory(ctx, subtitle.retryHistory)
		mux.HandleFunc("GET /api/job-history/{engine}/{id}/log", history.logHandler)
		mux.HandleFunc("GET /api/job-history/recent", history.recentHandler)
		mux.HandleFunc("GET /api/job-history/active", history.activeHandler)
		mux.HandleFunc("GET /api/job-history/today", history.todayHandler)
		cache := &embeddedSubtitleCache{slots: make(chan struct{}, 2), results: make(map[string]embeddedSubtitleResult)}
		mux.HandleFunc("GET /api/files/totals", fileTotalsHandler("/host/disk", history, cache))
		cleanup := fileCleanupHandler("/host/disk", history, cache)
		mux.HandleFunc("GET /api/files/cleanup", cleanup)
		mux.Handle("POST /api/files/cleanup", http.NewCrossOriginProtection().Handler(cleanup))
		mux.Handle("POST /api/subtitles/{id}/remove", http.NewCrossOriginProtection().Handler(http.HandlerFunc(subtitle.remove)))
		go syncJobHistory(ctx, func(ctx context.Context) error {
			return archiveCompress(ctx, history, "/host/disk", "http://ffmate:3000", logDirectory)
		})
	}
	browserURL, _ := url.Parse("http://browser:5800")
	mux.Handle("GET /api/browser/", browserHandler(browserURL))
	for _, service := range []struct{ route, engine, upstream string }{
		{"/api/kiyo", "kiyo", "http://kiyo-worker:9010"},
		{"/api/restore", "keep", "http://restore-worker:9010"},
	} {
		handler := videoJobsHandler(service.engine, service.upstream, history)
		mux.HandleFunc("GET "+service.route, handler)
		mux.Handle("POST "+service.route, http.NewCrossOriginProtection().Handler(handler))
		mux.Handle("POST "+service.route+"/{id}/cancel", http.NewCrossOriginProtection().Handler(handler))
		if history != nil {
			go syncJobHistory(ctx, func(ctx context.Context) error {
				return archiveVideoJobs(ctx, history, service.upstream, service.engine == "keep")
			})
			mux.Handle("POST "+service.route+"/{id}/remove", http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := history.remove(service.engine, r.PathValue("id")); err != nil {
					historyRemovalError(w, err)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"ok":true}`))
			})))
		}
	}
	if subtitle == nil {
		subtitle = newSubtitleJobs("/host/disk", "http://whisper:9000", "http://subtitles:9001")
	}
	mux.HandleFunc("GET /api/subtitles", subtitle.handler)
	mux.Handle("POST /api/subtitles", http.NewCrossOriginProtection().Handler(http.HandlerFunc(subtitle.handler)))
	mux.Handle("POST /api/subtitles/{id}/cancel", http.NewCrossOriginProtection().Handler(http.HandlerFunc(subtitle.cancel)))
	compress := compressionWithHistory("/host/disk", "http://ffmate:3000", history)
	mux.HandleFunc("GET /api/compress/presets", compress)
	mux.Handle("POST /api/compress/presets", http.NewCrossOriginProtection().Handler(compress))
	mux.Handle("POST /api/compress/presets/{preset}/remove", http.NewCrossOriginProtection().Handler(compress))
	mux.Handle("POST /api/compress/{id}/remove", http.NewCrossOriginProtection().Handler(compress))
	mux.HandleFunc("GET /api/compress", compress)
	mux.Handle("POST /api/compress", http.NewCrossOriginProtection().Handler(compress))
	mux.Handle("POST /api/compress/{id}/cancel", http.NewCrossOriginProtection().Handler(compress))
	mux.Handle("POST /api/files/upload", http.NewCrossOriginProtection().Handler(uploadHandler("/host/disk")))
	mux.Handle("POST /api/files/action", http.NewCrossOriginProtection().Handler(fileActionHandler("/host/disk", history)))
	mux.HandleFunc("GET /api/files/trash", listTrashHandler("/host/disk"))
	mux.Handle("DELETE /api/files/trash", http.NewCrossOriginProtection().Handler(emptyTrashHandler("/host/disk")))
	mux.Handle("POST /api/files/trash/restore-all", http.NewCrossOriginProtection().Handler(restoreAllTrashHandler("/host/disk")))
	mux.Handle("POST /api/files/trash/{id}/restore", http.NewCrossOriginProtection().Handler(restoreTrashHandler("/host/disk")))
	mux.HandleFunc("GET /api/files/archive", archiveHandler("/host/disk"))
	mux.HandleFunc("GET /api/files/metadata", mediaMetadataHandler("/host/disk"))
	mux.HandleFunc("GET /api/files", filesHandler("/host/disk", "list", history))
	mux.HandleFunc("GET /api/files/folder-sizes", filesHandler("/host/disk", "folder-sizes"))
	mux.HandleFunc("GET /api/files/stream", filesHandler("/host/disk", "stream"))
	mux.HandleFunc("GET /api/files/text", filesHandler("/host/disk", "text"))
	mux.HandleFunc("GET /api/files/download", filesHandler("/host/disk", "download"))
	if history != nil {
		(workflowStore{db: history.db, directory: "/host/disk", jobs: mux}).register(ctx, mux)
	}
	gpuName := detectGPUName()
	mux.HandleFunc("GET /api/metrics", metricsHandler(gpuName))
	mux.HandleFunc("GET /api/services", statusHandler(services, "/host/disk"))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("/", frontendHandler(dist, gpuName))
	server := &http.Server{Addr: "0.0.0.0:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	server.RegisterOnShutdown(cancel)
	return server
}
