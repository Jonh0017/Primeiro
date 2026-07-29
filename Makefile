# Makefile padrão (Linux/macOS/git-bash/WSL). No Windows nativo sem `make`
# instalado, use os scripts equivalentes em scripts/*.ps1 — ver README.md.

.PHONY: build run-api run-worker test test-integration lint migrate-up migrate-down docker-up docker-down docker-logs fmt vet

build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker
	go build -o bin/migrate ./cmd/migrate

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

test:
	go test ./... -race -count=1

# Requer Docker (sobe Postgres efêmero via testcontainers-go).
test-integration:
	go test -tags=integration ./... -race -count=1

vet:
	go vet ./...

fmt:
	gofmt -l .

lint: fmt vet

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

docker-up:
	docker compose up --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f
