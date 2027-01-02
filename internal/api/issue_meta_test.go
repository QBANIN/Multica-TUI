package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestUpdateIssueDatesAndStage(t *testing.T) {
	var gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/issues/9" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		b, _ := readBody(r)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"9","start_date":"2026-01-02","due_date":"2026-02-03","stage":2}`))
	}, config.Config{Token: "tok"})
	start, due := "2026-01-02", "2026-02-03"
	stage := 2
	iss, err := c.UpdateIssue(context.Background(), "9", "todo", "high", nil, "", &start, &due, &stage)
	if err != nil || iss.Stage == nil || *iss.Stage != 2 || iss.StartDate == nil || *iss.StartDate != "2026-01-02" {
		t.Fatalf("UpdateIssue() = %+v, err %v", iss, err)
	}
	for _, want := range []string{`"start_date":"2026-01-02"`, `"due_date":"2026-02-03"`, `"stage":2`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("body = %s, want %s", gotBody, want)
		}
	}
	// Nil dates/stage send explicit nulls (clear).
	_, err = c.UpdateIssue(context.Background(), "9", "todo", "high", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("UpdateIssue(nil) err: %v", err)
	}
	for _, want := range []string{`"start_date":null`, `"due_date":null`, `"stage":null`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("body = %s, want %s", gotBody, want)
		}
	}
}

func TestLabelsCatalogAndSetIssueLabelsDiff(t *testing.T) {
	var calls []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/labels":
			if !strings.Contains(r.URL.RawQuery, "resource_type=issue") {
				t.Errorf("labels query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"labels":[{"id":"l1","name":"bug","color":"#f00"},{"id":"l2","name":"ui","color":"#00f"}],"total":2}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/issues/1/labels":
			_, _ = w.Write([]byte(`{"labels":[{"id":"l1","name":"bug","color":"#f00"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/issues/1/labels":
			b, _ := readBody(r)
			calls = append(calls, "POST "+string(b))
			_, _ = w.Write([]byte(`{"labels":[{"id":"l1","name":"bug"},{"id":"l2","name":"ui"}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/issues/1/labels/l1":
			calls = append(calls, "DELETE l1")
			_, _ = w.Write([]byte(`{"labels":[]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	labels, err := c.ListLabels(context.Background(), "issue")
	if err != nil || len(labels) != 2 || labels[1].Name != "ui" {
		t.Fatalf("ListLabels() = %+v, err %v", labels, err)
	}
	got, err := c.SetIssueLabels(context.Background(), "1", []string{"l1", "l2"})
	if err != nil || len(got) != 2 {
		t.Fatalf("SetIssueLabels(add) = %+v, err %v", got, err)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], `"label_id":"l2"`) {
		t.Errorf("add calls = %v, want only POST l2", calls)
	}
	calls = nil
	if _, err := c.SetIssueLabels(context.Background(), "1", nil); err != nil {
		t.Fatalf("SetIssueLabels(clear) err: %v", err)
	}
	if len(calls) != 1 || calls[0] != "DELETE l1" {
		t.Errorf("clear calls = %v, want only DELETE l1", calls)
	}
}

func TestPropertiesCatalogAndSetUnset(t *testing.T) {
	var gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/properties":
			_, _ = w.Write([]byte(`{"properties":[{"id":"p1","name":"Effort","type":"number"},{"id":"p2","name":"Team","type":"select","config":{"options":[{"id":"o1","name":"Core"}]}}],"total":2}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/issues/1/properties/p1":
			b, _ := readBody(r)
			gotBody = string(b)
			_, _ = w.Write([]byte(`{"properties":{"p1":3}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/issues/1/properties/p1":
			_, _ = w.Write([]byte(`{"properties":{}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	props, err := c.ListProperties(context.Background(), false)
	if err != nil || len(props) != 2 || props[1].Config.Options[0].ID != "o1" {
		t.Fatalf("ListProperties() = %+v, err %v", props, err)
	}
	vals, err := c.SetIssueProperty(context.Background(), "1", "p1", float64(3))
	if err != nil || vals["p1"] != float64(3) || gotBody != `{"value":3}` {
		t.Fatalf("SetIssueProperty() = %v body=%s err %v", vals, gotBody, err)
	}
	if _, err := c.UnsetIssueProperty(context.Background(), "1", "p1"); err != nil {
		t.Fatalf("UnsetIssueProperty() err: %v", err)
	}
}
