.PHONY: test eval lint check run mcp up

test:
	go test -race ./...

eval:
	go run ./cmd/eval -min 1

lint:
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))" || (echo "Execute gofmt"; exit 1)
	go vet ./...

check: lint test eval

run:
	go run ./cmd/api

mcp:
	go run ./cmd/mcp

up:
	docker compose up --build
