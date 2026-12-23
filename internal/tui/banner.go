package tui

import (
	"errors"
	"fmt"

	"github.com/QBANIN/multicatui/internal/api"
)

// bannerText renders the shared one-line error banner placed directly under
// the header on every screen. hasData reports whether stale data is still
// visible; updatedAt is its (already formatted) last-updated date.
func bannerText(err error, hasData bool, updatedAt string) string {
	if err == nil {
		return ""
	}
	var ae *api.APIError
	if errors.As(err, &ae) {
		switch ae.StatusCode {
		case 401:
			if ae.IsTaskToken {
				return "! Task token expired (mat_…, 401) — this task ended. Re-run with a member token; r will keep failing."
			}
			return "! Session expired — token rejected (401). Check MULTICA_TOKEN / --token, then press r to retry."
		case 404:
			return "! Not found (404). · r retry"
		default:
			if ae.Message != "" {
				return fmt.Sprintf("! %s (%d) · r retry", ae.Message, ae.StatusCode)
			}
			return fmt.Sprintf("! Error (%d) · r retry", ae.StatusCode)
		}
	}
	if hasData {
		if updatedAt != "" {
			return fmt.Sprintf("! Offline — showing last-known data (updated %s). · r retry", updatedAt)
		}
		return "! Offline — showing last-known data. · r retry"
	}
	return "! Offline — no data yet. Press r to retry."
}
