SHELL := /bin/sh

COMPOSE_FILE := deploy/docker-compose.yml
ENV_FILE := .env

.PHONY: help fmt fmt-check vet test build web-test browser-test docker-up docker-down docker-logs docker-ps

help:
	@echo "InternPilot Makefile targets:"
	@echo "  fmt           Format Go source files"
	@echo "  fmt-check     Check Go formatting without modifying files"
	@echo "  vet           Run go vet across all Go packages"
	@echo "  test          Run Go test suite with race detector"
	@echo "  build         Build cmd/api and cmd/worker binaries into bin/"
	@echo "  web-test      Run frontend tests in web/"
	@echo "  browser-test  Run browser-worker tests in browser-worker/"
	@echo "  docker-up     Build and start all Docker Compose services"
	@echo "  docker-down   Stop and remove Docker Compose containers"
	@echo "  docker-logs   Tail Docker Compose service logs"
	@echo "  docker-ps     Show Docker Compose service status"

fmt:
	@files=$$(find . -path './.worktrees' -prune -o -path './node_modules' -prune -o -path './web' -prune -o -path './browser-worker' -prune -o -name '*.go' -print); \
	if [ -n "$$files" ]; then gofmt -w $$files; fi

fmt-check:
	@files=$$(find . -path './.worktrees' -prune -o -path './node_modules' -prune -o -path './web' -prune -o -path './browser-worker' -prune -o -name '*.go' -print); \
	unformatted=$$(gofmt -l $$files); \
	if [ -n "$$unformatted" ]; then echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; fi

vet:
	go vet ./...

test:
	go test -race -count=1 ./...

build:
	mkdir -p bin
	go build -trimpath -o bin/api ./cmd/api
	go build -trimpath -o bin/worker ./cmd/worker

web-test:
	@test -f web/package.json || (echo "ERROR: web/package.json not found" && exit 1)
	cd web && CI=true npm test

browser-test:
	@test -f browser-worker/package.json || (echo "ERROR: browser-worker/package.json not found" && exit 1)
	cd browser-worker && CI=true npm test

docker-up:
	@test -f $(ENV_FILE) || (echo "ERROR: Missing $(ENV_FILE). Copy .env.example to .env and set strong secrets first." && exit 1)
	docker compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE) up -d --build

docker-down:
	docker compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE) down

docker-logs:
	docker compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE) logs -f

docker-ps:
	docker compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE) ps
