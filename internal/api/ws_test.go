package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/websocket"
)

func TestRealtimeAuthAndEvent(t *testing.T) {
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, raw, _ := conn.ReadMessage()
		if !containsBytes(raw, "secret") {
			t.Errorf("auth frame: %s", raw)
		}
		conn.WriteJSON(map[string]string{"type": "auth_ack"})
		conn.WriteJSON(map[string]any{"type": "issue_updated", "payload": map[string]string{"id": "1"}, "actor_id": "u1", "actor_type": "user"})
	}))
	defer srv.Close()
	c := NewRealtime(srv.URL, "secret")
	if err := c.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	ev, err := c.Events()
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != "issue_updated" || ev.ActorID != "u1" || string(ev.Payload) != "{\"id\":\"1\"}" {
		t.Fatalf("event: %+v", ev)
	}
}
