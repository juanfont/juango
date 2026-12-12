package types

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

// APIToken is a token for the API under /api/v1. It acts as the user it belongs to,
// within its scopes. The token itself is never stored, only its SHA-256.
type APIToken struct {
	ID         uuid.UUID      `db:"id" json:"id"`
	UserID     uuid.UUID      `db:"user_id" json:"user_id"`
	Name       string         `db:"name" json:"name"`
	TokenHash  string         `db:"token_hash" json:"-"`
	TokenHint  string         `db:"token_hint" json:"token_hint"`
	Scopes     StringArray    `db:"scopes" json:"scopes"`
	ExpiresAt  time.Time      `db:"expires_at" json:"expires_at"`
	LastUsedAt sql.NullTime   `db:"last_used_at" json:"-"`
	LastUsedIP sql.NullString `db:"last_used_ip" json:"-"`
	CreatedAt  time.Time      `db:"created_at" json:"created_at"`
	RevokedAt  sql.NullTime   `db:"revoked_at" json:"-"`
}

// IsUsable reports whether the token is neither revoked nor expired at now.
func (t *APIToken) IsUsable(now time.Time) bool {
	return !t.RevokedAt.Valid && now.Before(t.ExpiresAt)
}

// APITokenWithOwner is a token with the user it belongs to, for the admin's list.
type APITokenWithOwner struct {
	APIToken
	UserEmail            string `db:"user_email"`
	UserName             string `db:"user_name"`
	UserIsServiceAccount bool   `db:"user_is_service_account"`
}

type apiTokenContextKey struct{}

// WithAPITokenID marks ctx as a request that came with the API token id. Audit log
// entries written with it say so, which tells a script's actions from a person's.
func WithAPITokenID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, apiTokenContextKey{}, id)
}

// APITokenIDFromContext is the API token the request came with, if it came with one.
func APITokenIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(apiTokenContextKey{}).(uuid.UUID)
	return id, ok
}
