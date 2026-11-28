BINARY  := gitr
PKG     := ./cmd/gitr
BIN_DIR := bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
PREFIX  ?= $(HOME)/.local
# Outside a git work tree (source tarball, "Download ZIP") go build would
# fail trying to stamp VCS info; skip the stamp there.
BUILDVCS := $(shell git rev-parse --git-dir >/dev/null 2>&1 && echo auto || echo false)
GOLANGCI_LINT_VERSION ?= v2.15.0
GORELEASER_VERSION ?= v2.20.3

.PHONY: all build test lint fmt vet install uninstall snapshot clean demo demo-clean

all: fmt vet test build

build:
	CGO_ENABLED=0 go build -trimpath -buildvcs=$(BUILDVCS) -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(PKG)

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BIN_DIR)/$(BINARY) $(PREFIX)/bin/$(BINARY)
	@echo "Installed $(BINARY) $(VERSION) to $(PREFIX)/bin/$(BINARY)"

uninstall:
	rm -f $(PREFIX)/bin/$(BINARY)

# Local dry run of the release pipeline; output lands in ./dist
snapshot:
	go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) release --snapshot --clean

clean:
	rm -rf $(BIN_DIR) dist

# README GIFs from demo/*.tape, against a local fake model (see demo/README.md).
# Needs vhs, ttyd and ffmpeg on PATH, e.g.: PATH="$HOME/.local/bin:$PATH" make demo
DEMO_TAPES := $(wildcard demo/*.tape)
DEMO_GIFS  := $(patsubst demo/%.tape,docs/assets/%.gif,$(DEMO_TAPES))

demo: build
	@for t in $(DEMO_TAPES); do echo "vhs $$t"; out="$$(vhs "$$t" 2>&1)" || { echo "$$out"; exit 1; }; done
	@ls -lh $(DEMO_GIFS)

demo-clean:
	rm -f $(DEMO_GIFS) $(BIN_DIR)/fakellm
