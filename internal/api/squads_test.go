package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSquadsEndpoints(t *testing.T) {
	var got []string
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/squads":
			_, _ = w.Write([]byte(`{"squad":{"id":"s2","name":"New","leader_id":"a1","handoff_mode":"leader"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/squads/s1":
			_, _ = w.Write([]byte(`{"id":"s1","name":"Renamed"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/squads/s1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/squads/s1/members":
			_, _ = w.Write([]byte(`{"id":"m1","squad_id":"s1","member_type":"agent","member_id":"a1","role":"member"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/squads/s1/members":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/api/squads/s1/members/role":
			_, _ = w.Write([]byte(`{"id":"m1","squad_id":"s1","member_type":"agent","member_id":"a1","role":"lead"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	s, err := c.CreateSquad(ctx, CreateSquadRequest{Name: "New", LeaderID: "a1", HandoffMode: "leader"})
	if err != nil || s.ID != "s2" || s.Name != "New" {
		t.Fatalf("CreateSquad = %+v err=%v", s, err)
	}
	if _, err := c.UpdateSquad(ctx, "s1", UpdateSquadRequest{Name: StrPtr("Renamed")}); err != nil {
		t.Fatalf("UpdateSquad err=%v", err)
	}
	if err := c.DeleteSquad(ctx, "s1"); err != nil {
		t.Fatalf("DeleteSquad err=%v", err)
	}
	m, err := c.AddSquadMember(ctx, "s1", AddSquadMemberRequest{MemberType: "agent", MemberID: "a1", Role: "member"})
	if err != nil || m.ID != "m1" {
		t.Fatalf("AddSquadMember = %+v err=%v", m, err)
	}
	if err := c.RemoveSquadMember(ctx, "s1", RemoveSquadMemberRequest{MemberType: "agent", MemberID: "a1"}); err != nil {
		t.Fatalf("RemoveSquadMember err=%v", err)
	}
	m, err = c.UpdateSquadMemberRole(ctx, "s1", UpdateSquadMemberRoleRequest{MemberType: "agent", MemberID: "a1", Role: "lead"})
	if err != nil || m.Role != "lead" {
		t.Fatalf("UpdateSquadMemberRole = %+v err=%v", m, err)
	}
	if len(got) != 6 {
		t.Fatalf("calls = %v bodies=%v", got, bodies)
	}
	if len(bodies) != 6 || !strings.Contains(bodies[0], `"leader_id":"a1"`) || !strings.Contains(bodies[5], `"role":"lead"`) {
		t.Fatalf("bodies = %v", bodies)
	}
}
