# Run `make help` to list the targets.

# Ignore the (untracked) vendor directory, which can be out of sync with go.mod.
export GOFLAGS ?= -mod=mod

comma := ,
VERSION ?= dev
WEBSITE_DIR := website
# The website with the WASM, ready to be served.
WEBSITE_BUILD_DIR := bin/website
# 2025.1 is the first release supporting Go 1.24.
STATICCHECK_VERSION ?= 2025.1.1
LDFLAGS := -s -w -X main.version=$(VERSION)
GOEXE := $(shell go env GOEXE)
GOROOT := $(shell go env GOROOT)
# wasm_exec.js moved from misc/wasm to lib/wasm in Go 1.24.
WASM_EXEC_JS := $(firstword $(wildcard $(GOROOT)/lib/wasm/wasm_exec.js $(GOROOT)/misc/wasm/wasm_exec.js))
# Platforms the release binaries are built for.
# Packages with unit tests. Coverage is measured across all of them.
UNIT_TEST_PACKAGES := ./cli ./common
GO_DIRS := cli common wasm website tests
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.DEFAULT_GOAL := help
.PHONY: help all build build-wasm website dist test test-race test-e2e fmt fmt-check vet lint serve clean

help: ## List the targets.
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

all: lint test test-race build website ## Lint, run the unit tests, and build the CLI binary and the website.

build: ## Build the CLI binary for the current platform to bin/sanitizer.
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/sanitizer$(GOEXE) ./cli

build-wasm: ## Build the WASM to bin/main.wasm.
	GOOS=js GOARCH=wasm go build -o bin/main.wasm -buildvcs=false ./wasm

website: build-wasm ## Assemble the website, with the WASM and the matching wasm_exec.js, in bin/website.
	rm -rf $(WEBSITE_BUILD_DIR)
	mkdir -p $(dir $(WEBSITE_BUILD_DIR))
	cp -R $(WEBSITE_DIR) $(WEBSITE_BUILD_DIR)
	rm $(WEBSITE_BUILD_DIR)/embed.go
	cp bin/main.wasm "$(WASM_EXEC_JS)" $(WEBSITE_BUILD_DIR)/script/

dist: website ## Build the release artifacts (CLI binaries, WASM and website), with checksums, to dist/. Set VERSION.
	rm -rf dist
	mkdir -p dist
	cp bin/main.wasm dist/sanitizer_$(VERSION).wasm
	cp $(WEBSITE_BUILD_DIR)/script/wasm_exec.js dist/sanitizer_$(VERSION)_wasm_exec.js
	cd $(dir $(WEBSITE_BUILD_DIR)) && zip -qr ../dist/sanitizer_$(VERSION)_website.zip $(notdir $(WEBSITE_BUILD_DIR))
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "Building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/sanitizer_$(VERSION)_$${os}_$${arch}$$ext ./cli || exit 1; \
	done
	cd dist && shasum -a 256 sanitizer_* > checksums.txt

test: ## Run the unit tests, and fail if the coverage is below 100%.
	go test -coverpkg=$(subst $(eval) ,$(comma),$(UNIT_TEST_PACKAGES)) -coverprofile=coverage.out $(UNIT_TEST_PACKAGES)
	@go tool cover -func=coverage.out | awk '/^total:/ { print "Coverage: " $$3; if ($$3 != "100.0%") { print "Coverage must be 100%. Run go tool cover -html=coverage.out to see the uncovered code."; exit 1 } }'

test-race: ## Run the unit tests with the race detector. Requires cgo.
	go test -race -count=1 $(UNIT_TEST_PACKAGES)

test-e2e: website ## Run the end-to-end browser tests. See README.md for the prerequisites.
	go test -v ./tests/e2e

fmt: ## Format the Go code.
	gofmt -w $(GO_DIRS)

fmt-check: ## Fail if the Go code isn't formatted.
	@unformatted="$$(gofmt -l $(GO_DIRS))"; \
	if [ -n "$$unformatted" ]; then echo "Run 'make fmt' to format:"; echo "$$unformatted"; exit 1; fi

vet: ## Run go vet on the CLI and WASM builds.
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./wasm ./common

# Installed for the current platform, as `go run` would build it for GOOS=js when linting the WASM code.
STATICCHECK := bin/staticcheck$(GOEXE)

lint: fmt-check vet ## Check formatting, run go vet and staticcheck.
	GOBIN="$(CURDIR)/bin" go install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	$(STATICCHECK) ./...
	GOOS=js GOARCH=wasm $(STATICCHECK) ./wasm ./common

serve: website ## Build the website and serve it at http://localhost:8000.
	python3 -m http.server 8000 --directory $(WEBSITE_BUILD_DIR)

clean: ## Remove build outputs.
	rm -rf bin dist coverage.out
