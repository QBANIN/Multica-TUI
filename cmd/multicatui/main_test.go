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
