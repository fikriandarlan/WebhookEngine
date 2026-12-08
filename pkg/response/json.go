package response

import (
"encoding/json"
"net/http"
)

type Envelope struct {
Success bool   `json:"success"`
Data    any    `json:"data,omitempty"`
Error   string `json:"error,omitempty"`
}

func JSON(w http.ResponseWriter, status int, data any) {
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
_ = json.NewEncoder(w).Encode(Envelope{
Success: status >= 200 && status < 300,
Data:    data,
})
}

func Error(w http.ResponseWriter, status int, message string) {
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
_ = json.NewEncoder(w).Encode(Envelope{
Success: false,
Error:   message,
})
}