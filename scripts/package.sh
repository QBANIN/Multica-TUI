#!/bin/sh
# Build the Linux amd64 binary and a Debian/Ubuntu .deb package.
#
# Usage: scripts/package.sh [VERSION] [OUTDIR]
#   VERSION  e.g. v0.1.0 (default: latest git tag, else 0.1.0-dev)
#   OUTDIR   default: dist/
#
# Requires: go, dpkg-deb. The binary is fully static (CGO_ENABLED=0),
# so the .deb needs no runtime dependencies.
set -eu

cd "$(dirname "$0")/.."

VERSION="${1:-${VERSION:-$(git describe --tags --abbrev=0 2>/dev/null || echo 0.1.0-dev)}}"
OUTDIR="${2:-dist}"
PKG="multicatui"
ARCH="amd64"
DEBVERSION="${VERSION#v}" # Debian versions must not start with 'v'

mkdir -p "$OUTDIR"

COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X github.com/QBANIN/multicatui/internal/version.Version=$VERSION -X github.com/QBANIN/multicatui/internal/version.Commit=$COMMIT -X github.com/QBANIN/multicatui/internal/version.Date=$DATE"

echo "Building $PKG $VERSION ($ARCH)..."
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath \
	-ldflags "$LDFLAGS" \
	-o "$OUTDIR/$PKG-linux-$ARCH" ./cmd/multicatui

STAGE="$OUTDIR/.deb-stage"
rm -rf "$STAGE"
mkdir -p "$STAGE/DEBIAN" "$STAGE/usr/bin"
install -m 755 "$OUTDIR/$PKG-linux-$ARCH" "$STAGE/usr/bin/$PKG"

cat > "$STAGE/DEBIAN/control" <<EOF
Package: $PKG
Version: $DEBVERSION
Section: utils
Priority: optional
Architecture: $ARCH
Maintainer: Multica TUI Contributors <jakub@ems.house>
Description: Terminal UI client for Multica
 A keyboard-first terminal client for the Multica team workspace for
 coding agents: issues, agents, squads, projects, chat and runs.
 Talks to a Multica server (cloud or self-hosted) through its API.
EOF

dpkg-deb --build --root-owner-group "$STAGE" "$OUTDIR/${PKG}_${DEBVERSION}_${ARCH}.deb"
rm -rf "$STAGE"

echo "Built:"
echo "  $OUTDIR/$PKG-linux-$ARCH"
echo "  $OUTDIR/${PKG}_${DEBVERSION}_${ARCH}.deb"
