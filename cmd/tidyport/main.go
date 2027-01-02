package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/williswu/tidyport/internal/api"
	"github.com/williswu/tidyport/internal/db"
)

//go:embed web/index.html
var indexHTML []byte

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	addr := envOr("TIDYPORT_ADDR", ":8080")
	dataDir := envOr("TIDYPORT_DATA_DIR", "/data")
	mediaDir := envOr("TIDYPORT_MEDIA_DIR", "/media")
	quarSubdir := envOr("TIDYPORT_QUARANTINE_SUBDIR", "_待清理_隔离区")

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("open db failed: %v", err)
	}
	defer store.Close()

	apiSrv := api.NewServer(store, mediaDir, quarSubdir, indexHTML)
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()
	apiSrv.StartUpdater(appCtx)
	apiSrv.StartScheduler(appCtx)

	srv := &http.Server{
		Addr:              addr,
		Handler:           apiSrv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("TidyPort · 静港 (%s) listening on %s | data=%s media=%s", api.Version, addr, dataDir, mediaDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen failed: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
