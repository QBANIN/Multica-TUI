package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestUserPreferencesEndpoints(t *testing.T) {
	var got []string
	var lastBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		lastBody = string(b)
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/me/preferences":
			_, _ = w.Write([]byte(`{"font":"mono","font_size":"large","density":"compact","region":"eu","layout":"board","chat_agents":["a1"],"shortcuts":{"up":"w"}}`))
		case r.Method == "PATCH" && r.URL.Path == "/api/me/preferences":
			_, _ = w.Write([]byte(`{"font":"mono","font_size":"large","density":"compact","region":"eu","layout":"board","chat_agents":["a1"],"shortcuts":{"up":"w"}}`))
		}
	}, config.Config{Token: "t"})
	p, err := c.GetUserPreferences(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Font != "mono" || p.FontSize != "large" || p.Density != "compact" || p.Region != "eu" || p.Layout != "board" {
		t.Fatalf("got %+v", p)
	}
	if len(p.ChatAgents) != 1 || p.ChatAgents[0] != "a1" || p.Shortcuts["up"] != "w" {
		t.Fatalf("agents/shortcuts = %+v", p)
	}
	updated, err := c.UpdateUserPreferences(context.Background(), UserPreferences{Font: "mono", FontSize: "large", Density: "compact", Region: "eu", Layout: "board", ChatAgents: []string{"a1"}, Shortcuts: map[string]string{"up": "w"}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Font != "mono" {
		t.Fatalf("updated %+v", updated)
	}
	if !strings.Contains(lastBody, `"font":"mono"`) || !strings.Contains(lastBody, `"font_size":"large"`) || !strings.Contains(lastBody, `"shortcuts":{"up":"w"}`) {
		t.Fatalf("PATCH body = %s", lastBody)
	}
	want := []string{"GET /api/me/preferences", "PATCH /api/me/preferences"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %v", got)
	}
}
