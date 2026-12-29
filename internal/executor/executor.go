package executor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/williswu/tidyport/internal/db"
	"github.com/williswu/tidyport/internal/model"
)

type Runner struct {
	store *db.Store
}

func NewRunner(store *db.Store) *Runner {
	return &Runner{store: store}
}

// Apply executes all selected PENDING operations in seq ASC order.
// Strictly follows AGENTS.md safety rules: no direct os.Remove on user media, no silent overwrite.
func (r *Runner) Apply(jobID string) (*model.Job, error) {
	job, ops, err := r.store.GetJob(jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != "PLANNED" {
		return nil, fmt.Errorf("job %s status is %s, only PLANNED jobs can be applied", jobID, job.Status)
	}

	_ = r.store.UpdateJobStatus(jobID, "APPLYING", 0, false, false)

	applied := 0
	failed := 0
	for _, op := range ops {
		if !op.Selected {
			_ = r.store.UpdateOperationStatus(op.ID, "SKIPPED", "")
			continue
		}
		if err := safeMove(op.SrcPath, op.DstPath); err != nil {
			failed++
			_ = r.store.UpdateOperationStatus(op.ID, "FAILED", err.Error())
			continue
		}
		applied++
		_ = r.store.UpdateOperationStatus(op.ID, "APPLIED", "")
	}

	finalStatus := "APPLIED"
	if failed > 0 && applied > 0 {
		finalStatus = "PARTIAL"
	} else if failed > 0 && applied == 0 {
		finalStatus = "FAILED"
	}
	_ = r.store.UpdateJobStatus(jobID, finalStatus, applied, true, false)

	updated, _, err := r.store.GetJob(jobID)
	return updated, err
}

// Undo rolls back all APPLIED operations in reverse seq DESC order.
// Checks that original src_path is not occupied before moving back.
func (r *Runner) Undo(jobID string) (*model.Job, error) {
	job, ops, err := r.store.GetJob(jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != "APPLIED" && job.Status != "PARTIAL" {
		return nil, fmt.Errorf("job %s status is %s, cannot undo", jobID, job.Status)
	}

	// Reverse order (seq DESC)
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op.Status != "APPLIED" {
			continue
		}
		if _, err := os.Stat(op.SrcPath); err == nil {
			msg := fmt.Sprintf("undo blocked: original path already occupied: %s", op.SrcPath)
			_ = r.store.UpdateOperationStatus(op.ID, "FAILED", msg)
			return nil, errors.New(msg)
		}
		if err := safeMove(op.DstPath, op.SrcPath); err != nil {
			_ = r.store.UpdateOperationStatus(op.ID, "FAILED", "undo failed: "+err.Error())
			return nil, err
		}
		_ = r.store.UpdateOperationStatus(op.ID, "UNDONE", "")
		// Clean up empty parent dir created during Apply (best-effort, never removes non-empty)
		_ = os.Remove(filepath.Dir(op.DstPath))
	}

	_ = r.store.UpdateJobStatus(jobID, "ROLLED_BACK", 0, false, true)
	updated, _, err := r.store.GetJob(jobID)
	return updated, err
}

func safeMove(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("source missing: %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("destination already exists: %s", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir destination parent: %w", err)
	}
	return os.Rename(src, dst)
}

func ListQuarantine(mediaRoot, quarantineSubdir string) ([]model.QuarantineBatch, error) {
	qRoot := filepath.Join(mediaRoot, quarantineSubdir)
	entries, err := os.ReadDir(qRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.QuarantineBatch{}, nil
		}
		return nil, err
	}

	var out []model.QuarantineBatch
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		bPath := filepath.Join(qRoot, e.Name())
		var count int
		var totalBytes int64
		var samples []string
		_ = filepath.WalkDir(bPath, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			count++
			if info, err := d.Info(); err == nil {
				totalBytes += info.Size()
			}
			if len(samples) < 5 {
				rel, _ := filepath.Rel(bPath, p)
				samples = append(samples, rel)
			}
			return nil
		})
		out = append(out, model.QuarantineBatch{
			JobID:       e.Name(),
			Path:        bPath,
			FileCount:   count,
			TotalSizeMB: float64(totalBytes) / (1024 * 1024),
			SampleFiles: samples,
		})
	}
	return out, nil
}

// PurgeQuarantine explicitly removes a user-confirmed quarantine batch directory.
func PurgeQuarantine(mediaRoot, quarantineSubdir, jobID string) error {
	if jobID == "" || strings.Contains(jobID, "..") || strings.ContainsAny(jobID, `/\`) {
		return fmt.Errorf("invalid quarantine job_id: %q", jobID)
	}
	qRoot := filepath.Join(mediaRoot, quarantineSubdir)
	target := filepath.Join(qRoot, jobID)
	absRoot, _ := filepath.Abs(qRoot)
	absTarget, _ := filepath.Abs(target)
	if !strings.HasPrefix(absTarget, absRoot+string(os.PathSeparator)) {
		return fmt.Errorf("path escape blocked")
	}
	return os.RemoveAll(absTarget)
}
