package postgres

import (
"context"
"errors"
"fmt"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/google/uuid"
"github.com/jackc/pgx/v5"
"github.com/jackc/pgx/v5/pgxpool"
)

type EndpointRepo struct {
db *pgxpool.Pool
}

func NewEndpointRepo(db *pgxpool.Pool) *EndpointRepo {
return &EndpointRepo{db: db}
}

func (r *EndpointRepo) Create(ctx context.Context, ep *domain.Endpoint) error {
query := `
INSERT INTO endpoints (url, secret_key, event_types, is_active)
VALUES ($1, $2, $3, $4)
RETURNING id, created_at, updated_at
`
err := r.db.QueryRow(ctx, query, ep.URL, ep.SecretKey, ep.EventTypes, ep.IsActive).
Scan(&ep.ID, &ep.CreatedAt, &ep.UpdatedAt)
if err != nil {
return fmt.Errorf("insert endpoint: %w", err)
}
return nil
}

func (r *EndpointRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Endpoint, error) {
query := `
SELECT id, url, secret_key, event_types, is_active, created_at, updated_at
FROM endpoints
WHERE id = $1
`
var ep domain.Endpoint
err := r.db.QueryRow(ctx, query, id).Scan(
&ep.ID, &ep.URL, &ep.SecretKey, &ep.EventTypes, &ep.IsActive, &ep.CreatedAt, &ep.UpdatedAt,
)
if errors.Is(err, pgx.ErrNoRows) {
return nil, domain.ErrNotFound
}
if err != nil {
return nil, fmt.Errorf("get endpoint by id: %w", err)
}
return &ep, nil
}

func (r *EndpointRepo) ListActiveByEventType(ctx context.Context, eventType string) ([]domain.Endpoint, error) {
query := `
SELECT id, url, secret_key, event_types, is_active, created_at, updated_at
FROM endpoints
WHERE is_active = TRUE AND event_types @> ARRAY[$1]::text[]
`
rows, err := r.db.Query(ctx, query, eventType)
if err != nil {
return nil, fmt.Errorf("list active endpoints: %w", err)
}
defer rows.Close()

var endpoints []domain.Endpoint
for rows.Next() {
var ep domain.Endpoint
if err := rows.Scan(
&ep.ID, &ep.URL, &ep.SecretKey, &ep.EventTypes, &ep.IsActive, &ep.CreatedAt, &ep.UpdatedAt,
); err != nil {
return nil, fmt.Errorf("scan endpoint: %w", err)
}
endpoints = append(endpoints, ep)
}
return endpoints, rows.Err()
}