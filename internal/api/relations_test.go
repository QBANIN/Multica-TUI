package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func testCfg() config.Config                  { return config.Config{Token: "tok"} }
func readAll(r *http.Request) ([]byte, error) { return io.ReadAll(r.Body) }

func TestRelationsChildrenDuplicatesTasks(t *testing.T) {
	var lastMethod, lastPath string
	var lastBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		lastMethod, lastPath = r.Method, r.URL.Path
		lastBody, _ = readAll(r)
		switch {
		case lastPath == "/api/issues/1/children":
			_, _ = w.Write([]byte(`{"issues":[{"id":"2","identifier":"PRIV-2","title":"Child","status":"todo"}]}`))
		case lastPath == "/api/issues/1/duplicates":
			_, _ = w.Write([]byte(`{"duplicate_of":{"id":"9","identifier":"PRIV-9","title":"Orig","status":"done"},"duplicates":[{"id":"3","identifier":"PRIV-3","title":"Dup","status":"cancelled"}]}`))
		case lastPath == "/api/issues/1/task-runs":
			_, _ = w.Write([]byte(`[{"id":"t1","agent_id":"a1","issue_id":"1","status":"running","created_at":"2026-12-25T00:00:00Z"}]`))
		case lastPath == "/api/issues/1/rerun":
			_, _ = w.Write([]byte(`{"id":"t2","status":"queued"}`))
		case lastPath == "/api/issues/1/tasks/t1/cancel":
			_, _ = w.Write([]byte(`{"id":"t1","status":"cancelled"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"1","title":"One"}`))
		}
	}, testCfg())
	ctx := context.Background()
	kids, err := c.ListChildIssues(ctx, "1")
	if err != nil || len(kids) != 1 || kids[0].Identifier != "PRIV-2" {
		t.Fatalf("children=%v err=%v", kids, err)
	}
	d, err := c.ListIssueDuplicates(ctx, "1")
	if err != nil || d.DuplicateOf == nil || d.DuplicateOf.Identifier != "PRIV-9" || len(d.Duplicates) != 1 {
		t.Fatalf("dups=%+v err=%v", d, err)
	}
	tasks, err := c.ListIssueTasks(ctx, "1")
	if err != nil || len(tasks) != 1 || tasks[0].Status != "running" {
		t.Fatalf("tasks=%v err=%v", tasks, err)
	}
	if _, err := c.RerunIssue(ctx, "1", "t1"); err != nil || lastMethod != http.MethodPost {
		t.Fatalf("rerun err=%v method=%s", err, lastMethod)
	}
	var body map[string]any
	_ = json.Unmarshal(lastBody, &body)
	if body["task_id"] != "t1" {
		t.Errorf("rerun body=%v", body)
	}
	if _, err := c.CancelTask(ctx, "1", "t1"); err != nil {
		t.Fatalf("cancel err=%v", err)
	}
}

func TestRelationWrites(t *testing.T) {
	var lastMethod, lastPath string
	var lastBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		lastMethod, lastPath = r.Method, r.URL.Path
		lastBody, _ = readAll(r)
		_, _ = w.Write([]byte(`{"id":"1","title":"One"}`))
	}, testCfg())
	ctx := context.Background()
	pid := "9"
	if _, err := c.SetParent(ctx, "1", &pid); err != nil || lastMethod != http.MethodPut || lastPath != "/api/issues/1" {
		t.Fatalf("SetParent err=%v %s %s", err, lastMethod, lastPath)
	}
	var body map[string]any
	_ = json.Unmarshal(lastBody, &body)
	if body["parent_issue_id"] != "9" {
		t.Errorf("body=%v", body)
	}
	if _, err := c.AddBlocker(ctx, "1", "5"); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(lastBody, &body)
	if len(body["blocked_by"].([]any)) != 1 || body["blocked_by"].([]any)[0] != "5" {
		t.Errorf("body=%v", body)
	}
	if _, err := c.AddBlocking(ctx, "1", "6"); err != nil || lastPath != "/api/issues/6" {
		t.Fatalf("AddBlocking path=%s err=%v", lastPath, err)
	}
	if _, err := c.MarkDuplicate(ctx, "1", "7"); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(lastBody, &body)
	if body["duplicate_of_issue_id"] != "7" {
		t.Errorf("body=%v", body)
	}
	if _, err := c.RemoveBlocker(ctx, "1", "5"); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(lastBody, &body)
	if body["remove_blocked_by"].([]any)[0] != "5" {
		t.Errorf("body=%v", body)
	}
}
