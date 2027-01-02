package tui

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Animation driver (PRIV-363, positions 1-7). Own tick driver instead of
// the tarang dependency: tarang targets Bubble Tea v2, this repo pins v1.3.11
// (AGENTS.md). All effects are one-shot (<=600 ms) or ambient <=1 Hz, only
// for running/queued rows; any key, mouse or resize cancels the current
// effect. Final frame under reduced motion / animations_enabled=false is
// the static frame. No tick is scheduled when nothing animates.

// animKind identifies the active one-shot effect.
type animKind int

const (
	animNone      animKind = iota
	animHeader             // position 5: screen-transition header slide (150 ms)
	animBanner             // position 3: error-banner sweep (300 ms)
	animHighlight          // position 4: new-row highlight (250 ms)
	animChat               // position 6: new chat message slide (150 ms)
	animWelcome            // position 7: first-Home typewriter (600 ms)
)

const animStep = 50 * time.Millisecond

// animFrames returns the number of steps for kind (duration / animStep).
func animFrames(kind animKind) int {
	switch kind {
	case animHeader, animChat:
		return 3
	case animBanner:
		return 6
	case animHighlight:
		return 5
	case animWelcome:
		return 12
	}
	return 0
}

// animFrameOr returns the frame for kind, or frames (full) when inactive.
func animFrameOr(a animState, kind animKind, frames int) int {
	if a.kind == kind {
		return a.frame
	}
	return frames
}

type animState struct {
	kind  animKind
	frame int // 1-based step, 0 = not started
	id    string
}

type animTickMsg struct{}
type pulseTickMsg struct{}

// animationsOn reports whether any animation may run: config enabled,
// not dumb, not reduced motion, and at least 40 columns (below that
// everything is static, per spec).
func (m Model) animationsOn() bool {
	return m.animationsEnabled && !m.dumb && !reducedMotion(os.LookupEnv) && m.width >= 40
}

// wideAnim reports whether transitions/one-shots may run: animations on
// and at least 80 columns (below that only loading may animate).
func (m Model) wideAnim() bool { return m.animationsOn() && m.width >= 80 }

// startAnim begins a one-shot effect, returning a tick command. It is a
// no-op when animations are off or the effect needs 80 columns.
func (m Model) startAnim(kind animKind, id string) (Model, tea.Cmd) {
	if !m.wideAnim() {
		return m, nil
	}
	m.anim = animState{kind: kind, frame: 1, id: id}
	return m, tea.Tick(animStep, func(time.Time) tea.Msg { return animTickMsg{} })
}

// stepAnim advances the active effect by one step; returns nil when done.
func (m Model) stepAnim() (Model, tea.Cmd) {
	if m.anim.kind == animNone {
		return m, nil
	}
	if m.anim.frame >= animFrames(m.anim.kind) {
		m.anim = animState{}
		return m, nil
	}
	m.anim.frame++
	return m, tea.Tick(animStep, func(time.Time) tea.Msg { return animTickMsg{} })
}

// cancelAnim stops any active effect (key, mouse or resize).
func (m Model) cancelAnim() Model {
	m.anim = animState{}
	return m
}

// anyActiveRun reports whether a visible run is running or queued, the
// only rows the ambient pulse may animate.
func (m Model) anyActiveRun() bool {
	for _, r := range m.wsRuns {
		if r.Status == "running" || r.Status == "queued" {
			return true
		}
	}
	return false
}

// maybeStartPulse (re)arms the 1 Hz pulse tick when animations are on and
// an active run exists. It does not restart an already-running pulse.
func (m Model) maybeStartPulse() (Model, tea.Cmd) {
	if !m.animationsOn() || !m.anyActiveRun() || m.pulseArmed || (m.currentScreen != ScreenRuns && m.currentScreen != ScreenHome) {
		return m, nil
	}
	m.pulseArmed = true
	return m, tea.Tick(time.Second, func(time.Time) tea.Msg { return pulseTickMsg{} })
}

// stepPulse toggles the ambient pulse phase and re-arms only while an
// active run still exists (no tick when idle).
func (m Model) stepPulse() (Model, tea.Cmd) {
	if !m.animationsOn() || !m.anyActiveRun() {
		m.pulseArmed = false
		return m, nil
	}
	m.pulse = !m.pulse
	return m, tea.Tick(time.Second, func(time.Time) tea.Msg { return pulseTickMsg{} })
}

// revealRunes returns the first frame/final fraction of s (typewriter).
func revealRunes(s string, frame, frames int) string {
	r := []rune(s)
	if frames <= 0 || frame >= frames {
		return s
	}
	n := len(r) * frame / frames
	if n < 1 {
		n = 1
	}
	return string(r[:n])
}

// sweepRunes returns the first frame/final fraction of s padded with
// spaces to the full width (banner sweep).
func sweepRunes(s string, frame, frames int) string {
	r := []rune(s)
	if frames <= 0 || frame >= frames {
		return s
	}
	n := len(r) * frame / frames
	if n < 1 {
		n = 1
	}
	return string(r[:n]) + strings.Repeat(" ", len(r)-n)
}
