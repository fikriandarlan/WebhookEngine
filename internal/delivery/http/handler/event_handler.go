package handler

import (
"encoding/json"
"errors"
"net/http"
"strconv"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/fikriandarlan/webhook-engine/internal/usecase"
"github.com/fikriandarlan/webhook-engine/pkg/response"
"github.com/google/uuid"
)

type EventHandler struct {
uc *usecase.EventUsecase
}

func NewEventHandler(uc *usecase.EventUsecase) *EventHandler {
return &EventHandler{uc: uc}
}

type publishEventRequest struct {
EventType string          `json:"event_type"`
Payload   json.RawMessage `json:"payload"`
}

func (h *EventHandler) Publish(w http.ResponseWriter, r *http.Request) {
idempotencyKey := r.Header.Get("Idempotency-Key")
if idempotencyKey == "" {
response.Error(w, http.StatusBadRequest, "header Idempotency-Key wajib disertakan")
return
}

var req publishEventRequest
if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
response.Error(w, http.StatusBadRequest, "format JSON tidak valid")
return
}

res, err := h.uc.Publish(r.Context(), usecase.PublishEventInput{
IdempotencyKey: idempotencyKey,
EventType:      req.EventType,
Payload:        req.Payload,
})
if err != nil {
if errors.Is(err, domain.ErrInvalidInput) {
response.Error(w, http.StatusBadRequest, err.Error())
return
}
response.Error(w, http.StatusInternalServerError, "gagal memproses event")
return
}

statusCode := http.StatusAccepted
if res.IdempotentHit {
statusCode = http.StatusOK
}
response.JSON(w, statusCode, res)
}

func (h *EventHandler) ListDeliveries(w http.ResponseWriter, r *http.Request) {
statusParam := r.URL.Query().Get("status")
if statusParam == "" {
statusParam = string(domain.StatusDeadLetter)
}

status := domain.DeliveryStatus(statusParam)
switch status {
case domain.StatusPending, domain.StatusProcessing, domain.StatusDelivered, domain.StatusFailed, domain.StatusDeadLetter:
default:
response.Error(w, http.StatusBadRequest, "status tidak valid (gunakan: PENDING, PROCESSING, DELIVERED, FAILED, DEAD_LETTER)")
return
}

limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
items, err := h.uc.ListDeliveriesByStatus(r.Context(), status, limit)
if err != nil {
response.Error(w, http.StatusInternalServerError, "gagal mengambil daftar delivery")
return
}

response.JSON(w, http.StatusOK, items)
}

func (h *EventHandler) ReplayDelivery(w http.ResponseWriter, r *http.Request) {
id, err := uuid.Parse(r.PathValue("id"))
if err != nil {
response.Error(w, http.StatusBadRequest, "format UUID delivery tidak valid")
return
}

if err := h.uc.ReplayDelivery(r.Context(), id); err != nil {
switch {
case errors.Is(err, domain.ErrNotFound):
response.Error(w, http.StatusNotFound, "delivery tidak ditemukan")
case errors.Is(err, domain.ErrInvalidReplayStatus):
response.Error(w, http.StatusConflict, err.Error())
default:
response.Error(w, http.StatusInternalServerError, "gagal menjadwalkan replay delivery")
}
return
}

response.JSON(w, http.StatusOK, map[string]string{
"message":     "delivery berhasil dijadwalkan ulang untuk dikirim segera",
"delivery_id": id.String(),
})
}