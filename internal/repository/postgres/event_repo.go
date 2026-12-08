package postgres

import (
"context"
"errors"
"fmt"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/google/uuid"
"github.com/jackc/pgx/v5"
"github.com/jackc/pgx/v5/pgconn"
"github.com/jackc/pgx/v5/pgxpool"
)

type EventRepo struct {
db *pgxpool.Pool
}

func NewEventRepo(db *pgxpool.Pool) *EventRepo {
return &EventRepo{db: db}
}

func (r *EventRepo) GetByIdempotencyKey(ctx context.Context, key string) (*domain.Event, error) {
query := `
SELECT id, idempotency_key, event_type, payload, created_at
FROM events
WHERE idempotency_key = $1
`
var ev domain.Event
err := r.db.QueryRow(ctx, query, key).Scan(
&ev.ID, &ev.IdempotencyKey, &ev.EventType, &ev.Payload, &ev.CreatedAt,
)
if errors.Is(err, pgx.ErrNoRows) {
return nil, domain.ErrNotFound
}
if err != nil {
return nil, fmt.Errorf("get event by idempotency key: %w", err)
}
return &ev, nil
}

func (r *EventRepo) CreateWithDeliveries(ctx context.Context, event *domain.Event, endpointIDs []uuid.UUID) ([]domain.Delivery, error) {
tx, err := r.db.Begin(ctx)
if err != nil {
return nil, fmt.Errorf("begin tx: %w", err)
}
defer func() { _ = tx.Rollback(ctx) }()

insertEventQuery := `
INSERT INTO events (idempotency_key, event_type, payload)
VALUES ($1, $2, $3)
RETURNING id, created_at
`
err = tx.QueryRow(ctx, insertEventQuery, event.IdempotencyKey, event.EventType, event.Payload).
Scan(&event.ID, &event.CreatedAt)
if err != nil {
var pgErr *pgconn.PgError
if errors.As(err, &pgErr) && pgErr.Code == "23505" {
return nil, domain.ErrDuplicateEvent
}
return nil, fmt.Errorf("insert event: %w", err)
}

deliveries := make([]domain.Delivery, 0, len(endpointIDs))
insertDeliveryQuery := `
INSERT INTO deliveries (event_id, endpoint_id, status)
VALUES ($1, $2, 'PENDING')
RETURNING id, event_id, endpoint_id, status, attempt_count, max_attempts, next_retry_at, created_at, updated_at
`

for _, epID := range endpointIDs {
var d domain.Delivery
err := tx.QueryRow(ctx, insertDeliveryQuery, event.ID, epID).Scan(
&d.ID, &d.EventID, &d.EndpointID, &d.Status, &d.AttemptCount,
&d.MaxAttempts, &d.NextRetryAt, &d.CreatedAt, &d.UpdatedAt,
)
if err != nil {
return nil, fmt.Errorf("insert delivery for endpoint %s: %w", epID, err)
}
deliveries = append(deliveries, d)
}

if err := tx.Commit(ctx); err != nil {
return nil, fmt.Errorf("commit tx: %w", err)
}

return deliveries, nil
}