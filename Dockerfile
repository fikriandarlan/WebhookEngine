# Stage 1: Build static binaries
FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/worker ./cmd/worker

# Stage 2: Minimal production runtime
FROM alpine:3.20

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /bin/api /usr/local/bin/webhook-api
COPY --from=builder /bin/worker /usr/local/bin/webhook-worker
COPY migrations ./migrations

EXPOSE 8080

CMD ["webhook-api"]