#!/bin/sh
# One final pty smoke run only (never in a loop). timeout 10s.
set -eu
cd "$(dirname "$0")/.."
if ! command -v tmux >/dev/null 2>&1; then
	echo "smoke: tmux not found, skipping"
	exit 0
fi
go build -o /tmp/multicatui-smoke ./cmd/multicatui
timeout 10 tmux new-session -d -s multicatui-smoke -x 80 -y 24 \
	'HOME=/tmp/smoke-home NO_COLOR= TERM=xterm-256color /tmp/multicatui-smoke; sleep 2'
sleep 2
tmux capture-pane -p -t multicatui-smoke | grep -q Configuration
tmux kill-session -t multicatui-smoke
echo "smoke: Configuration screen rendered"
