package http

import (
"log/slog"
"net/http"

"github.com/fikriandarlan/webhook-engine/internal/delivery/http/handler"
"github.com/fikriandarlan/webhook-engine/internal/delivery/http/middleware"
"github.com/fikriandarlan/webhook-engine/pkg/response"
)

func NewRouter(
endpointHandler *handler.EndpointHandler,
eventHandler *handler.EventHandler,
logger *slog.Logger,
) http.Handler {
mux := http.NewServeMux()

mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
})

mux.HandleFunc("POST /api/v1/endpoints", endpointHandler.Register)
mux.HandleFunc("GET /api/v1/endpoints/{id}", endpointHandler.GetByID)

mux.HandleFunc("POST /api/v1/events", eventHandler.Publish)
mux.HandleFunc("GET /api/v1/deliveries", eventHandler.ListDeliveries)
mux.HandleFunc("POST /api/v1/deliveries/{id}/replay", eventHandler.ReplayDelivery)

return middleware.RequestLogger(logger)(mux)
}