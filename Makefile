# Dokku Control Panel — Go backend + Svelte SPA frontend
SHELL := /bin/bash
.PHONY: dev build test clean frontend-build backend-build sync-embed install-deps

export PATH := /usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:$(PATH)

GO       ?= go
PNPM     ?= pnpm
BIN      ?= dokku-panel
FRONTEND := frontend
EMBED    := backend/internal/webembed/assets

dev: ## Run Go API (:7290) + Vite HMR (:5173) with USE_FIXTURES
	@panel_dev_port="$${PORT:-}"; \
	set -a; [ -f .env ] && . ./.env; set +a; \
	export USE_FIXTURES=$${USE_FIXTURES:-true}; \
	export ORIGIN=$${ORIGIN:-http://localhost:5173}; \
	export PORT=$${panel_dev_port:-$${PORT:-7290}}; \
	unset panel_dev_port; \
	export HOST=$${HOST:-127.0.0.1}; \
	$(GO) run ./backend/cmd/dokku-panel serve & \
	GO_PID=$$!; \
	trap 'kill $$GO_PID 2>/dev/null' EXIT; \
	cd $(FRONTEND) && $(PNPM) dev --host 127.0.0.1 --port 5173

frontend-build:
	cd $(FRONTEND) && $(PNPM) install --frozen-lockfile
	cd $(FRONTEND) && $(PNPM) build

sync-embed: frontend-build
	rm -rf $(EMBED)
	mkdir -p $(EMBED)
	cp -R $(FRONTEND)/build/. $(EMBED)/

backend-build: sync-embed
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags='-s -w' -o $(BIN) ./backend/cmd/dokku-panel

build: ## Production binary with embedded SPA (host arch by default)
	$(MAKE) backend-build

build-linux-amd64:
	$(MAKE) sync-embed
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags='-s -w' -o $(BIN)-linux-amd64 ./backend/cmd/dokku-panel

build-linux-arm64:
	$(MAKE) sync-embed
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags='-s -w' -o $(BIN)-linux-arm64 ./backend/cmd/dokku-panel

build-all: build-linux-amd64 build-linux-arm64 ## Cross-compile Linux AMD64 + ARM64

test: ## Go tests + frontend unit tests
	$(GO) test ./...
	cd $(FRONTEND) && $(PNPM) check
	cd $(FRONTEND) && $(PNPM) test:unit
	cd $(FRONTEND) && $(PNPM) lint

clean:
	rm -f $(BIN) $(BIN)-linux-amd64 $(BIN)-linux-arm64
	rm -rf $(FRONTEND)/build $(FRONTEND)/.svelte-kit

install-deps:
	cd $(FRONTEND) && $(PNPM) install
	$(GO) mod download
