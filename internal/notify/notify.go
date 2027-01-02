// Package notify sends freedesktop desktop notifications over D-Bus.
// One interface serves GNOME and Plasma/KDE; desktop differences are
// the daemon's job.
package notify

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// Backend abstracts org.freedesktop.Notifications.
type Backend interface {
	HasOwner() bool
	Notify(summary, body string, urgency byte) error
}

type DBusBackend struct{}

func NewDBusBackend() Backend { return DBusBackend{} }

func connect() (*dbus.Conn, error) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil, errors.New("no D-Bus session")
	}
	return dbus.ConnectSessionBus()
}
func (DBusBackend) HasOwner() bool {
	return bounded(dbusTimeout, func() bool {
		c, err := connect()
		if err != nil {
			return false
		}
		defer c.Close()
		call := c.Object("org.freedesktop.DBus", "/org/freedesktop/DBus").Call("org.freedesktop.DBus.NameHasOwner", 0, "org.freedesktop.Notifications")
		var ok bool
		return call.Store(&ok) == nil && ok
	})
}

// dbusTimeout bounds every D-Bus round trip. godbus has no timeouts:
// ConnectSessionBus and Call(..., 0, ...) block until the daemon
// answers, so a set-but-dead DBUS_SESSION_BUS_ADDRESS hangs the caller
// (Update, for HasOwner) forever. bounded runs fn in a goroutine and
// drops the result after d; the goroutine dies when the daemon
// eventually answers.
var dbusTimeout = 2 * time.Second

func bounded[T any](d time.Duration, fn func() T) T {
	done := make(chan T, 1)
	go func() { done <- fn() }()
	select {
	case v := <-done:
		return v
	case <-time.After(d):
		var zero T
		return zero
	}
}

func (DBusBackend) Notify(summary, body string, urgency byte) error {
	done := make(chan error, 1)
	go func() { done <- notifyOnce(summary, body, urgency) }()
	select {
	case err := <-done:
		return err
	case <-time.After(dbusTimeout):
		return errors.New("dbus timeout")
	}
}

func notifyOnce(summary, body string, urgency byte) error {
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	hints := map[string]dbus.Variant{
		"urgency":   dbus.MakeVariant(urgency),
		"transient": dbus.MakeVariant(false),
	}
	return c.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").
		Call("org.freedesktop.Notifications.Notify", 0,
			"Multica TUI", uint32(0), "multicatui", summary, body,
			[]string{}, hints, int32(-1)).Err
}

// FakeBackend records calls for tests.
type FakeBackend struct {
	Owner bool
	Calls [][3]interface{}
	Err   error
}

func (f *FakeBackend) HasOwner() bool { return f.Owner }
func (f *FakeBackend) Notify(summary, body string, urgency byte) error {
	f.Calls = append(f.Calls, [3]interface{}{summary, body, urgency})
	return f.Err
}

// UrgencyByte maps a config urgency name to the D-Bus byte.
func UrgencyByte(u string) byte {
	switch u {
	case "low":
		return 0
	case "critical":
		return 2
	}
	return 1
}

// CapUrgency returns the lower of a and b.
func CapUrgency(a, b byte) byte {
	if a < b {
		return a
	}
	return b
}

// DesktopName derives a display name from XDG_CURRENT_DESKTOP.
func DesktopName(getenv func(string) string) string {
	v := getenv("XDG_CURRENT_DESKTOP")
	if strings.Contains(v, "GNOME") {
		return "GNOME"
	}
	if strings.Contains(v, "KDE") {
		return "Plasma"
	}
	return "desktop unknown"
}

// StatusText renders the daemon status row. hasAddr distinguishes a
// missing D-Bus session from a set address with no daemon owner.
func StatusText(hasOwner bool, desktop string, hasAddr bool) string {
	if hasOwner {
		return "✓ daemon ok (" + desktop + ")"
	}
	if hasAddr {
		return "✗ no daemon (daemon not running)"
	}
	return "✗ no daemon (no D-Bus session)"
}

// FirstLine returns the first line of s, truncated to 120 runes.
func FirstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	r := []rune(s)
	if len(r) > 120 {
		r = r[:120]
	}
	return string(r)
}
