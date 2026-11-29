# Run `make help` to list the targets.

# Ignore the (untracked) vendor directory, which can be out of sync with go.mod.
export GOFLAGS ?= -mod=mod

VERSION ?= dev
WEBSITE_DIR := website
STATICCHECK_VERSION ?= 2024.1.1
LDFLAGS := -s -w -X main.version=$(VERSION)
GOEXE := $(shell go env GOEXE)
GOROOT := $(shell go env GOROOT)
# wasm_exec.js moved from misc/wasm to lib/wasm in Go 1.24.
WASM_EXEC_JS := $(firstword $(wildcard $(GOROOT)/lib/wasm/wasm_exec.js $(GOROOT)/misc/wasm/wasm_exec.js))
# Platforms the release binaries are built for.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.DEFAULT_GOAL := help
.PHONY: help all build build-wasm dist test test-race test-e2e fmt fmt-check vet lint serve clean

help: ## List the targets.
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

all: lint test test-race build build-wasm ## Lint, run the unit tests, and build the CLI binary and WASM.

build: ## Build the CLI binary for the current platform to bin/sanitizer.
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/sanitizer$(GOEXE) .

build-wasm: ## Build website/script/main.wasm and copy the matching wasm_exec.js.
	cp "$(WASM_EXEC_JS)" $(WEBSITE_DIR)/script/
	GOOS=js GOARCH=wasm go build -o $(WEBSITE_DIR)/script/main.wasm -buildvcs=false

dist: ## Build the CLI binaries for all release platforms, with checksums, to dist/. Set VERSION.
	rm -rf dist
	mkdir -p dist
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "Building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/sanitizer_$(VERSION)_$${os}_$${arch}$$ext . || exit 1; \
	done
	cd dist && shasum -a 256 sanitizer_* > checksums.txt

test: ## Run the unit tests, and fail if the coverage is below 100%.
	go test -coverprofile=coverage.out .
	@go tool cover -func=coverage.out | awk '/^total:/ { print "Coverage: " $$3; if ($$3 != "100.0%") { print "Coverage must be 100%. Run go tool cover -html=coverage.out to see the uncovered code."; exit 1 } }'

test-race: ## Run the unit tests with the race detector. Requires cgo.
	go test -race -count=1 .

test-e2e: build-wasm ## Run the end-to-end browser tests. See README.md for the prerequisites.
	go test -v ./tests/e2e

fmt: ## Format the Go code.
	gofmt -w *.go tests

fmt-check: ## Fail if the Go code isn't formatted.
	@unformatted="$$(gofmt -l *.go tests)"; \
	if [ -n "$$unformatted" ]; then echo "Run 'make fmt' to format:"; echo "$$unformatted"; exit 1; fi

vet: ## Run go vet on the CLI and WASM builds.
	go vet ./...
	GOOS=js GOARCH=wasm go vet .

lint: fmt-check vet ## Check formatting, run go vet and staticcheck.
	go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...
	GOOS=js GOARCH=wasm go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) .

serve: build-wasm ## Build the WASM and serve the website at http://localhost:8000.
	python3 -m http.server 8000 --directory $(WEBSITE_DIR)

clean: ## Remove build outputs.
	rm -rf bin dist coverage.out
