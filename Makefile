.PHONY: test run-server run-worker fmt

test:
	go test ./...

run-server:
	go run ./cmd/odyssey-server

run-worker:
	go run ./cmd/odyssey-worker

fmt:
	gofmt -w cmd internal examples

