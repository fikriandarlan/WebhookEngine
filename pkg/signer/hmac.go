package signer

import (
"crypto/hmac"
"crypto/sha256"
"encoding/hex"
"fmt"
)

func Sign(secret string, timestamp string, payload []byte) string {
mac := hmac.New(sha256.New, []byte(secret))
mac.Write([]byte(timestamp))
mac.Write([]byte("."))
mac.Write(payload)
return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func Verify(secret string, timestamp string, payload []byte, signature string) bool {
expected := Sign(secret, timestamp, payload)
return hmac.Equal([]byte(expected), []byte(signature))
}

func FormatSignedPayload(timestamp string, payload []byte) string {
return fmt.Sprintf("%s.%s", timestamp, string(payload))
}