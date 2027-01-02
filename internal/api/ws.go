package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Event is one server broadcast frame: {"type":..., "payload":...,
// "actor_id":..., "actor_type":...} (packages/core/api/ws-client.ts).
type Event struct {
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	ActorID   string          `json:"actor_id"`
	ActorType string          `json:"actor_type"`
}

// RealtimeClient holds one /ws connection. Events() blocks until the next
// event or the connection dies; Reconnect re-dials with backoff.
type RealtimeClient struct {
	base  string
	token string
	conn  *websocket.Conn
}

func NewRealtime(base, token string) *RealtimeClient {
	return &RealtimeClient{base: strings.TrimRight(base, "/"), token: token}
}

func (c *RealtimeClient) wsURL() string {
	u := c.base
	if strings.HasPrefix(u, "http://") {
		u = "ws://" + strings.TrimPrefix(u, "http://")
	} else if strings.HasPrefix(u, "https://") {
		u = "wss://" + strings.TrimPrefix(u, "https://")
	}
	return u + "/ws"
}

func (c *RealtimeClient) Connect(ctx context.Context) error {
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := d.DialContext(ctx, c.wsURL(), nil)
	if err != nil {
		return fmt.Errorf("ws dial: %w", err)
	}
	c.conn = conn
	if err := conn.WriteJSON(map[string]any{"type": "auth", "payload": map[string]string{"token": c.token}}); err != nil {
		conn.Close()
		return fmt.Errorf("ws auth: %w", err)
	}
	_, raw, err := conn.ReadMessage()
	if err != nil {
		conn.Close()
		return fmt.Errorf("ws auth_ack: %w", err)
	}
	var ack struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &ack) != nil || ack.Type != "auth_ack" {
		conn.Close()
		return fmt.Errorf("ws: expected auth_ack, got %s", string(raw))
	}
	return nil
}

// Events reads the next event. Returns io.EOF-style error on close.
func (c *RealtimeClient) Events() (Event, error) {
	if c.conn == nil {
		return Event{}, fmt.Errorf("ws: not connected")
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	_, raw, err := c.conn.ReadMessage()
	if err != nil {
		return Event{}, err
	}
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		return Event{}, fmt.Errorf("ws event: %w", err)
	}
	if ev.Type == "" {
		return Event{}, fmt.Errorf("ws event without type: %s", string(raw))
	}
	return ev, nil
}

func (c *RealtimeClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// NextWSQuery parses a base URL for tests.
func NextWSQuery(u string) string { return url.QueryEscape(u) }
