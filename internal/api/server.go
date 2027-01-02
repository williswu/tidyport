package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/williswu/tidyport/internal/db"
	"github.com/williswu/tidyport/internal/executor"
	"github.com/williswu/tidyport/internal/model"
	"github.com/williswu/tidyport/internal/notify"
	"github.com/williswu/tidyport/internal/parser"
	"github.com/williswu/tidyport/internal/planner"
	"github.com/williswu/tidyport/internal/scheduler"
	"github.com/williswu/tidyport/internal/updater"
)

const Version = "0.1.0-mvp"

type Server struct {
	store            *db.Store
	engine           *parser.Engine
	runner           *executor.Runner
	updater          *updater.Checker
	sched            *scheduler.Runner
	defaultMediaRoot string
	defaultQuar      string
	indexHTML        []byte
	mux              *http.ServeMux
}

func NewServer(store *db.Store, defaultMediaRoot, defaultQuar string, indexHTML []byte) *Server {
	eng := parser.NewEngine(store)
	execRunner := executor.NewRunner(store)
	s := &Server{
		store:            store,
		engine:           eng,
		runner:           execRunner,
		updater:          updater.NewChecker(store, Version),
		sched:            scheduler.NewRunner(store, eng, execRunner, defaultMediaRoot, defaultQuar),
		defaultMediaRoot: defaultMediaRoot,
		defaultQuar:      defaultQuar,
		indexHTML:        indexHTML,
		mux:              http.NewServeMux(),
	}
	s.routes()
	return s
}

// StartUpdater starts the background update checker after a short delay.
func (s *Server) StartUpdater(ctx context.Context) {
	s.updater.Start(ctx, 3*time.Second)
}

