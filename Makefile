GO ?= /Users/xuyao/.local/go/bin/go
GOFMT ?= /Users/xuyao/.local/go/bin/gofmt
GOCACHE ?= $(CURDIR)/.cache/go-build
ODYSSEY_ADDR ?= :8088
ODYSSEY_PORT ?= 8088
ODYSSEY_STORE ?= .odyssey-data

.PHONY: test run-server stop-server restart-server run-worker smoke fmt

test:
	GOCACHE=$(GOCACHE) $(GO) test ./...

run-server:
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/odyssey-server -addr $(ODYSSEY_ADDR) -store $(ODYSSEY_STORE)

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
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/odyssey-worker

ctl:
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/odysseyctl --store $(ODYSSEY_STORE) tasks

smoke:
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/health/ready >/dev/null
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/api/summary >/dev/null
	curl -fsS http://127.0.0.1:$(ODYSSEY_PORT)/api/plugins >/dev/null

fmt:
	$(GOFMT) -w cmd internal examples
