package handler

import (
"encoding/json"
"errors"
"net/http"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/fikriandarlan/webhook-engine/internal/usecase"
"github.com/fikriandarlan/webhook-engine/pkg/response"
"github.com/google/uuid"
)

type EndpointHandler struct {
uc *usecase.EndpointUsecase
}

func NewEndpointHandler(uc *usecase.EndpointUsecase) *EndpointHandler {
return &EndpointHandler{uc: uc}
}

type registerEndpointRequest struct {
URL        string   `json:"url"`
EventTypes []string `json:"event_types"`
}

func (h *EndpointHandler) Register(w http.ResponseWriter, r *http.Request) {
var req registerEndpointRequest
if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
response.Error(w, http.StatusBadRequest, "format JSON tidak valid")
return
}

ep, err := h.uc.Register(r.Context(), usecase.RegisterEndpointInput{
URL:        req.URL,
EventTypes: req.EventTypes,
})
if err != nil {
if errors.Is(err, domain.ErrInvalidInput) {
response.Error(w, http.StatusBadRequest, err.Error())
return
}
response.Error(w, http.StatusInternalServerError, "gagal mendaftarkan endpoint")
return
}

response.JSON(w, http.StatusCreated, ep)
}

func (h *EndpointHandler) GetByID(w http.ResponseWriter, r *http.Request) {
idStr := r.PathValue("id")
id, err := uuid.Parse(idStr)
if err != nil {
response.Error(w, http.StatusBadRequest, "format UUID endpoint tidak valid")
return
}

ep, err := h.uc.GetByID(r.Context(), id)
if err != nil {
if errors.Is(err, domain.ErrNotFound) {
response.Error(w, http.StatusNotFound, "endpoint tidak ditemukan")
return
}
response.Error(w, http.StatusInternalServerError, "gagal mengambil data endpoint")
return
}

// Jangan ekspos secret_key saat GET ulang demi keamanan
ep.SecretKey = ""
response.JSON(w, http.StatusOK, ep)
}