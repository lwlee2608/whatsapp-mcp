GO = $(shell which go 2>/dev/null)

APP             := whatsapp-mcp
VERSION         ?= dev
LDFLAGS         := -ldflags "-s -w -X main.AppVersion=$(VERSION)"

.PHONY: all build clean run test

all: clean build

clean:
	$(GO) clean -testcache
	$(RM) -rf bin/* dist
build:
	CGO_ENABLED=0 $(GO) build -o bin/$(APP) $(LDFLAGS) cmd/$(APP)/*.go
run:
	$(GO) run $(LDFLAGS) cmd/$(APP)/*.go
test:
	$(GO) test -v ./...
