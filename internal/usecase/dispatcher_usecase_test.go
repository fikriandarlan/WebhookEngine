package usecase_test

import (
"context"
"encoding/json"
"io"
"log/slog"
"net/http"
"net/http/httptest"
"sync"
"testing"
"time"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/fikriandarlan/webhook-engine/internal/usecase"
"github.com/fikriandarlan/webhook-engine/pkg/signer"
"github.com/google/uuid"
)

type mockDeliveryRepo struct {
mu          sync.Mutex
jobs        []domain.DeliveryJob
delivered   []uuid.UUID
retried     []domain.DeliveryStatus
lastRetryAt time.Time
}

func (m *mockDeliveryRepo) FetchAndLockPending(_ context.Context, _ int) ([]domain.DeliveryJob, error) {
m.mu.Lock()
defer m.mu.Unlock()
out := m.jobs
m.jobs = nil
return out, nil
}

func (m *mockDeliveryRepo) MarkDelivered(_ context.Context, id uuid.UUID, _ domain.DeliveryAttempt) error {
m.mu.Lock()
defer m.mu.Unlock()
m.delivered = append(m.delivered, id)
return nil
}

func (m *mockDeliveryRepo) ScheduleRetryOrDLQ(_ context.Context, _ uuid.UUID, nextStatus domain.DeliveryStatus, nextRetryAt time.Time, _ string, _ domain.DeliveryAttempt) error {
m.mu.Lock()
defer m.mu.Unlock()
m.retried = append(m.retried, nextStatus)
m.lastRetryAt = nextRetryAt
return nil
}

func (m *mockDeliveryRepo) ListByStatus(_ context.Context, _ domain.DeliveryStatus, _ int) ([]domain.Delivery, error) {
return nil, nil
}

func (m *mockDeliveryRepo) ResetForReplay(_ context.Context, _ uuid.UUID) error {
return nil
}

func TestDispatcherUsecase_DeliveryAndRetryFlow(t *testing.T) {
secret := "whsec_unit_test_secret"
payload := json.RawMessage(`{"event":"test"}`)

// Mock receiver: sukses untuk /ok, gagal 500 untuk /fail
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
body, _ := io.ReadAll(r.Body)
ts := r.Header.Get("X-Webhook-Timestamp")
sig := r.Header.Get("X-Webhook-Signature")

if !signer.Verify(secret, ts, body, sig) {
w.WriteHeader(http.StatusUnauthorized)
return
}

if r.URL.Path == "/fail" {
w.WriteHeader(http.StatusInternalServerError)
return
}
w.WriteHeader(http.StatusOK)
}))
defer srv.Close()

successID := uuid.New()
retryID := uuid.New()
dlqID := uuid.New()

repo := &mockDeliveryRepo{
jobs: []domain.DeliveryJob{
{
Delivery: domain.Delivery{ID: successID, AttemptCount: 0, MaxAttempts: 5},
Event:    domain.Event{EventType: "payment.success", Payload: payload},
Endpoint: domain.Endpoint{URL: srv.URL + "/ok", SecretKey: secret},
},
{
Delivery: domain.Delivery{ID: retryID, AttemptCount: 0, MaxAttempts: 5},
Event:    domain.Event{EventType: "payment.failed", Payload: payload},
Endpoint: domain.Endpoint{URL: srv.URL + "/fail", SecretKey: secret},
},
{
Delivery: domain.Delivery{ID: dlqID, AttemptCount: 4, MaxAttempts: 5},
Event:    domain.Event{EventType: "payment.dlq", Payload: payload},
Endpoint: domain.Endpoint{URL: srv.URL + "/fail", SecretKey: secret},
},
},
}

logger := slog.New(slog.NewTextHandler(io.Discard, nil))
dispatcher := usecase.NewDispatcherUsecase(repo, 2*time.Second, 3, 50*time.Millisecond, logger)

ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
defer cancel()

dispatcher.Start(ctx)

repo.mu.Lock()
defer repo.mu.Unlock()

if len(repo.delivered) != 1 || repo.delivered[0] != successID {
t.Fatalf("expected delivery %s to succeed, got %v", successID, repo.delivered)
}

if len(repo.retried) != 2 {
t.Fatalf("expected 2 failed deliveries (1 FAILED, 1 DEAD_LETTER), got %v", repo.retried)
}

hasFailed := false
hasDLQ := false
for _, st := range repo.retried {
if st == domain.StatusFailed {
hasFailed = true
}
if st == domain.StatusDeadLetter {
hasDLQ = true
}
}
if !hasFailed || !hasDLQ {
t.Errorf("expected both FAILED and DEAD_LETTER transitions, got %v", repo.retried)
}
}