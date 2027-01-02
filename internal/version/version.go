// Package version holds build information injected at link time, e.g.
//
//	go build -ldflags "-X github.com/QBANIN/multicatui/internal/version.Version=v1.2.3"
package version

import "fmt"

// Build defaults; release builds override them via -ldflags.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// Info returns a single-line version summary.
func Info() string {
	return fmt.Sprintf("multicatui %s (commit %s, built %s)", Version, Commit, Date)
}

// Short returns "version commit" with the commit truncated to 7
// chars, for the always-visible TUI header.
func Short() string {
	commit := Commit
	if len(commit) > 7 {
		commit = commit[:7]
	}
	return Version + " " + commit
}
