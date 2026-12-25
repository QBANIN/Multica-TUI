package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestGetMeListMyIssuesListInbox(t *testing.T) {
	var issuesQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			w.Write([]byte(`{"id":"u1","name":"Qba","email":"q@e"}`))
		case "/api/issues":
			issuesQuery = r.URL.RawQuery
			w.Write([]byte(`[{"id":"1","identifier":"PRIV-1","title":"Mine","status":"todo","assignee_id":"u1"}]`))
		case "/api/inbox/":
			w.Write([]byte(`[{"id":"n1","type":"new_comment","title":"Comment","read":false}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := New(config.Config{ServerURL: srv.URL, Token: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	me, err := c.GetMe(ctx)
	if err != nil || me.ID != "u1" {
		t.Fatalf("GetMe=%+v %v", me, err)
	}
	iss, err := c.ListMyIssues(ctx, 0)
	if err != nil || len(iss) != 1 || iss[0].Title != "Mine" {
		t.Fatalf("ListMyIssues=%+v %v", iss, err)
	}
	if issuesQuery != "limit=100&assignee_id=u1&assignee_types=member" {
		t.Fatalf("query=%q", issuesQuery)
	}
	in, err := c.ListInbox(ctx)
	if err != nil || len(in) != 1 || in[0].Title != "Comment" || in[0].Read {
		t.Fatalf("ListInbox=%+v %v", in, err)
	}
}
