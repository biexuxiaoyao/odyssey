.PHONY: test run-server run-worker fmt

test:
	go test ./...

run-server:
	go run ./cmd/odyssey-server

run-worker:
	go run ./cmd/odyssey-worker

ctl:
	go run ./cmd/odysseyctl --store .odyssey-data tasks

fmt:
	gofmt -w cmd internal examples
