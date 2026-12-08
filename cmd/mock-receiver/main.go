package main

import (
"fmt"
"io"
"log/slog"
"net/http"
"os"

"github.com/fikriandarlan/webhook-engine/pkg/signer"
)

func main() {
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

port := os.Getenv("RECEIVER_PORT")
if port == "" {
port = "9090"
}

mux := http.NewServeMux()
mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
body, err := io.ReadAll(r.Body)
if err != nil {
http.Error(w, "failed to read body", http.StatusBadRequest)
return
}
defer r.Body.Close()

webhookID := r.Header.Get("X-Webhook-ID")
eventType := r.Header.Get("X-Webhook-Event")
timestamp := r.Header.Get("X-Webhook-Timestamp")
signature := r.Header.Get("X-Webhook-Signature")

// Ambil secret key dari environment variable saat menjalankan simulasi
secret := os.Getenv("WEBHOOK_SECRET")
isValid := false
if secret != "" {
isValid = signer.Verify(secret, timestamp, body, signature)
}

// Simulasi server klien sedang down jika URL mengandung ?fail=true
if r.URL.Query().Get("fail") == "true" {
logger.Warn("simulated failure (500) returned to webhook engine",
"webhook_id", webhookID,
"event", eventType,
"signature_valid", isValid,
)
w.WriteHeader(http.StatusInternalServerError)
_, _ = w.Write([]byte(`{"error":"simulated downstream server outage"}`))
return
}

if secret != "" && !isValid {
logger.Error("invalid HMAC signature rejected",
"webhook_id", webhookID,
"received_sig", signature,
)
http.Error(w, "invalid signature", http.StatusUnauthorized)
return
}

logger.Info("webhook received and verified successfully!",
"webhook_id", webhookID,
"event", eventType,
"signature_valid", isValid,
"payload", string(body),
)

w.Header().Set("Content-Type", "application/json")
w.WriteHeader(http.StatusOK)
_, _ = fmt.Fprintf(w, `{"received":true,"webhook_id":"%s"}`, webhookID)
})

logger.Info("mock webhook receiver listening", "port", port)
if err := http.ListenAndServe(":"+port, mux); err != nil {
logger.Error("receiver stopped", "error", err)
os.Exit(1)
}
}