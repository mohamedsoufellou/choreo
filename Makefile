.PHONY: build clean test test-race test-coverage test-coverage-check test-fuzz bench install check ci lint fmt imports fumpt staticcheck revive vet errcheck nilaway gosec ineffassign deadcode govulncheck studio-frontend build-gui

# Build variables
BINARY_NAME=choreo
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT?=$(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE?=$(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS=-ldflags "-X github.com/mohamedsoufellou/choreo/internal/cli.Version=${VERSION} -X github.com/mohamedsoufellou/choreo/internal/cli.Commit=${COMMIT} -X github.com/mohamedsoufellou/choreo/internal/cli.BuildDate=${BUILD_DATE}"

# Install directory (CHOREO_HOME layout: bin/, cache/, drivers/; MAESTRO_RUNNER_HOME still honored at runtime)
INSTALL_DIR=$(HOME)/.choreo

# Go commands
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOVET=$(GOCMD) vet
GOMOD=$(GOCMD) mod

# Build targets
all: build

studio-frontend:
	cd web/studio && npm ci && npm run build

build: studio-frontend
	$(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME) ./cmd/choreo
	@mkdir -p $(INSTALL_DIR)/bin
	@cp $(BINARY_NAME) $(INSTALL_DIR)/bin/
	@if [ -d drivers ]; then cp -r drivers $(INSTALL_DIR)/; fi
	@echo "Installed to $(INSTALL_DIR)/bin/$(BINARY_NAME)"

# build-gui produces a binary that supports `choreo studio --gui` (native
# webview launcher). Requires cgo + WebKit (macOS), WebKit2GTK (Linux), or
# WebView2 (Windows). The default `build` target stays cgo-free.
build-gui: studio-frontend
	CGO_ENABLED=1 $(GOBUILD) -tags gui $(LDFLAGS) -o $(BINARY_NAME) ./cmd/choreo
	@mkdir -p $(INSTALL_DIR)/bin
	@cp $(BINARY_NAME) $(INSTALL_DIR)/bin/
	@if [ -d drivers ]; then cp -r drivers $(INSTALL_DIR)/; fi
	@echo "Installed GUI build to $(INSTALL_DIR)/bin/$(BINARY_NAME)"

build-linux:
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-linux-amd64 ./cmd/choreo

build-darwin:
	GOOS=darwin GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-darwin-amd64 ./cmd/choreo
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-darwin-arm64 ./cmd/choreo

build-windows:
	GOOS=windows GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-windows-amd64.exe ./cmd/choreo

build-all: build-linux build-darwin build-windows

install:
	$(GOBUILD) $(LDFLAGS) -o $(GOPATH)/bin/$(BINARY_NAME) ./cmd/choreo

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME)-*

test:
	$(GOTEST) -v ./...

test-race:
	$(GOTEST) -v -race -timeout 20m ./...

test-coverage:
	$(GOTEST) -v -race -timeout 20m -coverprofile=coverage.out -covermode=atomic ./...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

test-coverage-check:
	$(GOTEST) -v -race -timeout 20m -coverprofile=coverage.out -covermode=atomic ./...
	@go tool cover -func=coverage.out | grep total | awk '{print $$3}' | sed 's/%//' | \
		awk '{if ($$1 < 80) {print "Coverage " $$1 "% is below 80% threshold"; exit 1} else {print "Coverage " $$1 "% meets 80% threshold"}}'

test-fuzz:
	$(GOTEST) -v -fuzz=. -fuzztime=30s ./...

bench:
	$(GOTEST) -v -bench=. -benchmem ./...

# Code quality tools
fmt:
	gofmt -s -w .

GOIMPORTS=$(shell command -v goimports 2>/dev/null || echo "go run golang.org/x/tools/cmd/goimports@latest")
GOFUMPT=$(shell command -v gofumpt 2>/dev/null || echo "go run mvdan.cc/gofumpt@latest")
GOLANGCI=$(shell command -v golangci-lint 2>/dev/null || echo "go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6")

imports:
	$(GOIMPORTS) -w .

fumpt:
	$(GOFUMPT) -w .

vet:
	$(GOVET) ./...

staticcheck:
	staticcheck ./...

revive:
	revive ./...

errcheck:
	errcheck ./...

nilaway:
	nilaway ./...

gosec:
	gosec ./...

ineffassign:
	ineffassign ./...

deadcode:
	deadcode ./...

govulncheck:
	govulncheck ./...

lint:
	$(GOLANGCI) run

# Quality check - run all checks (use test-race for race detection)
check: fmt imports fumpt lint test-race
	@echo "All checks passed!"

# Full CI check (includes coverage threshold)
ci: fmt imports fumpt lint test-coverage-check
	@echo "CI checks passed!"

deps:
	$(GOMOD) download
	$(GOMOD) tidy

# Install dev tools
dev-setup:
	go install golang.org/x/tools/cmd/goimports@latest
	go install mvdan.cc/gofumpt@latest
	go install honnef.co/go/tools/cmd/staticcheck@latest
	go install github.com/mgechev/revive@latest
	go install github.com/kisielk/errcheck@latest
	go install go.uber.org/nilaway/cmd/nilaway@latest
	go install github.com/securego/gosec/v2/cmd/gosec@latest
	go install github.com/gordonklaus/ineffassign@latest
	go install golang.org/x/tools/cmd/deadcode@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6

# Run targets
run:
	$(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME) ./cmd/choreo
	./$(BINARY_NAME) $(ARGS)

validate:
	./$(BINARY_NAME) validate $(FLOW)

# Release
release: clean build-all
	@echo "Release builds created:"
	@ls -la $(BINARY_NAME)-*
