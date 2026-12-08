![Go CI](https://github.com/fikriandarlan/webhook-engine/actions/workflows/ci.yml/badge.svg)

# Webhook Delivery & Retry Engine

A fault-tolerant, concurrent **Webhook Delivery & Retry Engine** built with **Go (Golang)** and **PostgreSQL** following **Clean Architecture** principles. Designed to guarantee reliable event delivery to external client endpoints with cryptographic HMAC-SHA256 signing, idempotent ingestion, concurrent worker pools, exponential backoff with jitter, and Dead Letter Queue (DLQ) replay capabilities.

## Architecture Overview

The system decouples event ingestion from outbound HTTP delivery into two independently scalable binaries (`cmd/api` and `cmd/worker`) backed by PostgreSQL as a transactional queue:

1. **Ingestion API (`cmd/api`)**: Validates incoming payloads, deduplicates requests via `Idempotency-Key`, and atomically persists events alongside per-subscriber delivery records.
2. **Transactional Queue (PostgreSQL)**: Uses `SELECT ... FOR UPDATE SKIP LOCKED` with partial indexing so multiple worker instances can poll due deliveries concurrently without race conditions.
3. **Concurrent Worker Pool (`cmd/worker`)**: Dispatches HTTP POST requests via bounded goroutine workers with strict `context` timeouts and `HMAC-SHA256` signatures (`X-Webhook-Signature`).
4. **Retry & Dead Letter Queue**: Transient failures (`4xx`/`5xx`/timeouts) are rescheduled using exponential backoff with jitter: `(2^attempt * 5s) + jitter`. Deliveries exceeding `max_attempts` transition to `DEAD_LETTER` and can be manually replayed via API.

## Key Engineering Features

- **Clean Architecture & Standard Go Layout**: Strict dependency inversion across `domain`, `usecase`, `repository`, and `delivery`.
- **Idempotent Event Ingestion**: Prevents duplicate webhook dispatches when internal producers retry requests due to network timeouts.
- **Lock-Safe Concurrent Polling**: Row-level locking via `SKIP LOCKED` enables horizontal worker scaling without duplicate deliveries.
- **Cryptographic Payload Signing**: Signs `timestamp + "." + payload` with `HMAC-SHA256` and verifies signatures in constant time to prevent tampering and replay attacks.
- **Graceful Shutdown**: Both API and Worker processes handle `SIGINT`/`SIGTERM`, draining active HTTP requests and in-flight worker goroutines cleanly before exit.

## Project Structure

- `cmd/api/` - HTTP API Server entrypoint
- `cmd/worker/` - Background Worker Pool entrypoint
- `cmd/mock-receiver/` - Simulated client webhook consumer for local testing
- `config/` - Environment configuration loader
- `internal/domain/` - Core entities, sentinel errors, and repository interfaces
- `internal/usecase/` - Endpoint, Event, and Concurrent Dispatcher business logic
- `internal/repository/postgres/` - PostgreSQL implementations (`pgx/v5`)
- `internal/delivery/http/` - Go 1.22+ `ServeMux` router, handlers, and logging middleware
- `migrations/` - Versioned SQL up/down migrations
- `pkg/response/` - Standardized JSON envelope helpers
- `pkg/signer/` - HMAC-SHA256 signing & constant-time verification
- `Dockerfile` - Multi-stage production container build
- `docker-compose.yml` - Local PostgreSQL infrastructure

## Getting Started

### Prerequisites
- Go 1.22+
- Docker & Docker Compose

### 1. Start PostgreSQL & Apply Migrations
    cp .env.example .env
    docker compose up -d
    cat migrations/000001_init_schema.up.sql | docker exec -i webhook-postgres psql -U webhook_user -d webhook_db

### 2. Run API Server & Background Worker
    # Terminal 1: Start Ingestion & Management API
    go run ./cmd/api/main.go

    # Terminal 2: Start Concurrent Dispatcher Worker Pool
    go run ./cmd/worker/main.go

### 3. Run Automated Tests
    go test -v ./...

## API Reference

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/health` | Service health check |
| `POST` | `/api/v1/endpoints` | Register a webhook URL and subscribed event types (returns generated `whsec_` key) |
| `GET` | `/api/v1/endpoints/{id}` | Retrieve endpoint metadata |
| `POST` | `/api/v1/events` | Publish an event (requires `Idempotency-Key` header) |
| `GET` | `/api/v1/deliveries?status=DEAD_LETTER` | Inspect deliveries filtered by status (`PENDING`, `FAILED`, `DELIVERED`, `DEAD_LETTER`) |
| `POST` | `/api/v1/deliveries/{id}/replay` | Reset and immediately re-queue a `FAILED` or `DEAD_LETTER` delivery |
