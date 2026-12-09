.PHONY: test eval lint run mcp up check

test:        ## unit + integration tests (race detector on)
	go test -race -count=1 ./...

eval:        ## run the copilot eval harness (fails below 100%)
	go run ./cmd/eval -cases evals/cases.json -min 1.0

lint:        ## format check + vet
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	go vet ./...

check: lint test eval   ## what CI runs

run:         ## start the HTTP API on :8080
	go run ./cmd/api

mcp:         ## start the MCP server on stdio
	go run ./cmd/mcp

up:          ## build and start with docker compose
	docker compose up --build
