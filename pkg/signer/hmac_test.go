package signer_test

import (
"testing"

"github.com/fikriandarlan/webhook-engine/pkg/signer"
)

func TestSignAndVerify(t *testing.T) {
secret := "whsec_test_secret_key_12345"
timestamp := "1733630000"
payload := []byte(`{"order_id":"INV-001","amount":150000}`)

validSig := signer.Sign(secret, timestamp, payload)

tests := []struct {
name      string
secret    string
timestamp string
payload   []byte
signature string
want      bool
}{
{
name:      "valid signature matches",
secret:    secret,
timestamp: timestamp,
payload:   payload,
signature: validSig,
want:      true,
},
{
name:      "tampered payload rejected",
secret:    secret,
timestamp: timestamp,
payload:   []byte(`{"order_id":"INV-001","amount":999999}`),
signature: validSig,
want:      false,
},
{
name:      "tampered timestamp rejected",
secret:    secret,
timestamp: "1733639999",
payload:   payload,
signature: validSig,
want:      false,
},
{
name:      "wrong secret rejected",
secret:    "whsec_wrong_secret",
timestamp: timestamp,
payload:   payload,
signature: validSig,
want:      false,
},
}

for _, tc := range tests {
t.Run(tc.name, func(t *testing.T) {
got := signer.Verify(tc.secret, tc.timestamp, tc.payload, tc.signature)
if got != tc.want {
t.Errorf("Verify() = %v, want %v", got, tc.want)
}
})
}
}