# prepush — build & install
#
# Common targets:
#   make build      build ./prepush in the project root
#   make install    build, then copy to $(PREFIX)/bin (default /usr/local/bin)
#   make uninstall  remove the installed binary
#   make run        build and run (mostly useful for trying prepush check)
#   make test       go test ./...
#   make clean      remove the local build artefact
#
# Override $(PREFIX) to install elsewhere, e.g.:
#   make install PREFIX=$HOME/.local

.PHONY: build install uninstall run test clean fmt vet help

BIN     := prepush
PREFIX  ?= /usr/local
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0-dev")
LDFLAGS := -X 'github.com/RyuApps/prepush/cmd.version=$(VERSION)'
TAGS    := production

# Wails on macOS uses UniformTypeIdentifiers (UTType), which the cgo
# objects reference but don't link explicitly. We add the framework flag
# here so the link succeeds without extra steps for contributors.
ifeq ($(shell uname -s),Darwin)
	export CGO_LDFLAGS := -framework UniformTypeIdentifiers
endif

help:
	@grep -E '^[a-zA-Z_-]+:' Makefile | awk -F: '{printf "  %-12s %s\n", $$1, $$2}' | head -20

build:
	go build -tags $(TAGS) -ldflags "$(LDFLAGS)" -o $(BIN) .

install: build
	install -m 0755 $(BIN) $(PREFIX)/bin/$(BIN)
	@echo "✓ installed $(BIN) to $(PREFIX)/bin/$(BIN)  ($(VERSION))"

uninstall:
	rm -f $(PREFIX)/bin/$(BIN)
	@echo "✓ removed $(PREFIX)/bin/$(BIN)"

run: build
	./$(BIN)

test:
	go test -tags $(TAGS) ./...

fmt:
	gofmt -s -w .

vet:
	go vet -tags $(TAGS) ./...

clean:
	rm -f $(BIN)
