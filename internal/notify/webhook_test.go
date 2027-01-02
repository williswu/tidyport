package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/williswu/tidyport/internal/model"
)

func TestBuildPayloadAllTypes(t *testing.T) {
	ops := []model.Operation{
		{OpType: "RENAME_VID"},
		{OpType: "RENAME_VID"},
		{OpType: "RESCUE_SUB"},
		{OpType: "QUARANTINE_DUPE"},
	}
	rep := BuildReportFromOps("dry_run", "job-123", ops, 1024.5)
	if rep.TotalOps != 4 || rep.RenameCount != 2 || rep.SubtitleCount != 1 || rep.DupeCount != 1 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}

	// WeCom & DingTalk
	for _, wt := range []string{"wecom", "dingtalk"} {
		u, b, err := BuildPayload(wt, "https://example.com/hook", "", rep)
		if err != nil || u != "https://example.com/hook" {
			t.Fatalf("%s BuildPayload failed: u=%q err=%v", wt, u, err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s unmarshal: %v", wt, err)
		}
		if m["msgtype"] != "text" {
			t.Fatalf("%s expected msgtype=text, got %v", wt, m["msgtype"])
		}
	}

	// Feishu
	_, b, err := BuildPayload("feishu", "https://open.feishu.cn/hook", "", rep)
	if err != nil {
		t.Fatalf("feishu BuildPayload: %v", err)
	}
	if !strings.Contains(string(b), `"msg_type":"text"`) {
		t.Fatalf("feishu unexpected payload: %s", string(b))
	}

	// Telegram with raw token
	u, b, err := BuildPayload("telegram", "12345:TEST_TOKEN", "-100999", rep)
	if err != nil {
		t.Fatalf("telegram BuildPayload: %v", err)
	}
	if u != "https://api.telegram.org/bot12345:TEST_TOKEN/sendMessage" {
		t.Fatalf("telegram url mismatch: %s", u)
	}
	if !strings.Contains(string(b), `"chat_id":"-100999"`) {
		t.Fatalf("telegram payload missing chat_id: %s", string(b))
	}

	// Generic
	_, b, err = BuildPayload("generic", "https://example.com/generic", "", rep)
	if err != nil || !strings.Contains(string(b), `"event":"tidyport_report"`) {
		t.Fatalf("generic BuildPayload failed: err=%v body=%s", err, string(b))
	}
}

func TestSendWebhookHTTP(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := SendWebhook(context.Background(), "wecom", srv.URL, "", Report{
		Title:   "TidyPort · 静港 测试通知",
		Mode:    "test",
		Summary: "Webhook 连通性测试",
	})
	if err != nil {
		t.Fatalf("SendWebhook failed: %v", err)
	}
	if !strings.Contains(gotBody, "Webhook 连通性测试") {
		t.Fatalf("unexpected webhook body: %s", gotBody)
	}
}
