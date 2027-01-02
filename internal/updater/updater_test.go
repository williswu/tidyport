package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/williswu/tidyport/internal/db"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"0.1.1", "0.1.0-mvp", true},
		{"v0.2.0", "0.1.0-mvp", true},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.1.0-mvp", false},
		{"0.1.0-mvp", "0.1.0-mvp", false},
		{"0.0.9", "0.1.0", false},
		{"", "0.1.0", false},
		{"invalid", "0.1.0", false},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestIsDisabledByEnv(t *testing.T) {
	t.Setenv("TIDYPORT_NO_UPDATE_CHECK", "")
	t.Setenv("TIDYPORT_NO_TELEMETRY", "")
	if IsDisabledByEnv() {
		t.Fatal("expected IsDisabledByEnv false when env vars unset")
	}

	t.Setenv("TIDYPORT_NO_UPDATE_CHECK", "1")
	if !IsDisabledByEnv() {
		t.Fatal("expected IsDisabledByEnv true when TIDYPORT_NO_UPDATE_CHECK=1")
	}

	t.Setenv("TIDYPORT_NO_UPDATE_CHECK", "")
	t.Setenv("TIDYPORT_NO_TELEMETRY", "true")
	if !IsDisabledByEnv() {
		t.Fatal("expected IsDisabledByEnv true when TIDYPORT_NO_TELEMETRY=true")
	}
}

func TestCheckNowSuccessAndOptOut(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	wantID, err := store.GetOrCreateInstanceID()
	if err != nil || wantID == "" {
		t.Fatalf("GetOrCreateInstanceID failed: %v", err)
	}

	var hits atomic.Int32
	var gotV, gotArch, gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		q := r.URL.Query()
		gotV = q.Get("v")
		gotArch = q.Get("arch")
		gotID = q.Get("id")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ReleaseInfo{
			Latest: "0.1.1",
			URL:    "https://github.com/williswu/tidyport/releases/tag/v0.1.1",
			Notes:  "Bug fixes",
		})
	}))
	defer srv.Close()

	t.Setenv("TIDYPORT_NO_UPDATE_CHECK", "")
	t.Setenv("TIDYPORT_NO_TELEMETRY", "")

	chk := NewCheckerWithURL(store, "0.1.0-mvp", srv.URL)
	st := chk.CheckNow(context.Background())

	if hits.Load() != 1 {
		t.Fatalf("expected 1 request, got %d", hits.Load())
	}
	if gotV != "0.1.0-mvp" || gotArch != runtime.GOARCH || gotID != wantID {
		t.Fatalf("unexpected query params: v=%q arch=%q id=%q (want id=%q)", gotV, gotArch, gotID, wantID)
	}
	if !st.UpdateAvailable || st.LatestVersion != "0.1.1" || st.ReleaseURL == "" {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Disable via DB setting -> should not make any HTTP request
	if err := store.SetUpdateCheckEnabled(false); err != nil {
		t.Fatalf("SetUpdateCheckEnabled: %v", err)
	}
	st = chk.CheckNow(context.Background())
	if hits.Load() != 1 {
		t.Fatalf("expected no additional request when disabled in DB, got %d", hits.Load())
	}
	if st.Enabled || st.UpdateAvailable {
		t.Fatalf("expected disabled status, got %+v", st)
	}

	// Re-enable in DB, disable via env var -> should not make any HTTP request
	if err := store.SetUpdateCheckEnabled(true); err != nil {
		t.Fatalf("SetUpdateCheckEnabled: %v", err)
	}
	t.Setenv("TIDYPORT_NO_UPDATE_CHECK", "1")
	st = chk.CheckNow(context.Background())
	if hits.Load() != 1 {
		t.Fatalf("expected no additional request when disabled by env, got %d", hits.Load())
	}
	if st.Enabled || !st.DisabledByEnv || st.UpdateAvailable {
		t.Fatalf("expected env-disabled status, got %+v", st)
	}
}

func TestCheckNowIgnoresErrorsSilently(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("not-json"))
	}))
	defer srv.Close()

	chk := NewCheckerWithURL(store, "0.1.0-mvp", srv.URL)
	chk.httpClient.Timeout = 200 * time.Millisecond
	st := chk.CheckNow(context.Background())
	if st.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false on 500 error, got %+v", st)
	}

	// Closed server (network error)
	srv.Close()
	st = chk.CheckNow(context.Background())
	if st.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false on network error, got %+v", st)
	}
}
