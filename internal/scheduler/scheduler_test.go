package scheduler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/williswu/tidyport/internal/db"
	"github.com/williswu/tidyport/internal/executor"
	"github.com/williswu/tidyport/internal/parser"
)

func TestRunOnceDryRunAndWebhook(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	mediaDir := t.TempDir()
	// Create a sample video file that needs organizing
	sampleFile := filepath.Join(mediaDir, "Inception.2010.1080p.mkv")
	if err := os.WriteFile(sampleFile, []byte("dummy-video"), 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	var webhookHits atomic.Int32
	var gotText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if txt, ok := body["text"].(map[string]any); ok {
			gotText, _ = txt["content"].(string)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := store.SetScheduleSettings(true, 12, "dry_run"); err != nil {
		t.Fatalf("SetScheduleSettings: %v", err)
	}
	if err := store.SetWebhookSettings("wecom", srv.URL, ""); err != nil {
		t.Fatalf("SetWebhookSettings: %v", err)
	}

	r := NewRunner(store, parser.NewEngine(store), executor.NewRunner(store), mediaDir, "_待清理_隔离区")
	summary, err := r.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if summary == "" {
		t.Fatal("expected non-empty summary")
	}
	if webhookHits.Load() != 1 {
		t.Fatalf("expected 1 webhook call, got %d", webhookHits.Load())
	}
	if gotText == "" {
		t.Fatal("expected webhook text content")
	}

	// Verify file was NOT modified in dry_run mode
	if _, err := os.Stat(sampleFile); err != nil {
		t.Fatalf("expected sample file untouched in dry_run mode: %v", err)
	}

	st := store.LoadSettings(mediaDir, "_待清理_隔离区")
	if st.LastScheduleAt == "" || st.LastScheduleSummary == "" {
		t.Fatalf("expected last schedule recorded, got at=%q summary=%q", st.LastScheduleAt, st.LastScheduleSummary)
	}
}
