package notify

import (
	"errors"
	"testing"
)

func TestUrgencyAndDesktop(t *testing.T) {
	if UrgencyByte("low") != 0 || UrgencyByte("normal") != 1 || UrgencyByte("critical") != 2 || UrgencyByte("x") != 1 {
		t.Error("urgency byte")
	}
	if CapUrgency(2, 1) != 1 || CapUrgency(0, 1) != 0 {
		t.Error("cap")
	}
	if DesktopName(func(string) string { return "GNOME" }) != "GNOME" ||
		DesktopName(func(string) string { return "KDE" }) != "Plasma" ||
		DesktopName(func(string) string { return "" }) != "desktop unknown" {
		t.Error("desktop")
	}
	if StatusText(true, "GNOME", true) != "✓ daemon ok (GNOME)" || StatusText(false, "GNOME", false) != "✗ no daemon (no D-Bus session)" {
		t.Error("status")
	}
	if FirstLine("a\nb") != "a" {
		t.Error("first line")
	}
}

func TestFakeBackend(t *testing.T) {
	f := &FakeBackend{Owner: true}
	if err := f.Notify("s", "b", 1); err != nil || len(f.Calls) != 1 {
		t.Error("fake notify")
	}
	f.Err = errors.New("boom")
	if f.Notify("s", "b", 1) == nil {
		t.Error("fake err")
	}
}
