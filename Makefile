BINARY   := swell-view-web
PKG      := ./cmd/swell-view-web
DIST     := dist
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)
GOBUILD  := CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"
IMAGE    ?= swell-view-web
PORT     ?= 8080

PLATFORMS := linux-amd64 linux-arm64 darwin-arm64

.PHONY: help build all $(PLATFORMS) test vet run docker docker-run clean

help: ## Show targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: ## Build for the host platform → dist/swell-view-web
	$(GOBUILD) -o $(DIST)/$(BINARY) $(PKG)

all: $(PLATFORMS) ## Cross-compile linux/amd64, linux/arm64, darwin/arm64

linux-amd64: ## Build dist/swell-view-web-linux-amd64
	GOOS=linux GOARCH=amd64 $(GOBUILD) -o $(DIST)/$(BINARY)-linux-amd64 $(PKG)

linux-arm64: ## Build dist/swell-view-web-linux-arm64
	GOOS=linux GOARCH=arm64 $(GOBUILD) -o $(DIST)/$(BINARY)-linux-arm64 $(PKG)

darwin-arm64: ## Build dist/swell-view-web-darwin-arm64
	GOOS=darwin GOARCH=arm64 $(GOBUILD) -o $(DIST)/$(BINARY)-darwin-arm64 $(PKG)

test: ## Run unit tests
	go test ./...

vet: ## Run go vet
	go vet ./...

run: ## Run locally on :$(PORT)
	go run $(PKG) --addr :$(PORT)

docker: ## Build the Docker image ($(IMAGE):latest)
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE):latest .

docker-run: ## Run the Docker image on :$(PORT) with spots in a named volume
	docker run --rm -p $(PORT):8080 -v swell-view-data:/data $(IMAGE):latest

clean: ## Remove build output
	rm -rf $(DIST)
