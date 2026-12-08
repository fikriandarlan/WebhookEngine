package domain

import (
"context"
"encoding/json"
"time"

"github.com/google/uuid"
)

type DeliveryStatus string

const (
StatusPending    DeliveryStatus = "PENDING"
StatusProcessing DeliveryStatus = "PROCESSING"
StatusDelivered  DeliveryStatus = "DELIVERED"
StatusFailed     DeliveryStatus = "FAILED"
StatusDeadLetter DeliveryStatus = "DEAD_LETTER"
)

type Endpoint struct {
ID         uuid.UUID `json:"id"`
URL        string    `json:"url"`
SecretKey  string    `json:"secret_key,omitempty"`
EventTypes []string  `json:"event_types"`
IsActive   bool      `json:"is_active"`
CreatedAt  time.Time `json:"created_at"`
UpdatedAt  time.Time `json:"updated_at"`
}

type Event struct {
ID             uuid.UUID       `json:"id"`
IdempotencyKey string          `json:"idempotency_key"`
EventType      string          `json:"event_type"`
Payload        json.RawMessage `json:"payload"`
CreatedAt      time.Time       `json:"created_at"`
}

type Delivery struct {
ID           uuid.UUID      `json:"id"`
EventID      uuid.UUID      `json:"event_id"`
EndpointID   uuid.UUID      `json:"endpoint_id"`
Status       DeliveryStatus `json:"status"`
AttemptCount int            `json:"attempt_count"`
MaxAttempts  int            `json:"max_attempts"`
NextRetryAt  time.Time      `json:"next_retry_at"`
LastError    *string        `json:"last_error,omitempty"`
CreatedAt    time.Time      `json:"created_at"`
UpdatedAt    time.Time      `json:"updated_at"`
}

type DeliveryJob struct {
Delivery Delivery
Event    Event
Endpoint Endpoint
}

type DeliveryAttempt struct {
ID             uuid.UUID `json:"id"`
DeliveryID     uuid.UUID `json:"delivery_id"`
AttemptNumber  int       `json:"attempt_number"`
HTTPStatusCode *int      `json:"http_status_code,omitempty"`
ResponseBody   *string   `json:"response_body,omitempty"`
DurationMs     int       `json:"duration_ms"`
ErrorMessage   *string   `json:"error_message,omitempty"`
CreatedAt      time.Time `json:"created_at"`
}

type EndpointRepository interface {
Create(ctx context.Context, endpoint *Endpoint) error
GetByID(ctx context.Context, id uuid.UUID) (*Endpoint, error)
ListActiveByEventType(ctx context.Context, eventType string) ([]Endpoint, error)
}

type EventRepository interface {
CreateWithDeliveries(ctx context.Context, event *Event, endpointIDs []uuid.UUID) ([]Delivery, error)
GetByIdempotencyKey(ctx context.Context, key string) (*Event, error)
}

type DeliveryRepository interface {
FetchAndLockPending(ctx context.Context, limit int) ([]DeliveryJob, error)
MarkDelivered(ctx context.Context, deliveryID uuid.UUID, attempt DeliveryAttempt) error
ScheduleRetryOrDLQ(ctx context.Context, deliveryID uuid.UUID, nextStatus DeliveryStatus, nextRetryAt time.Time, lastError string, attempt DeliveryAttempt) error
ListByStatus(ctx context.Context, status DeliveryStatus, limit int) ([]Delivery, error)
ResetForReplay(ctx context.Context, deliveryID uuid.UUID) error
}