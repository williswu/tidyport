package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/williswu/tidyport/internal/model"
)

const RequestTimeout = 8 * time.Second

type Report struct {
	Title           string  `json:"title"`
	Mode            string  `json:"mode"` // "dry_run" | "apply" | "test"
	JobID           string  `json:"job_id,omitempty"`
	TotalOps        int     `json:"total_ops"`
	RenameCount     int     `json:"rename_count"`
	SubtitleCount   int     `json:"subtitle_count"`
	DupeCount       int     `json:"dupe_count"`
	EstimatedFreeMB float64 `json:"estimated_free_mb"`
	Summary         string  `json:"summary,omitempty"`
}

func BuildReportFromOps(mode, jobID string, ops []model.Operation, estFreeMB float64) Report {
	r := Report{
		Mode:            mode,
		JobID:           jobID,
		TotalOps:        len(ops),
		EstimatedFreeMB: estFreeMB,
	}
	for _, op := range ops {
		switch op.OpType {
		case "RENAME_VID":
			r.RenameCount++
		case "RESCUE_SUB":
			r.SubtitleCount++
		case "QUARANTINE_DUPE", "QUARANTINE_DIR":
			r.DupeCount++
		}
	}
	if mode == "apply" {
		r.Title = "TidyPort · 静港 整理完成战报"
	} else {
		r.Title = "TidyPort · 静港 巡检体检战报"
	}
	return r
}

func FormatReportText(r Report) string {
	if r.Summary != "" && r.Mode == "test" {
		return fmt.Sprintf("【%s】\n%s", r.Title, r.Summary)
	}
	actionVerb := "待整理"
	spaceLabel := "预计释放"
	if r.Mode == "apply" {
		actionVerb = "已整理"
		spaceLabel = "已释放/隔离"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("【%s】", r.Title))
	if r.JobID != "" {
		b.WriteString(fmt.Sprintf("\n任务编号：%s", r.JobID))
	}
	b.WriteString(fmt.Sprintf("\n• %s操作：%d 项（影视重命名 %d｜字幕抢救 %d｜重复隔离 %d）",
		actionVerb, r.TotalOps, r.RenameCount, r.SubtitleCount, r.DupeCount))
	b.WriteString(fmt.Sprintf("\n• %s空间：%.1f MB", spaceLabel, r.EstimatedFreeMB))
	if r.Summary != "" {
		b.WriteString("\n• 说明：" + r.Summary)
	}
	return b.String()
}

// BuildPayload builds the target URL and JSON body for the configured webhook type.
func BuildPayload(webhookType, webhookURL, chatID string, r Report) (string, []byte, error) {
	wType := strings.TrimSpace(strings.ToLower(webhookType))
	wURL := strings.TrimSpace(webhookURL)
	if wType == "" || wURL == "" {
		return "", nil, fmt.Errorf("webhook type or url is empty")
	}

	text := FormatReportText(r)
	var payload any
	switch wType {
	case "wecom", "dingtalk":
		payload = map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": text},
		}
	case "feishu":
		payload = map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": text},
		}
	case "telegram":
		if !strings.HasPrefix(wURL, "http://") && !strings.HasPrefix(wURL, "https://") {
			wURL = fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", wURL)
		}
		if strings.TrimSpace(chatID) == "" {
			return "", nil, fmt.Errorf("telegram chat_id is required")
		}
		payload = map[string]any{
			"chat_id": strings.TrimSpace(chatID),
			"text":    text,
		}
	case "generic":
		payload = map[string]any{
			"event":  "tidyport_report",
			"text":   text,
			"report": r,
		}
	default:
		return "", nil, fmt.Errorf("unsupported webhook_type: %s", webhookType)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, err
	}
	return wURL, body, nil
}

// SendWebhook sends a report to the configured webhook endpoint.
func SendWebhook(ctx context.Context, webhookType, webhookURL, chatID string, r Report) error {
	targetURL, body, err := BuildPayload(webhookType, webhookURL, chatID, r)
	if err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	client := &http.Client{Timeout: RequestTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
