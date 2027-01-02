package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/williswu/tidyport/internal/db"
	"github.com/williswu/tidyport/internal/executor"
	"github.com/williswu/tidyport/internal/notify"
	"github.com/williswu/tidyport/internal/parser"
	"github.com/williswu/tidyport/internal/planner"
)

type Runner struct {
	store            *db.Store
	engine           *parser.Engine
	execRunner       *executor.Runner
	defaultMediaRoot string
	defaultQuar      string
	mu               sync.Mutex
	lastRun          time.Time
}

func NewRunner(store *db.Store, engine *parser.Engine, execRunner *executor.Runner, defaultMediaRoot, defaultQuar string) *Runner {
	return &Runner{
		store:            store,
		engine:           engine,
		execRunner:       execRunner,
		defaultMediaRoot: defaultMediaRoot,
		defaultQuar:      defaultQuar,
	}
}

// Start runs a lightweight ticker loop in a background goroutine until ctx is canceled.
func (r *Runner) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				r.maybeRun(ctx, now)
			}
		}
	}()
}

func (r *Runner) maybeRun(ctx context.Context, now time.Time) {
	st := r.store.LoadSettings(r.defaultMediaRoot, r.defaultQuar)
	if !st.ScheduleEnabled {
		return
	}
	interval := time.Duration(st.ScheduleIntervalHours) * time.Hour
	if interval <= 0 {
		interval = 24 * time.Hour
	}

	r.mu.Lock()
	due := r.lastRun.IsZero() || now.Sub(r.lastRun) >= interval
	if due {
		r.lastRun = now
	}
	r.mu.Unlock()

	if due {
		_, _ = r.RunOnce(ctx)
	}
}

// RunOnce executes a single incremental inspection (dry_run or apply) and sends a webhook if configured.
func (r *Runner) RunOnce(ctx context.Context) (string, error) {
	st := r.store.LoadSettings(r.defaultMediaRoot, r.defaultQuar)
	nowStr := time.Now().Format("2006-01-02 15:04:05")

	job, ops, err := planner.BuildPlan(ctx, st.MediaRoot, "organize_media", st, r.engine)
	if err != nil {
		summary := "巡检失败: " + err.Error()
		_ = r.store.RecordScheduleResult(nowStr, summary)
		return summary, err
	}

	if len(ops) == 0 {
		summary := "巡检完成：未发现待整理项"
		_ = r.store.RecordScheduleResult(nowStr, summary)
		return summary, nil
	}

	if err := r.store.CreateJob(job, ops); err != nil {
		summary := "巡检保存任务失败: " + err.Error()
		_ = r.store.RecordScheduleResult(nowStr, summary)
		return summary, err
	}

	mode := "dry_run"
	if st.ScheduleMode == "apply" {
		mode = "apply"
		if _, err := r.execRunner.Apply(job.ID); err != nil {
			summary := fmt.Sprintf("巡检执行失败 (%s): %v", job.ID, err)
			_ = r.store.RecordScheduleResult(nowStr, summary)
			return summary, err
		}
	}

	rep := notify.BuildReportFromOps(mode, job.ID, ops, job.EstimatedFreeMB)
	summary := fmt.Sprintf("巡检完成 (%s): 共 %d 项（重命名 %d / 字幕 %d / 重复 %d）",
		mode, rep.TotalOps, rep.RenameCount, rep.SubtitleCount, rep.DupeCount)
	_ = r.store.RecordScheduleResult(nowStr, summary)

	if st.WebhookType != "" && st.WebhookURL != "" {
		_ = notify.SendWebhook(ctx, st.WebhookType, st.WebhookURL, st.TelegramChatID, rep)
	}
	return summary, nil
}
