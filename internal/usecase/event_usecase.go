package usecase

import (
"context"
"encoding/json"
"errors"
"fmt"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/google/uuid"
)

type EventUsecase struct {
eventRepo    domain.EventRepository
endpointRepo domain.EndpointRepository
deliveryRepo domain.DeliveryRepository
}

func NewEventUsecase(
eventRepo domain.EventRepository,
endpointRepo domain.EndpointRepository,
deliveryRepo domain.DeliveryRepository,
) *EventUsecase {
return &EventUsecase{
eventRepo:    eventRepo,
endpointRepo: endpointRepo,
deliveryRepo: deliveryRepo,
}
}

type PublishEventInput struct {
IdempotencyKey string
EventType      string
Payload        json.RawMessage
}

type PublishEventResult struct {
Event           *domain.Event     `json:"event"`
DeliveriesCount int               `json:"deliveries_queued"`
Deliveries      []domain.Delivery `json:"deliveries,omitempty"`
IdempotentHit   bool              `json:"idempotent_hit"`
}

func (u *EventUsecase) Publish(ctx context.Context, input PublishEventInput) (*PublishEventResult, error) {
if input.IdempotencyKey == "" || input.EventType == "" {
return nil, fmt.Errorf("%w: idempotency_key dan event_type wajib diisi", domain.ErrInvalidInput)
}
if !json.Valid(input.Payload) {
return nil, fmt.Errorf("%w: payload harus berupa JSON yang valid", domain.ErrInvalidInput)
}

existing, err := u.eventRepo.GetByIdempotencyKey(ctx, input.IdempotencyKey)
if err == nil && existing != nil {
return &PublishEventResult{
Event:         existing,
IdempotentHit: true,
}, nil
}
if err != nil && !errors.Is(err, domain.ErrNotFound) {
return nil, err
}

endpoints, err := u.endpointRepo.ListActiveByEventType(ctx, input.EventType)
if err != nil {
return nil, err
}

endpointIDs := make([]uuid.UUID, 0, len(endpoints))
for _, ep := range endpoints {
endpointIDs = append(endpointIDs, ep.ID)
}

event := &domain.Event{
IdempotencyKey: input.IdempotencyKey,
EventType:      input.EventType,
Payload:        input.Payload,
}

deliveries, err := u.eventRepo.CreateWithDeliveries(ctx, event, endpointIDs)
if err != nil {
if errors.Is(err, domain.ErrDuplicateEvent) {
existingRetry, retryErr := u.eventRepo.GetByIdempotencyKey(ctx, input.IdempotencyKey)
if retryErr == nil {
return &PublishEventResult{
Event:         existingRetry,
IdempotentHit: true,
}, nil
}
}
return nil, err
}

return &PublishEventResult{
Event:           event,
DeliveriesCount: len(deliveries),
Deliveries:      deliveries,
IdempotentHit:   false,
}, nil
}

func (u *EventUsecase) ListDeliveriesByStatus(ctx context.Context, status domain.DeliveryStatus, limit int) ([]domain.Delivery, error) {
if limit <= 0 || limit > 100 {
limit = 50
}
return u.deliveryRepo.ListByStatus(ctx, status, limit)
}

func (u *EventUsecase) ReplayDelivery(ctx context.Context, deliveryID uuid.UUID) error {
return u.deliveryRepo.ResetForReplay(ctx, deliveryID)
}