package executor_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/williswu/tidyport/internal/db"
	"github.com/williswu/tidyport/internal/executor"
	"github.com/williswu/tidyport/internal/parser"
	"github.com/williswu/tidyport/internal/planner"
)

func TestDryRunApplyAndUndoEndToEnd(t *testing.T) {
	mediaDir := t.TempDir()
	dataDir := t.TempDir()

	store, err := db.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Seed messy media library + subtitle + .downloading file
	srcMovie := filepath.Join(mediaDir, "Movie", "[电影天堂www.dy2018.com]sjb爸爸BD中字.rmvb")
	srcSub := filepath.Join(mediaDir, "Movie", "01.钢铁侠1", "Iron.Man.2008.ass")
	srcDownloading := filepath.Join(mediaDir, "Movie", "test.mp4.downloading")
	for _, p := range []string{srcMovie, srcSub, srcDownloading} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("sample-data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	st := store.LoadSettings(mediaDir, "_待清理_隔离区")
	eng := parser.NewEngine(store)
	job, ops, err := planner.BuildPlan(context.Background(), mediaDir, "organize_media", st, eng)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) == 0 {
		t.Fatal("expected planned ops")
	}
	if err := store.CreateJob(job, ops); err != nil {
		t.Fatal(err)
	}

	// Verify Dry-Run did NOT touch filesystem
	if _, err := os.Stat(srcMovie); err != nil {
		t.Fatalf("dry-run should not move source file: %v", err)
	}

	// Apply
	runner := executor.NewRunner(store)
	appliedJob, err := runner.Apply(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if appliedJob.Status != "APPLIED" {
		t.Fatalf("expected APPLIED, got %s", appliedJob.Status)
	}

	dstMovie := filepath.Join(mediaDir, "Movie", "摔跤吧！爸爸 (2016)", "摔跤吧！爸爸 (2016).rmvb")
	if _, err := os.Stat(dstMovie); err != nil {
		t.Fatalf("expected renamed movie at %s: %v", dstMovie, err)
	}
	// .downloading file must remain untouched
	if _, err := os.Stat(srcDownloading); err != nil {
		t.Fatalf(".downloading file must be ignored and untouched: %v", err)
	}

	// 1-Click Undo
	undoneJob, err := runner.Undo(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undoneJob.Status != "ROLLED_BACK" {
		t.Fatalf("expected ROLLED_BACK, got %s", undoneJob.Status)
	}
	if _, err := os.Stat(srcMovie); err != nil {
		t.Fatalf("expected original file restored after undo: %v", err)
	}
	if _, err := os.Stat(dstMovie); !os.IsNotExist(err) {
		t.Fatalf("expected destination removed after undo")
	}
}
