// Package notify sends freedesktop desktop notifications over D-Bus.
// One interface serves GNOME and Plasma/KDE; desktop differences are
// the daemon's job.
package notify

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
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

// dbusTimeout bounds every D-Bus round trip.
var dbusTimeout = 2 * time.Second

// connHolder lets a timeout close the in-flight connection: godbus
// Call(..., 0, ...) ignores the returned error otherwise and the
// goroutine + Conn leak until the daemon answers (PRIV-356).
type connHolder struct {
	mu sync.Mutex
	c  *dbus.Conn
}

func (h *connHolder) set(c *dbus.Conn) { h.mu.Lock(); h.c = c; h.mu.Unlock() }
func (h *connHolder) close() {
	h.mu.Lock()
	if h.c != nil {
		h.c.Close()
		h.c = nil
	}
	h.mu.Unlock()
}

func bounded[T any](d time.Duration, fn func(ctx context.Context, h *connHolder) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	h := &connHolder{}
	type res struct {
		v   T
		err error
	}
	done := make(chan res, 1)
	go func() {
		v, err := fn(ctx, h)
		h.close()
		done <- res{v, err}
	}()
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		h.close() // unblocks CallWithContext; goroutine exits on ctx
		var zero T
		return zero, errors.New("dbus timeout")
	}
}

func (DBusBackend) HasOwner() bool {
	ok, err := bounded(dbusTimeout, func(ctx context.Context, h *connHolder) (bool, error) {
		c, err := connect()
		if err != nil {
			return false, err
		}
		h.set(c)
		var v bool
		if err := c.Object("org.freedesktop.DBus", "/org/freedesktop/DBus").CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, "org.freedesktop.Notifications").Store(&v); err != nil {
			return false, err
		}
		return v, nil
	})
	return err == nil && ok
}

func (DBusBackend) Notify(summary, body string, urgency byte) error {
	_, err := bounded(dbusTimeout, func(ctx context.Context, h *connHolder) (struct{}, error) {
		c, err := connect()
		if err != nil {
			return struct{}{}, err
		}
		h.set(c)
		hints := map[string]dbus.Variant{
			"urgency":   dbus.MakeVariant(urgency),
			"transient": dbus.MakeVariant(false),
		}
		err = c.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").
			CallWithContext(ctx, "org.freedesktop.Notifications.Notify", 0,
				"Multica TUI", uint32(0), "multicatui", summary, body,
				[]string{}, hints, int32(-1)).Err
		return struct{}{}, err
	})
	return err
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
