# Release build: static (CGO_ENABLED=0), no DWARF (-s -w), no absolute
# paths (-trimpath), no VCS stamp (-buildvcs=false). Plain `go build`
# produced a 20 MiB binary (CGO=1, debug info); this yields ~16 MiB.
BINARY  := multicatui
PKG     := ./cmd/multicatui
VERSION ?= dev
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell git log -1 --format=%cI 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
	-X github.com/QBANIN/multicatui/internal/version.Version=$(VERSION) \
	-X github.com/QBANIN/multicatui/internal/version.Commit=$(COMMIT) \
	-X github.com/QBANIN/multicatui/internal/version.Date=$(DATE)

.PHONY: build check-size test vet clean

build:
	CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

# Gate: the shipped binary must stay <= 20 MiB.
check-size: build
	@test $$(stat -c%s $(BINARY)) -le 20971520 || { \
		echo "$(BINARY) exceeds 20 MiB: $$(stat -c%s $(BINARY)) bytes" >&2; exit 1; }

test:
	go test -timeout 180s ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
