package apitoken

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/rs/zerolog/log"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/clientip"
	"github.com/juanfont/juango/types"
)

const (
	maxUsableTokens = 20  // per user, counting those neither revoked nor expired
	maxNameLength   = 100 // bytes
	maxLifetimeDays = 365
)

// ManageStore is what the token endpoints need from the database. It answers with
// ErrNotFound for a token that isn't there and ErrAlreadyRevoked for one revoked twice.
type ManageStore interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (*types.User, error)
	CreateAPIToken(ctx context.Context, tok *types.APIToken) (*types.APIToken, error)
	GetAPITokenByID(ctx context.Context, id uuid.UUID) (*types.APIToken, error)
	ListAPITokensByUser(ctx context.Context, userID uuid.UUID) ([]types.APIToken, error)
	ListAllAPITokens(ctx context.Context) ([]types.APITokenWithOwner, error)
	RevokeAPIToken(ctx context.Context, id uuid.UUID) error
}

// Handlers are the endpoints people manage tokens with. They are for signed-in
// people: put them behind the session middleware, and the admin ones behind admin
// mode. None of them takes an API token.
type Handlers struct {
	prefix Prefix
	scopes Scopes
	store  ManageStore
	audit  auth.AuditLogger
}

// NewHandlers returns the token endpoints for tokens that start with prefix and can
// be limited to scopes.
func NewHandlers(prefix Prefix, scopes Scopes, store ManageStore, audit auth.AuditLogger) *Handlers {
	return &Handlers{prefix: prefix, scopes: scopes, store: store, audit: audit}
}

// CreateRequest is the body of POST /api/tokens.
type CreateRequest struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays int      `json:"expires_in_days"`
}

// TokenResponse describes a token, without anything secret.
type TokenResponse struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	TokenHint  string     `json:"token_hint"`
	Scopes     []string   `json:"scopes"`
	Status     string     `json:"status"` // active, expired or revoked
	ExpiresAt  time.Time  `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	LastUsedIP string     `json:"last_used_ip,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// CreateResponse carries the token itself, the one time it is shown.
type CreateResponse struct {
	Token    string        `json:"token"`
	APIToken TokenResponse `json:"api_token"`
}

// AdminTokenResponse is a token with its owner, for the admin's list.
type AdminTokenResponse struct {
	TokenResponse
	UserID               uuid.UUID `json:"user_id"`
	UserEmail            string    `json:"user_email"`
	UserName             string    `json:"user_name"`
	UserIsServiceAccount bool      `json:"user_is_service_account"`
}

func toResponse(t *types.APIToken, now time.Time) TokenResponse {
	resp := TokenResponse{
		ID:        t.ID,
		Name:      t.Name,
		TokenHint: t.TokenHint,
		Scopes:    append([]string{}, t.Scopes...),
		ExpiresAt: t.ExpiresAt,
		CreatedAt: t.CreatedAt,
	}
	switch {
	case t.RevokedAt.Valid:
		resp.Status = "revoked"
		resp.RevokedAt = &t.RevokedAt.Time
	case !t.IsUsable(now):
		resp.Status = "expired"
	default:
		resp.Status = "active"
	}
	if t.LastUsedAt.Valid {
		resp.LastUsedAt = &t.LastUsedAt.Time
		resp.LastUsedIP = t.LastUsedIP.String
	}
	return resp
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string, err error) {
	types.WriteHTTPError(w, types.NewHTTPError(status, msg, err))
}

// ScopesHandler handles GET /api/tokens/scopes: what a token can be limited to.
func (h *Handlers) ScopesHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.scopes)
}

// ListHandler handles GET /api/tokens: the caller's own tokens.
func (h *Handlers) ListHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.GetUserFromContext(ctx)

	tokens, err := h.store.ListAPITokensByUser(ctx, user.ID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Failed to list API tokens", err)
		return
	}
	now := time.Now()
	out := make([]TokenResponse, 0, len(tokens))
	for i := range tokens {
		out = append(out, toResponse(&tokens[i], now))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateHandler handles POST /api/tokens: a new token for the caller.
func (h *Handlers) CreateHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.GetUserFromContext(ctx)

	// A token made during an impersonation would outlive it.
	if _, _, impersonating := auth.GetImpersonationContext(ctx); impersonating {
		fail(w, http.StatusForbidden, "API tokens cannot be created while impersonating a user", nil)
		return
	}

	var req CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	h.create(w, r, user, req)
}

// ServiceAccountCreateHandler handles POST /api/admin/service-accounts/{id}/tokens: a
// new token for a service account, issued by an admin. A service account never signs
// in, so it can't make its own.
//
// It is only for service accounts. An admin can't mint a token that acts as a person.
func (h *Handlers) ServiceAccountCreateHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		fail(w, http.StatusBadRequest, "Invalid service account ID", err)
		return
	}
	account, err := h.store.GetUserByID(r.Context(), id)
	if err != nil || !account.IsServiceAccount {
		fail(w, http.StatusNotFound, "Service account not found", err)
		return
	}
	if !account.IsActive() {
		fail(w, http.StatusConflict, "The service account is disabled", nil)
		return
	}

	var req CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	h.create(w, r, account, req)
}

