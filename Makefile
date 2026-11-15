# Resolve go through the shell: make's own PATH lookup can fail on some PATH setups.
GO := $(shell command -v go)

.PHONY: build install check

build:
	$(GO) build -o bin/nash ./cmd/nash

install:
	$(GO) install ./cmd/nash

check:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	$(GO) vet ./...
