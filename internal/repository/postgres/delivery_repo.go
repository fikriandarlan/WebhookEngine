package postgres

import (
"context"
"errors"
"fmt"
"time"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/google/uuid"
"github.com/jackc/pgx/v5"
"github.com/jackc/pgx/v5/pgxpool"
)

type DeliveryRepo struct {
db *pgxpool.Pool
}

func NewDeliveryRepo(db *pgxpool.Pool) *DeliveryRepo {
return &DeliveryRepo{db: db}
}

func (r *DeliveryRepo) FetchAndLockPending(ctx context.Context, limit int) ([]domain.DeliveryJob, error) {
tx, err := r.db.Begin(ctx)
if err != nil {
return nil, fmt.Errorf("begin tx: %w", err)
}
defer func() { _ = tx.Rollback(ctx) }()

query := `
WITH batch AS (
SELECT id
FROM deliveries
WHERE status IN ('PENDING', 'FAILED')
  AND next_retry_at <= NOW()
ORDER BY next_retry_at ASC
LIMIT $1
FOR UPDATE SKIP LOCKED
),
updated AS (
UPDATE deliveries
SET status = 'PROCESSING', updated_at = NOW()
FROM batch
WHERE deliveries.id = batch.id
RETURNING deliveries.id, deliveries.event_id, deliveries.endpoint_id,
          deliveries.status, deliveries.attempt_count, deliveries.max_attempts,
          deliveries.next_retry_at, deliveries.created_at, deliveries.updated_at
)
SELECT
u.id, u.event_id, u.endpoint_id, u.status, u.attempt_count, u.max_attempts,
u.next_retry_at, u.created_at, u.updated_at,
ev.idempotency_key, ev.event_type, ev.payload, ev.created_at,
ep.url, ep.secret_key
FROM updated u
JOIN events ev ON ev.id = u.event_id
JOIN endpoints ep ON ep.id = u.endpoint_id
`

rows, err := tx.Query(ctx, query, limit)
if err != nil {
return nil, fmt.Errorf("fetch and lock deliveries: %w", err)
}
defer rows.Close()

var jobs []domain.DeliveryJob
for rows.Next() {
var job domain.DeliveryJob
err := rows.Scan(
&job.Delivery.ID, &job.Delivery.EventID, &job.Delivery.EndpointID,
&job.Delivery.Status, &job.Delivery.AttemptCount, &job.Delivery.MaxAttempts,
&job.Delivery.NextRetryAt, &job.Delivery.CreatedAt, &job.Delivery.UpdatedAt,
&job.Event.IdempotencyKey, &job.Event.EventType, &job.Event.Payload, &job.Event.CreatedAt,
&job.Endpoint.URL, &job.Endpoint.SecretKey,
)
if err != nil {
return nil, fmt.Errorf("scan delivery job: %w", err)
}
job.Event.ID = job.Delivery.EventID
job.Endpoint.ID = job.Delivery.EndpointID
jobs = append(jobs, job)
}
if err := rows.Err(); err != nil {
return nil, err
}

if err := tx.Commit(ctx); err != nil {
return nil, fmt.Errorf("commit lock tx: %w", err)
}

return jobs, nil
}

func (r *DeliveryRepo) MarkDelivered(ctx context.Context, deliveryID uuid.UUID, attempt domain.DeliveryAttempt) error {
tx, err := r.db.Begin(ctx)
if err != nil {
return fmt.Errorf("begin tx: %w", err)
}
defer func() { _ = tx.Rollback(ctx) }()

updateQuery := `
UPDATE deliveries
SET status = 'DELIVERED',
    attempt_count = $2,
    last_error = NULL,
    updated_at = NOW()
WHERE id = $1
`
if _, err := tx.Exec(ctx, updateQuery, deliveryID, attempt.AttemptNumber); err != nil {
return fmt.Errorf("mark delivered: %w", err)
}

if err := insertAttemptTx(ctx, tx, deliveryID, attempt); err != nil {
return err
}

return tx.Commit(ctx)
}

func (r *DeliveryRepo) ScheduleRetryOrDLQ(
ctx context.Context,
deliveryID uuid.UUID,
nextStatus domain.DeliveryStatus,
nextRetryAt time.Time,
lastError string,
attempt domain.DeliveryAttempt,
) error {
tx, err := r.db.Begin(ctx)
if err != nil {
return fmt.Errorf("begin tx: %w", err)
}
defer func() { _ = tx.Rollback(ctx) }()

updateQuery := `
UPDATE deliveries
SET status = $2,
    attempt_count = $3,
    next_retry_at = $4,
    last_error = $5,
    updated_at = NOW()
WHERE id = $1
`
if _, err := tx.Exec(ctx, updateQuery, deliveryID, nextStatus, attempt.AttemptNumber, nextRetryAt, lastError); err != nil {
return fmt.Errorf("schedule retry or dlq: %w", err)
}

if err := insertAttemptTx(ctx, tx, deliveryID, attempt); err != nil {
return err
}

return tx.Commit(ctx)
}

func (r *DeliveryRepo) ListByStatus(ctx context.Context, status domain.DeliveryStatus, limit int) ([]domain.Delivery, error) {
query := `
SELECT id, event_id, endpoint_id, status, attempt_count, max_attempts, next_retry_at, last_error, created_at, updated_at
FROM deliveries
WHERE status = $1
ORDER BY updated_at DESC
LIMIT $2
`
rows, err := r.db.Query(ctx, query, status, limit)
if err != nil {
return nil, fmt.Errorf("list deliveries by status: %w", err)
}
defer rows.Close()

var items []domain.Delivery
for rows.Next() {
var d domain.Delivery
if err := rows.Scan(
&d.ID, &d.EventID, &d.EndpointID, &d.Status, &d.AttemptCount,
&d.MaxAttempts, &d.NextRetryAt, &d.LastError, &d.CreatedAt, &d.UpdatedAt,
); err != nil {
return nil, fmt.Errorf("scan delivery: %w", err)
}
items = append(items, d)
}
return items, rows.Err()
}

func (r *DeliveryRepo) ResetForReplay(ctx context.Context, deliveryID uuid.UUID) error {
query := `
UPDATE deliveries
SET status = 'PENDING',
    attempt_count = 0,
    next_retry_at = NOW(),
    last_error = NULL,
    updated_at = NOW()
WHERE id = $1 AND status IN ('FAILED', 'DEAD_LETTER')
`
tag, err := r.db.Exec(ctx, query, deliveryID)
if err != nil {
return fmt.Errorf("reset delivery for replay: %w", err)
}
if tag.RowsAffected() == 0 {
var exists bool
_ = r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deliveries WHERE id = $1)", deliveryID).Scan(&exists)
if !exists {
return domain.ErrNotFound
}
return domain.ErrInvalidReplayStatus
}
return nil
}

func insertAttemptTx(ctx context.Context, tx pgx.Tx, deliveryID uuid.UUID, attempt domain.DeliveryAttempt) error {
query := `
INSERT INTO delivery_attempts (delivery_id, attempt_number, http_status_code, response_body, duration_ms, error_message)
VALUES ($1, $2, $3, $4, $5, $6)
`
_, err := tx.Exec(ctx, query,
deliveryID, attempt.AttemptNumber, attempt.HTTPStatusCode,
attempt.ResponseBody, attempt.DurationMs, attempt.ErrorMessage,
)
if err != nil && !errors.Is(err, pgx.ErrNoRows) {
return fmt.Errorf("insert delivery attempt: %w", err)
}
return nil
}