// create makes a token that belongs to owner and answers with it.
func (h *Handlers) create(w http.ResponseWriter, r *http.Request, owner *types.User, req CreateRequest) {
	ctx := r.Context()

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > maxNameLength {
		fail(w, http.StatusBadRequest, fmt.Sprintf("Name must be between 1 and %d characters", maxNameLength), nil)
		return
	}
	if req.ExpiresInDays < 1 || req.ExpiresInDays > maxLifetimeDays {
		fail(w, http.StatusBadRequest, fmt.Sprintf("Expiry must be between 1 and %d days", maxLifetimeDays), nil)
		return
	}
	scopes, err := h.scopes.Parse(req.Scopes)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error(), err)
		return
	}

	now := time.Now()
	existing, err := h.store.ListAPITokensByUser(ctx, owner.ID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Failed to count API tokens", err)
		return
	}
	usable := 0
	for i := range existing {
		if existing[i].IsUsable(now) {
			usable++
		}
	}
	if usable >= maxUsableTokens {
		fail(w, http.StatusConflict, fmt.Sprintf("The maximum of %d active API tokens is reached. Revoke one first.", maxUsableTokens), nil)
		return
	}

	gen := h.prefix.Generate()
	names := make(types.StringArray, len(scopes))
	for i, s := range scopes {
		names[i] = string(s)
	}
	tok, err := h.store.CreateAPIToken(ctx, &types.APIToken{
		UserID:    owner.ID,
		Name:      name,
		TokenHash: gen.Hash,
		TokenHint: gen.Hint,
		Scopes:    names,
		ExpiresAt: now.AddDate(0, 0, req.ExpiresInDays),
		CreatedAt: now,
	})
	if err != nil {
		fail(w, http.StatusInternalServerError, "Failed to store API token", err)
		return
	}

	h.record(r, types.ActionAPITokenCreated, tok, map[string]any{
		"name":          tok.Name,
		"scopes":        []string(tok.Scopes),
		"expires_at":    tok.ExpiresAt.Format(time.RFC3339),
		"owner_user_id": owner.ID.String(),
	})

	writeJSON(w, http.StatusCreated, CreateResponse{Token: gen.Plaintext, APIToken: toResponse(tok, now)})
}

// RevokeHandler handles DELETE /api/tokens/{id}: one of the caller's own tokens.
func (h *Handlers) RevokeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.GetUserFromContext(ctx)

	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		fail(w, http.StatusBadRequest, "Invalid token ID", err)
		return
	}
	tok, err := h.store.GetAPITokenByID(ctx, id)
	// Someone else's token is not found, so token IDs can't be probed.
	if err != nil || tok.UserID != user.ID {
		fail(w, http.StatusNotFound, "API token not found", err)
		return
	}
	h.revoke(w, r, tok, nil)
}

// AdminListHandler handles GET /api/admin/tokens: every token, with its owner.
func (h *Handlers) AdminListHandler(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.store.ListAllAPITokens(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, "Failed to list API tokens", err)
		return
	}
	now := time.Now()
	out := make([]AdminTokenResponse, 0, len(tokens))
	for i := range tokens {
		out = append(out, AdminTokenResponse{
			TokenResponse:        toResponse(&tokens[i].APIToken, now),
			UserID:               tokens[i].UserID,
			UserEmail:            tokens[i].UserEmail,
			UserName:             tokens[i].UserName,
			UserIsServiceAccount: tokens[i].UserIsServiceAccount,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// AdminRevokeHandler handles DELETE /api/admin/tokens/{id}: anyone's token.
func (h *Handlers) AdminRevokeHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		fail(w, http.StatusBadRequest, "Invalid token ID", err)
		return
	}
	tok, err := h.store.GetAPITokenByID(r.Context(), id)
	if err != nil {
		fail(w, http.StatusNotFound, "API token not found", err)
		return
	}
	h.revoke(w, r, tok, map[string]any{"owner_user_id": tok.UserID.String(), "by_admin": true})
}

func (h *Handlers) revoke(w http.ResponseWriter, r *http.Request, tok *types.APIToken, extra map[string]any) {
	if err := h.store.RevokeAPIToken(r.Context(), tok.ID); err != nil {
		switch {
		case errors.Is(err, ErrAlreadyRevoked):
			fail(w, http.StatusConflict, "API token already revoked", err)
		case errors.Is(err, ErrNotFound):
			fail(w, http.StatusNotFound, "API token not found", err)
		default:
			fail(w, http.StatusInternalServerError, "Failed to revoke API token", err)
		}
		return
	}

	changes := map[string]any{"name": tok.Name}
	for k, v := range extra {
		changes[k] = v
	}
	h.record(r, types.ActionAPITokenRevoked, tok, changes)

	w.WriteHeader(http.StatusNoContent)
}

// record writes what was done to a token to the audit log. The token itself and its
// hash never go there.
func (h *Handlers) record(r *http.Request, action string, tok *types.APIToken, changes map[string]any) {
	if h.audit == nil {
		return
	}
	entry := auth.NewAuditLogWithContext(r.Context(), action, types.ResourceTypeAPIToken, tok.ID.String()).
		WithChanges(changes).
		WithIPAddress(clientip.FromRequest(r)).
		WithUserAgent(r.UserAgent())
	if err := h.audit.CreateAuditLog(r.Context(), entry); err != nil {
		log.Error().Err(err).Str("action", action).Str("token_id", tok.ID.String()).Msg("Failed to create audit log for an API token")
	}
}
