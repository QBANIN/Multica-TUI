package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootNonTTYPrintsUsage(t *testing.T) {
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{})
	// Under `go test` stdout is a pipe, not a char device.
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if !strings.Contains(out.String(), "Usage:") || !strings.Contains(out.String(), "multicatui") {
		t.Errorf("non-TTY root output missing usage:\n%s", out.String())
	}
}
func TestConfigFlagInHelp(t *testing.T) {
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(--help) error: %v", err)
	}
	if !strings.Contains(out.String(), "--config") {
		t.Errorf("--help missing --config:\n%s", out.String())
	}
}

func TestColorFlagsInHelpAndMutuallyExclusive(t *testing.T) {
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(--help) error: %v", err)
	}
	if !strings.Contains(out.String(), "--color") || !strings.Contains(out.String(), "--no-color") {
		t.Errorf("--help missing --color/--no-color:\n%s", out.String())
	}

	cmd = newRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--color", "--no-color"})
	if err := cmd.Execute(); err == nil {
		t.Error("Execute(--color --no-color) should error (mutually exclusive)")
	}
}

func TestVersionSubcommandUnchanged(t *testing.T) {
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(version) error: %v", err)
	}
	if out.Len() == 0 {
		t.Error("version printed nothing")
	}
}
