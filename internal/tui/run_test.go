package tui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestStartupGateErr(t *testing.T) {
	valid := config.Config{ServerURL: "https://x.example", Token: "tok"}
	badTimeout := func(func(string) string) (time.Duration, error) { return 0, errors.New("bad timeout") }
	goodTimeout := func(func(string) string) (time.Duration, error) { return time.Second, nil }
	if err := startupGateErr(valid, nil, badTimeout); err == nil {
		t.Error("bad MULTICA_HTTP_TIMEOUT should gate")
	}
	if err := startupGateErr(valid, nil, goodTimeout); err != nil {
		t.Errorf("good timeout: %v", err)
	}
	if err := startupGateErr(config.Config{}, nil, badTimeout); err != nil {
		t.Errorf("invalid config already gates: %v", err)
	}
	if err := startupGateErr(valid, errors.New("load"), badTimeout); err.Error() != "load" {
		t.Errorf("load error wins: %v", err)
	}
}
