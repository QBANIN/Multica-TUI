package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestWakeupsCRUD(t *testing.T) {
	var lastMethod, lastPath string
	var lastBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		lastMethod, lastPath = r.Method, r.URL.Path
		lastBody, _ = readAll(r)
		switch {
		case r.Method == http.MethodGet && lastPath == "/api/issues/1/wakeups":
			_, _ = w.Write([]byte(`[{"id":"w1","issue_id":"1","agent_id":"a1","instruction":"hi","kind":"every","mode":"once","event_types":[],"interval_seconds":60,"enabled":true,"revision":3}]`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"id":"s1","revision":1,"rule":"child_done","enabled":true,"instruction":"go","timing":"closed"}]`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, testCfg())
	ctx := context.Background()
	ws, err := c.ListIssueWakeups(ctx, "1")
	if err != nil || len(ws) != 1 || ws[0].Kind != "every" || ws[0].revision() != 3 {
		t.Fatalf("wakeups=%+v err=%v", ws, err)
	}
	sys, err := c.ListIssueSystemWakeups(ctx, "1")
	if err != nil || len(sys) != 1 || sys[0].Rule != "child_done" {
		t.Fatalf("system=%+v err=%v", sys, err)
	}
	iv := 60
	if err := c.CreateIssueWakeup(ctx, "1", IssueWakeupInput{AgentID: "a1", Instruction: "hi", Kind: "every", IntervalSeconds: &iv}); err != nil || lastMethod != http.MethodPost || lastPath != "/api/issues/1/wakeups" {
		t.Fatalf("create err=%v %s %s", err, lastMethod, lastPath)
	}
	if err := c.EnableIssueWakeup(ctx, "1", "w1", 3); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(lastBody, &body)
	if body["revision"] != float64(3) {
		t.Errorf("enable body=%v", body)
	}
	cases := []struct {
		name string
		fn   func() error
		want string
	}{
		{"disable", func() error { return c.DisableIssueWakeup(ctx, "1", "w1") }, "/api/issues/1/wakeups/w1/disable"},
		{"restore", func() error { return c.RestoreIssueWakeup(ctx, "1", "w1", 3) }, "/api/issues/1/wakeups/w1/restore"},
		{"trigger", func() error { return c.TriggerIssueWakeup(ctx, "1", "w1") }, "/api/issues/1/wakeups/w1/trigger"},
		{"delete", func() error { return c.DeleteIssueWakeup(ctx, "1", "w1") }, "/api/issues/1/wakeups/w1"},
	}
	for _, tc := range cases {
		if err := tc.fn(); err != nil || lastPath != tc.want {
			t.Errorf("%s err=%v path=%s want %s", tc.name, err, lastPath, tc.want)
		}
	}
	if err := c.EditIssueWakeupInstruction(ctx, "1", "w1", "new", "hi", 3); err != nil || lastMethod != http.MethodPatch {
		t.Fatalf("edit err=%v %s", err, lastMethod)
	}
	_ = json.Unmarshal(lastBody, &body)
	if body["expected_instruction"] != "hi" || body["instruction"] != "new" {
		t.Errorf("edit body=%v", body)
	}
	en := false
	if err := c.UpdateIssueSystemWakeup(ctx, "1", "child_done", SystemWakeupInput{Enabled: &en}); err != nil || lastMethod != http.MethodPut || lastPath != "/api/issues/1/system-wakeups/child_done" {
		t.Fatalf("system update err=%v %s %s", err, lastMethod, lastPath)
	}
}
