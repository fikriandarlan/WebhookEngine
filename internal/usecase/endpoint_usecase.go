package usecase

import (
"context"
"crypto/rand"
"encoding/hex"
"fmt"
"net/url"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/google/uuid"
)

type EndpointUsecase struct {
repo domain.EndpointRepository
}

func NewEndpointUsecase(repo domain.EndpointRepository) *EndpointUsecase {
return &EndpointUsecase{repo: repo}
}

type RegisterEndpointInput struct {
URL        string
EventTypes []string
}

func (u *EndpointUsecase) Register(ctx context.Context, input RegisterEndpointInput) (*domain.Endpoint, error) {
parsedURL, err := url.ParseRequestURI(input.URL)
if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
return nil, fmt.Errorf("%w: URL harus menggunakan format http:// atau https://", domain.ErrInvalidInput)
}
if len(input.EventTypes) == 0 {
return nil, fmt.Errorf("%w: minimal 1 event_type wajib diisi", domain.ErrInvalidInput)
}

secret, err := generateWebhookSecret()
if err != nil {
return nil, fmt.Errorf("generate secret key: %w", err)
}

ep := &domain.Endpoint{
URL:        input.URL,
SecretKey:  secret,
EventTypes: input.EventTypes,
IsActive:   true,
}

if err := u.repo.Create(ctx, ep); err != nil {
return nil, err
}

return ep, nil
}

func (u *EndpointUsecase) GetByID(ctx context.Context, id uuid.UUID) (*domain.Endpoint, error) {
return u.repo.GetByID(ctx, id)
}

func generateWebhookSecret() (string, error) {
bytes := make([]byte, 28) // 28 bytes = 56 hex chars + 6 chars prefix ("whsec_") = 62 chars (aman di VARCHAR(64))
if _, err := rand.Read(bytes); err != nil {
return "", err
}
return "whsec_" + hex.EncodeToString(bytes), nil
}
