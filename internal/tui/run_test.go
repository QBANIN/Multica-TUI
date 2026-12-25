package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestApplyClientWiresDeleteIssue(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.EscapedPath()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	m := newModel(nil, srv.URL, newStyles(false), false)
	m, _ = m.applyClient(config.Config{ServerURL: srv.URL, Token: "tok"})
	if m.deleteIssue == nil {
		t.Fatal("applyClient did not wire deleteIssue")
	}
	if err := m.deleteIssue(context.Background(), "1"); err != nil {
		t.Fatalf("deleteIssue: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/api/issues/1" {
		t.Errorf("delete = %s %s", gotMethod, gotPath)
	}
}
