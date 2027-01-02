package version

import (
	"strings"
	"testing"
)

func TestInfoContainsDefaults(t *testing.T) {
	info := Info()
	for _, want := range []string{"multicatui", "dev", "unknown"} {
		if !strings.Contains(info, want) {
			t.Errorf("Info() = %q, want it to contain %q", info, want)
		}
	}
}

func TestInfoReflectsOverriddenValues(t *testing.T) {
	oldVersion, oldCommit, oldDate := Version, Commit, Date
	defer func() { Version, Commit, Date = oldVersion, oldCommit, oldDate }()

	Version, Commit, Date = "v1.2.3", "abc123", "2026-01-02T00:00:00Z"

	if got, want := Info(), "multicatui v1.2.3 (commit abc123, built 2026-01-02T00:00:00Z)"; got != want {
		t.Errorf("Info() = %q, want %q", got, want)
	}
}

func TestShortTruncatesCommit(t *testing.T) {
	oldVersion, oldCommit := Version, Commit
	defer func() { Version, Commit = oldVersion, oldCommit }()
	Version, Commit = "v1.2.3", "abcdef1234567890"
	if got, want := Short(), "v1.2.3 abcdef1"; got != want {
		t.Errorf("Short() = %q, want %q", got, want)
	}
	Commit = "abc"
	if got, want := Short(), "v1.2.3 abc"; got != want {
		t.Errorf("Short() = %q, want %q", got, want)
	}
}
