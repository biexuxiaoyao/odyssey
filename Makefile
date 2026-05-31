GO ?= /Users/xuyao/.local/go/bin/go
GOFMT ?= /Users/xuyao/.local/go/bin/gofmt
GOCACHE ?= $(CURDIR)/.cache/go-build
GOMODCACHE ?= $(CURDIR)/.cache/go-mod
UV_CACHE_DIR ?= $(CURDIR)/.cache/uv
ODYSSEY_ADDR ?= :8088
ODYSSEY_PORT ?= 8088
ODYSSEY_STORE ?= .odyssey-data

.PHONY: test run-server stop-server restart-server run-worker smoke fmt test-novel nightly-quality design-review

test:
	GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE) UV_CACHE_DIR=$(UV_CACHE_DIR) $(GO) test ./...

run-server:
	GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE) UV_CACHE_DIR=$(UV_CACHE_DIR) $(GO) run ./cmd/odyssey-server -addr $(ODYSSEY_ADDR) -store $(ODYSSEY_STORE)

stop-server:
	@pid=$$(lsof -tiTCP:$(ODYSSEY_PORT) -sTCP:LISTEN); \
	if [ -n "$$pid" ]; then \
		echo "Stopping odyssey-server on :$(ODYSSEY_PORT): $$pid"; \
		kill $$pid; \
	else \
		echo "No odyssey-server listening on :$(ODYSSEY_PORT)"; \
	fi

restart-server: stop-server run-server

run-worker:
	GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE) UV_CACHE_DIR=$(UV_CACHE_DIR) $(GO) run ./cmd/odyssey-worker

ctl:
	GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE) UV_CACHE_DIR=$(UV_CACHE_DIR) $(GO) run ./cmd/odysseyctl --store $(ODYSSEY_STORE) tasks

smoke:
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/health/ready >/dev/null
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/api/summary >/dev/null
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/api/plugins >/dev/null

fmt:
	$(GOFMT) -w cmd internal examples

nightly-quality:
	bash scripts/nightly-quality.sh $(CURDIR) $(GO)

design-review:
	@test -n "$(TASK)" || (echo "Usage: make design-review TASK=docs/reviews/design/<task-id>" && exit 1)
	python3 scripts/design_review/check_gate.py "$(TASK)"

.PHONY: web-dev web-build web-

web-dev:
	cd web && pnpm dev

web-build:
	cd web && pnpm build && mkdir -p cmd/odyssey-server/static/assets && cp web/dist/index.html cmd/odyssey-server/static/ && cp -r web/dist/assets/* cmd/odyssey-server/static/assets/
