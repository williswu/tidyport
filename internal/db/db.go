package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/williswu/tidyport/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "tidyport.db")
	conn, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)

	s := &Store{db: conn}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if _, err := s.GetOrCreateInstanceID(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL,
	updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS jobs (
	id                 TEXT PRIMARY KEY,
	kind               TEXT NOT NULL,
	root_path          TEXT NOT NULL,
	status             TEXT NOT NULL,
	total_ops          INTEGER DEFAULT 0,
	applied_ops        INTEGER DEFAULT 0,
	estimated_free_mb  REAL DEFAULT 0,
	created_at         DATETIME DEFAULT CURRENT_TIMESTAMP,
	applied_at         DATETIME,
	rolled_back_at     DATETIME
);

CREATE TABLE IF NOT EXISTS operations (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id       TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
	seq          INTEGER NOT NULL,
	op_type      TEXT NOT NULL,
	src_path     TEXT NOT NULL,
	dst_path     TEXT NOT NULL,
	file_size    INTEGER DEFAULT 0,
	nlink        INTEGER DEFAULT 1,
	confidence   REAL DEFAULT 1.0,
	reason       TEXT DEFAULT '',
	selected     INTEGER DEFAULT 1,
	status       TEXT NOT NULL DEFAULT 'PENDING',
	error_msg    TEXT DEFAULT '',
	executed_at  DATETIME
);
CREATE INDEX IF NOT EXISTS idx_operations_job_seq ON operations(job_id, seq);

CREATE TABLE IF NOT EXISTS media_cache (
	fingerprint     TEXT PRIMARY KEY,
	canonical_zh    TEXT NOT NULL,
	canonical_orig  TEXT DEFAULT '',
	release_year    INTEGER DEFAULT 0,
	media_type      TEXT NOT NULL,
	tmdb_id         INTEGER DEFAULT 0,
	douban_id       TEXT DEFAULT '',
	season          INTEGER DEFAULT 0,
	episode         INTEGER DEFAULT 0,
	confidence      REAL DEFAULT 0,
	raw_json        TEXT NOT NULL,
	updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP
);
`
	_, err := s.db.Exec(schema)
	return err
}

func (s *Store) GetSetting(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`
		INSERT INTO settings(key, value, updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP
	`, key, value)
	return err
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (s *Store) GetOrCreateInstanceID() (string, error) {
	if id := strings.TrimSpace(s.GetSetting("instance_id")); id != "" {
		return id, nil
	}
	id, err := newUUIDv4()
	if err != nil {
		return "", fmt.Errorf("generate instance_id: %w", err)
	}
	if err := s.SetSetting("instance_id", id); err != nil {
		return "", fmt.Errorf("persist instance_id: %w", err)
	}
	return id, nil
}

func (s *Store) IsUpdateCheckEnabled() bool {
	v := strings.TrimSpace(strings.ToLower(s.GetSetting("update_check_enabled")))
	if v == "false" || v == "0" || v == "no" || v == "off" {
		return false
	}
	return true
}

func (s *Store) SetUpdateCheckEnabled(enabled bool) error {
	val := "true"
	if !enabled {
		val = "false"
	}
	return s.SetSetting("update_check_enabled", val)
}

func (s *Store) SetScheduleSettings(enabled bool, intervalHours int, mode string) error {
	val := "false"
	if enabled {
		val = "true"
	}
	if err := s.SetSetting("schedule_enabled", val); err != nil {
		return err
	}
	if intervalHours > 0 {
		if err := s.SetSetting("schedule_interval_hours", strconv.Itoa(intervalHours)); err != nil {
			return err
		}
	}
	if mode == "dry_run" || mode == "apply" {
		if err := s.SetSetting("schedule_mode", mode); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) RecordScheduleResult(at, summary string) error {
	if err := s.SetSetting("last_schedule_at", at); err != nil {
		return err
	}
	return s.SetSetting("last_schedule_summary", summary)
}

func (s *Store) SetWebhookSettings(wType, wURL, tgChatID string) error {
	if err := s.SetSetting("webhook_type", strings.TrimSpace(wType)); err != nil {
		return err
	}
	if wURL != "" && wURL != "***" {
		if err := s.SetSetting("webhook_url", strings.TrimSpace(wURL)); err != nil {
			return err
		}
	}
	return s.SetSetting("telegram_chat_id", strings.TrimSpace(tgChatID))
}

func (s *Store) LoadSettings(defaultMediaRoot, defaultQuarantine string) model.Settings {
	instanceID, _ := s.GetOrCreateInstanceID()
	intervalHours, _ := strconv.Atoi(strings.TrimSpace(s.GetSetting("schedule_interval_hours")))
	if intervalHours <= 0 {
		intervalHours = 24
	}
	schedMode := strings.TrimSpace(s.GetSetting("schedule_mode"))
	if schedMode != "apply" {
		schedMode = "dry_run"
	}
	st := model.Settings{
		LLMBaseURL:            s.GetSetting("llm_base_url"),
		LLMModel:              s.GetSetting("llm_model"),
		LLMAPIKey:             s.GetSetting("llm_api_key"),
		TMDBAPIKey:            s.GetSetting("tmdb_api_key"),
		MediaRoot:             s.GetSetting("media_root"),
		QuarantineSubdir:      s.GetSetting("quarantine_subdir"),
		InstanceID:            instanceID,
		UpdateCheckEnabled:    s.IsUpdateCheckEnabled(),
		ScheduleEnabled:       strings.TrimSpace(strings.ToLower(s.GetSetting("schedule_enabled"))) == "true",
		ScheduleIntervalHours: intervalHours,
		ScheduleMode:          schedMode,
		LastScheduleAt:        s.GetSetting("last_schedule_at"),
		LastScheduleSummary:   s.GetSetting("last_schedule_summary"),
		WebhookType:           s.GetSetting("webhook_type"),
		WebhookURL:            s.GetSetting("webhook_url"),
		TelegramChatID:        s.GetSetting("telegram_chat_id"),
	}
	if st.MediaRoot == "" {
		st.MediaRoot = defaultMediaRoot
	}
	if st.QuarantineSubdir == "" {
		st.QuarantineSubdir = defaultQuarantine
	}
	if st.LLMModel == "" {
		st.LLMModel = "gpt-4o-mini"
	}
	st.LLMAPIKeySet = st.LLMAPIKey != ""
	st.TMDBAPIKeySet = st.TMDBAPIKey != ""
	st.WebhookURLSet = st.WebhookURL != ""
	return st
}

func (s *Store) SaveSettings(in model.Settings) error {
	if in.LLMBaseURL != "" {
		if err := s.SetSetting("llm_base_url", in.LLMBaseURL); err != nil {
			return err
		}
	}
	if in.LLMModel != "" {
		if err := s.SetSetting("llm_model", in.LLMModel); err != nil {
			return err
		}
	}
	if in.LLMAPIKey != "" && in.LLMAPIKey != "***" {
		if err := s.SetSetting("llm_api_key", in.LLMAPIKey); err != nil {
			return err
		}
	}
	if in.TMDBAPIKey != "" && in.TMDBAPIKey != "***" {
		if err := s.SetSetting("tmdb_api_key", in.TMDBAPIKey); err != nil {
			return err
		}
	}
	if in.MediaRoot != "" {
		if err := s.SetSetting("media_root", in.MediaRoot); err != nil {
			return err
		}
	}
	if in.QuarantineSubdir != "" {
		if err := s.SetSetting("quarantine_subdir", in.QuarantineSubdir); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateJob(job model.Job, ops []model.Operation) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec(`
		INSERT INTO jobs(id, kind, root_path, status, total_ops, applied_ops, estimated_free_mb, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
	`, job.ID, job.Kind, job.RootPath, job.Status, len(ops), 0, job.EstimatedFreeMB, job.CreatedAt.UTC())
	if err != nil {
		return err
	}

	stmt, err := tx.Prepare(`
		INSERT INTO operations(job_id, seq, op_type, src_path, dst_path, file_size, nlink, confidence, reason, selected, status)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for i, op := range ops {
		sel := 0
		if op.Selected {
			sel = 1
		}
		seq := op.Seq
		if seq == 0 {
			seq = i + 1
		}
		if _, err := stmt.Exec(job.ID, seq, op.OpType, op.SrcPath, op.DstPath, op.FileSize, op.Nlink, op.Confidence, op.Reason, sel, "PENDING"); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) ListJobs(limit int) ([]model.Job, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`
		SELECT id, kind, root_path, status, total_ops, applied_ops, estimated_free_mb, created_at, applied_at, rolled_back_at
		FROM jobs ORDER BY created_at DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Job
	for rows.Next() {
		var j model.Job
		var appliedAt, rolledAt sql.NullTime
		if err := rows.Scan(&j.ID, &j.Kind, &j.RootPath, &j.Status, &j.TotalOps, &j.AppliedOps, &j.EstimatedFreeMB, &j.CreatedAt, &appliedAt, &rolledAt); err != nil {
			return nil, err
		}
		if appliedAt.Valid {
			t := appliedAt.Time
			j.AppliedAt = &t
		}
		if rolledAt.Valid {
			t := rolledAt.Time
			j.RolledBackAt = &t
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) GetJob(id string) (*model.Job, []model.Operation, error) {
	var j model.Job
	var appliedAt, rolledAt sql.NullTime
	err := s.db.QueryRow(`
		SELECT id, kind, root_path, status, total_ops, applied_ops, estimated_free_mb, created_at, applied_at, rolled_back_at
		FROM jobs WHERE id = ?
	`, id).Scan(&j.ID, &j.Kind, &j.RootPath, &j.Status, &j.TotalOps, &j.AppliedOps, &j.EstimatedFreeMB, &j.CreatedAt, &appliedAt, &rolledAt)
	if err != nil {
		return nil, nil, err
	}
	if appliedAt.Valid {
		t := appliedAt.Time
		j.AppliedAt = &t
	}
	if rolledAt.Valid {
		t := rolledAt.Time
		j.RolledBackAt = &t
	}

	rows, err := s.db.Query(`
		SELECT id, job_id, seq, op_type, src_path, dst_path, file_size, nlink, confidence, reason, selected, status, error_msg, executed_at
		FROM operations WHERE job_id = ? ORDER BY seq ASC
	`, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var ops []model.Operation
	for rows.Next() {
		var op model.Operation
		var sel int
		var execAt sql.NullTime
		if err := rows.Scan(&op.ID, &op.JobID, &op.Seq, &op.OpType, &op.SrcPath, &op.DstPath, &op.FileSize, &op.Nlink, &op.Confidence, &op.Reason, &sel, &op.Status, &op.ErrorMsg, &execAt); err != nil {
			return nil, nil, err
		}
		op.Selected = sel == 1
		if execAt.Valid {
			t := execAt.Time
			op.ExecutedAt = &t
		}
		ops = append(ops, op)
	}
	return &j, ops, rows.Err()
}

type OpPatch struct {
	ID       int64   `json:"id"`
	Selected *bool   `json:"selected,omitempty"`
	DstPath  *string `json:"dst_path,omitempty"`
}

func (s *Store) PatchOperations(jobID string, patches []OpPatch) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, p := range patches {
		if p.Selected != nil {
			sel := 0
			if *p.Selected {
				sel = 1
			}
			if _, err := tx.Exec(`UPDATE operations SET selected = ? WHERE id = ? AND job_id = ? AND status = 'PENDING'`, sel, p.ID, jobID); err != nil {
				return err
			}
		}
		if p.DstPath != nil && *p.DstPath != "" {
			if _, err := tx.Exec(`UPDATE operations SET dst_path = ? WHERE id = ? AND job_id = ? AND status = 'PENDING'`, *p.DstPath, p.ID, jobID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) UpdateOperationStatus(opID int64, status, errMsg string) error {
	_, err := s.db.Exec(`UPDATE operations SET status = ?, error_msg = ?, executed_at = ? WHERE id = ?`, status, errMsg, time.Now().UTC(), opID)
	return err
}

func (s *Store) UpdateJobStatus(jobID, status string, appliedOps int, markApplied, markRolledBack bool) error {
	now := time.Now().UTC()
	switch {
	case markApplied:
		_, err := s.db.Exec(`UPDATE jobs SET status = ?, applied_ops = ?, applied_at = ? WHERE id = ?`, status, appliedOps, now, jobID)
		return err
	case markRolledBack:
		_, err := s.db.Exec(`UPDATE jobs SET status = ?, rolled_back_at = ? WHERE id = ?`, status, now, jobID)
		return err
	default:
		_, err := s.db.Exec(`UPDATE jobs SET status = ?, applied_ops = ? WHERE id = ?`, status, appliedOps, jobID)
		return err
	}
}

func (s *Store) GetCachedMedia(fingerprint string) (*model.ParsedMedia, bool) {
	var raw string
	if err := s.db.QueryRow(`SELECT raw_json FROM media_cache WHERE fingerprint = ?`, fingerprint).Scan(&raw); err != nil {
		return nil, false
	}
	var pm model.ParsedMedia
	if err := json.Unmarshal([]byte(raw), &pm); err != nil {
		return nil, false
	}
	return &pm, true
}

func (s *Store) PutCachedMedia(fingerprint string, pm model.ParsedMedia) error {
	raw, err := json.Marshal(pm)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO media_cache(fingerprint, canonical_zh, canonical_orig, release_year, media_type, tmdb_id, douban_id, season, episode, confidence, raw_json, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(fingerprint) DO UPDATE SET
			canonical_zh=excluded.canonical_zh, canonical_orig=excluded.canonical_orig, release_year=excluded.release_year,
			media_type=excluded.media_type, tmdb_id=excluded.tmdb_id, douban_id=excluded.douban_id,
			season=excluded.season, episode=excluded.episode, confidence=excluded.confidence,
			raw_json=excluded.raw_json, updated_at=CURRENT_TIMESTAMP
	`, fingerprint, pm.CanonicalZH, pm.CanonicalOrig, pm.ReleaseYear, pm.MediaType, pm.TMDBID, pm.DoubanID, pm.Season, pm.Episode, pm.Confidence, string(raw))
	return err
}
