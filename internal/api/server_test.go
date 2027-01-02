package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/williswu/tidyport/internal/db"
)

func TestSettingsUpdateCheckToggleAndHealth(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	srv := NewServer(store, t.TempDir(), "_quarantine", []byte("<html></html>"))

	// Default GET /api/v1/settings -> update_check_enabled: true
	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET settings status=%d", rec.Code)
	}
	var getResp struct {
		OK       bool `json:"ok"`
		Settings struct {
			InstanceID         string `json:"instance_id"`
			UpdateCheckEnabled bool   `json:"update_check_enabled"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("decode GET settings: %v", err)
	}
	if !getResp.OK || getResp.Settings.InstanceID == "" || !getResp.Settings.UpdateCheckEnabled {
		t.Fatalf("unexpected GET settings: %+v", getResp)
	}

	// PUT /api/v1/settings with update_check_enabled=false
	body := bytes.NewBufferString(`{"update_check_enabled": false}`)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/settings", body)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT settings status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Verify via GET /api/v1/health
	req = httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET health status=%d", rec.Code)
	}
	var healthResp struct {
		OK     bool `json:"ok"`
		Update struct {
			Enabled bool `json:"enabled"`
		} `json:"update"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &healthResp); err != nil {
		t.Fatalf("decode GET health: %v", err)
	}
	if healthResp.Update.Enabled {
		t.Fatalf("expected update.enabled=false after toggle, got true")
	}
}