// StartScheduler starts the background incremental inspection scheduler.
func (s *Server) StartScheduler(ctx context.Context) {
	s.sched.Start(ctx)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/api/v1/health", s.handleHealth)
	s.mux.HandleFunc("/api/v1/settings", s.handleSettings)
	s.mux.HandleFunc("/api/v1/webhook/test", s.handleWebhookTest)
	s.mux.HandleFunc("/api/v1/jobs/plan", s.handlePlan)
	s.mux.HandleFunc("/api/v1/jobs", s.handleJobsList)
	s.mux.HandleFunc("/api/v1/jobs/", s.handleJobAction)
	s.mux.HandleFunc("/api/v1/quarantine", s.handleQuarantineList)
	s.mux.HandleFunc("/api/v1/quarantine/", s.handleQuarantineDelete)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(s.indexHTML)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
	_, err := os.Stat(st.MediaRoot)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"app":               "TidyPort · 静港",
		"version":           Version,
		"media_root":        st.MediaRoot,
		"media_root_exists": err == nil,
		"alloc_mb":          float64(ms.Alloc) / (1024 * 1024),
		"sys_mb":            float64(ms.Sys) / (1024 * 1024),
		"goroutines":        runtime.NumGoroutine(),
		"update":            s.updater.Status(),
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
		st.UpdateCheckDisabledByEnv = updater.IsDisabledByEnv()
		// Mask secrets in GET response
		if st.LLMAPIKey != "" {
			st.LLMAPIKey = "***"
		}
		if st.TMDBAPIKey != "" {
			st.TMDBAPIKey = "***"
		}
		if st.WebhookURL != "" {
			st.WebhookURL = "***"
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": st})
	case http.MethodPut:
		var raw struct {
			model.Settings
			UpdateCheckEnabled *bool `json:"update_check_enabled"`
			ScheduleEnabled    *bool `json:"schedule_enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		if err := s.store.SaveSettings(raw.Settings); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if raw.UpdateCheckEnabled != nil {
			if err := s.store.SetUpdateCheckEnabled(*raw.UpdateCheckEnabled); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if raw.ScheduleEnabled != nil || raw.ScheduleIntervalHours > 0 || raw.ScheduleMode != "" {
			cur := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
			en := cur.ScheduleEnabled
			if raw.ScheduleEnabled != nil {
				en = *raw.ScheduleEnabled
			}
			iv := cur.ScheduleIntervalHours
			if raw.ScheduleIntervalHours > 0 {
				iv = raw.ScheduleIntervalHours
			}
			md := cur.ScheduleMode
			if raw.ScheduleMode != "" {
				md = raw.ScheduleMode
			}
			if err := s.store.SetScheduleSettings(en, iv, md); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if raw.WebhookType != "" || raw.WebhookURL != "" || raw.TelegramChatID != "" {
			if err := s.store.SetWebhookSettings(raw.WebhookType, raw.WebhookURL, raw.TelegramChatID); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else if raw.WebhookType == "" && raw.UpdateCheckEnabled == nil && raw.ScheduleEnabled == nil {
			// explicit clear only when webhook_type is explicitly sent as empty in full save
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		RootPath string `json:"root_path"`
		Kind     string `json:"kind"` // "organize_media" | "dedupe_media"
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
	if req.RootPath == "" {
		req.RootPath = st.MediaRoot
	}
	if req.Kind == "" {
		req.Kind = "organize_media"
	}

	job, ops, err := planner.BuildPlan(r.Context(), req.RootPath, req.Kind, st, s.engine)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.CreateJob(job, ops); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, savedOps, _ := s.store.GetJob(job.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job, "operations": savedOps})
}

func (s *Server) handleJobsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	jobs, err := s.store.ListJobs(50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if jobs == nil {
		jobs = []model.Job{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "jobs": jobs})
}

func (s *Server) handleJobAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/jobs/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeErr(w, http.StatusBadRequest, "missing job id")
		return
	}
	jobID := parts[0]

	if len(parts) == 1 && r.Method == http.MethodGet {
		job, ops, err := s.store.GetJob(jobID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job, "operations": ops})
		return
	}

	if len(parts) == 2 {
		switch parts[1] {
		case "operations":
			if r.Method != http.MethodPatch {
				writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			var body struct {
				Patches []db.OpPatch `json:"patches"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := s.store.PatchOperations(jobID, body.Patches); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return

		case "apply":
			if r.Method != http.MethodPost {
				writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			job, err := s.runner.Apply(jobID)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			_, ops, _ := s.store.GetJob(jobID)
			st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
			if st.WebhookType != "" && st.WebhookURL != "" {
				rep := notify.BuildReportFromOps("apply", jobID, ops, job.EstimatedFreeMB)
				go func() {
					_ = notify.SendWebhook(context.Background(), st.WebhookType, st.WebhookURL, st.TelegramChatID, rep)
				}()
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job, "operations": ops})
			return

		case "undo":
			if r.Method != http.MethodPost {
				writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			job, err := s.runner.Undo(jobID)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			_, ops, _ := s.store.GetJob(jobID)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job, "operations": ops})
			return
		}
	}

	writeErr(w, http.StatusNotFound, "unknown job endpoint")
}

func (s *Server) handleQuarantineList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
	batches, err := executor.ListQuarantine(st.MediaRoot, st.QuarantineSubdir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batches": batches})
}

func (s *Server) handleQuarantineDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	jobID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/quarantine/"), "/")
	st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
	if err := executor.PurgeQuarantine(st.MediaRoot, st.QuarantineSubdir, jobID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleWebhookTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		WebhookType    string `json:"webhook_type"`
		WebhookURL     string `json:"webhook_url"`
		TelegramChatID string `json:"telegram_chat_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	st := s.store.LoadSettings(s.defaultMediaRoot, s.defaultQuar)
	wType := strings.TrimSpace(req.WebhookType)
	if wType == "" {
		wType = st.WebhookType
	}
	wURL := strings.TrimSpace(req.WebhookURL)
	if wURL == "" || wURL == "***" {
		wURL = st.WebhookURL
	}
	tgID := strings.TrimSpace(req.TelegramChatID)
	if tgID == "" {
		tgID = st.TelegramChatID
	}

	err := notify.SendWebhook(r.Context(), wType, wURL, tgID, notify.Report{
		Title:   "TidyPort · 静港 测试通知",
		Mode:    "test",
		Summary: "Webhook 战报推送通道配置成功！后续定时巡检或整理完成后将自动发送战报。",
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
