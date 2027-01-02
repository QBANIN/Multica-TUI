package notify

import (
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"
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

// TestHasOwnerDeadBusReturnsQuickly: a socket that accepts but
// never answers must not hang HasOwner (godbus Call flag 0 = no
// timeout). Regression for menu 9 (Config) freezing the TUI.
func TestHasOwnerDeadBusReturnsQuickly(t *testing.T) {
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "deadbus.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c // accept, never read or write
		}
	}()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+ln.Addr().String())
	old := dbusTimeout
	dbusTimeout = 200 * time.Millisecond
	defer func() { dbusTimeout = old }()
	start := time.Now()
	if NewDBusBackend().HasOwner() {
		t.Fatal("HasOwner() = true on dead bus")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("HasOwner() took %v, want < 1s", elapsed)
	}
	start = time.Now()
	if err := NewDBusBackend().Notify("s", "b", 1); err == nil {
		t.Fatal("Notify() = nil on dead bus")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Notify() took %v, want < 1s", elapsed)
	}
}
