package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/williswu/tidyport/internal/db"
)

const (
	DefaultCheckURL = "https://www.szdanchen.cn/api/tidyport/check"
	CheckInterval   = 24 * time.Hour
	RequestTimeout  = 5 * time.Second
)

type ReleaseInfo struct {
	Latest string `json:"latest"`
	URL    string `json:"url"`
	Notes  string `json:"notes,omitempty"`
}

type Status struct {
	Enabled         bool       `json:"enabled"`
	DisabledByEnv   bool       `json:"disabled_by_env"`
	CurrentVersion  string     `json:"current_version"`
	LatestVersion   string     `json:"latest_version,omitempty"`
	UpdateAvailable bool       `json:"update_available"`
	ReleaseURL      string     `json:"url,omitempty"`
	ReleaseNotes    string     `json:"notes,omitempty"`
	CheckedAt       *time.Time `json:"checked_at,omitempty"`
}

type Checker struct {
	store      *db.Store
	version    string
	checkURL   string
	httpClient *http.Client
	mu         sync.RWMutex
	status     Status
}

func NewChecker(store *db.Store, version string) *Checker {
	return NewCheckerWithURL(store, version, DefaultCheckURL)
}

func NewCheckerWithURL(store *db.Store, version, checkURL string) *Checker {
	if checkURL == "" {
		checkURL = DefaultCheckURL
	}
	c := &Checker{
		store:      store,
		version:    version,
		checkURL:   checkURL,
		httpClient: &http.Client{Timeout: RequestTimeout},
	}
	c.status = Status{
		Enabled:        c.isEnabled(),
		DisabledByEnv:  IsDisabledByEnv(),
		CurrentVersion: version,
	}
	return c
}

func isTruthyEnv(key string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// IsDisabledByEnv reports whether update checks are disabled via environment variables.
func IsDisabledByEnv() bool {
	return isTruthyEnv("TIDYPORT_NO_UPDATE_CHECK") || isTruthyEnv("TIDYPORT_NO_TELEMETRY")
}

func (c *Checker) isEnabled() bool {
	if IsDisabledByEnv() {
		return false
	}
	if c.store != nil && !c.store.IsUpdateCheckEnabled() {
		return false
	}
	return true
}

// Start runs an initial delayed check and then checks every 24 hours until ctx is canceled.
func (c *Checker) Start(ctx context.Context, initialDelay time.Duration) {
	go func() {
		if initialDelay > 0 {
			timer := time.NewTimer(initialDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}

		c.CheckNow(ctx)

		ticker := time.NewTicker(CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.CheckNow(ctx)
			}
		}
	}()
}

// Status returns the latest update check status.
func (c *Checker) Status() Status {
	c.mu.RLock()
	st := c.status
	c.mu.RUnlock()

	st.DisabledByEnv = IsDisabledByEnv()
	st.Enabled = c.isEnabled()
	if !st.Enabled {
		st.UpdateAvailable = false
	}
	return st
}

// CheckNow performs a single lightweight update check if enabled.
// Network errors, timeouts, and invalid responses are silently ignored.
func (c *Checker) CheckNow(ctx context.Context) Status {
	disabledByEnv := IsDisabledByEnv()
	enabled := c.isEnabled()
	if !enabled {
		c.mu.Lock()
		c.status.DisabledByEnv = disabledByEnv
		c.status.Enabled = false
		c.status.UpdateAvailable = false
		st := c.status
		c.mu.Unlock()
		return st
	}

	var instanceID string
	if c.store != nil {
		id, err := c.store.GetOrCreateInstanceID()
		if err == nil {
			instanceID = id
		}
	}

	reqURL, err := url.Parse(c.checkURL)
	if err != nil {
		return c.Status()
	}
	q := reqURL.Query()
	q.Set("v", c.version)
	q.Set("arch", runtime.GOARCH)
	q.Set("id", instanceID)
	reqURL.RawQuery = q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return c.Status()
	}
	req.Header.Set("User-Agent", "TidyPort/"+c.version)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return c.Status()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.Status()
	}

	var info ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return c.Status()
	}

	now := time.Now().UTC()
	c.mu.Lock()
	c.status.Enabled = true
	c.status.DisabledByEnv = disabledByEnv
	c.status.CurrentVersion = c.version
	c.status.LatestVersion = strings.TrimSpace(info.Latest)
	c.status.ReleaseURL = strings.TrimSpace(info.URL)
	c.status.ReleaseNotes = strings.TrimSpace(info.Notes)
	c.status.CheckedAt = &now
	c.status.UpdateAvailable = IsNewerVersion(c.status.LatestVersion, c.version)
	st := c.status
	c.mu.Unlock()
	return st
}

func parseSemverCore(v string) ([3]int, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	if v == "" {
		return [3]int{}, false
	}
	parts := strings.Split(v, ".")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// IsNewerVersion reports whether latest is strictly newer than current (major.minor.patch).
func IsNewerVersion(latest, current string) bool {
	lv, okL := parseSemverCore(latest)
	cv, okC := parseSemverCore(current)
	if !okL || !okC {
		return false
	}
	for i := 0; i < 3; i++ {
		if lv[i] > cv[i] {
			return true
		}
		if lv[i] < cv[i] {
			return false
		}
	}
	return false
}
