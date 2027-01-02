package db

import (
	"regexp"
	"testing"
)

func TestInstanceIDPersistedAndStable(t *testing.T) {
	dir := t.TempDir()
	s1, err := Open(dir)
	if err != nil {
		t.Fatalf("Open 1: %v", err)
	}
	id1, err := s1.GetOrCreateInstanceID()
	if err != nil {
		t.Fatalf("GetOrCreateInstanceID: %v", err)
	}
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidRe.MatchString(id1) {
		t.Fatalf("expected UUID v4, got %q", id1)
	}
	_ = s1.Close()

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open 2: %v", err)
	}
	defer s2.Close()
	id2, err := s2.GetOrCreateInstanceID()
	if err != nil {
		t.Fatalf("GetOrCreateInstanceID 2: %v", err)
	}
	if id1 != id2 {
		t.Fatalf("expected persisted instance_id %q, got %q", id1, id2)
	}
}

func TestUpdateCheckSettingDefaultAndToggle(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	if !s.IsUpdateCheckEnabled() {
		t.Fatal("expected update check enabled by default")
	}
	if err := s.SetUpdateCheckEnabled(false); err != nil {
		t.Fatalf("SetUpdateCheckEnabled(false): %v", err)
	}
	if s.IsUpdateCheckEnabled() {
		t.Fatal("expected update check disabled")
	}
	st := s.LoadSettings("/media", "_quarantine")
	if st.UpdateCheckEnabled {
		t.Fatal("expected LoadSettings UpdateCheckEnabled=false")
	}

	if err := s.SetUpdateCheckEnabled(true); err != nil {
		t.Fatalf("SetUpdateCheckEnabled(true): %v", err)
	}
	if !s.IsUpdateCheckEnabled() {
		t.Fatal("expected update check re-enabled")
	}
}
