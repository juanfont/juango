package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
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
	maxServiceAccountName        = 100
	maxServiceAccountDescription = 500

	// serviceAccountDomain is where service accounts' addresses are. The .invalid
	// names never resolve, so the address can't receive mail or be someone's at the
	// identity provider.
	serviceAccountDomain = "service-accounts.invalid"
)

// ServiceAccountStore is what the service account endpoints need from the database.
type ServiceAccountStore interface {
	CreateServiceAccount(ctx context.Context, account *types.User) error
	ListServiceAccounts(ctx context.Context) ([]types.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*types.User, error)
	UpdateUser(ctx context.Context, user *types.User) error
}

// ServiceAccountHandlers are the endpoints admins manage service accounts with. A
// service account stands for a program: a CI job, an integration. It is a user that
// never signs in, so what it does is in the audit log under its own name, and it
// keeps working when the person who set it up leaves.
//
// Put the endpoints behind admin mode. The tokens a service account acts with are
// issued by apitoken.Handlers.ServiceAccountCreateHandler.
type ServiceAccountHandlers struct {
	store ServiceAccountStore
	audit auth.AuditLogger
}

// NewServiceAccountHandlers creates the service account endpoints.
func NewServiceAccountHandlers(store ServiceAccountStore, audit auth.AuditLogger) *ServiceAccountHandlers {
	return &ServiceAccountHandlers{store: store, audit: audit}
}

// ServiceAccountRequest is the body of POST /api/admin/service-accounts.
type ServiceAccountRequest struct {
	Name string `json:"name"`
	// Description says what the account is for and who answers for it.
	Description string `json:"description"`
}

// ServiceAccountResponse describes a service account.
type ServiceAccountResponse struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Active      bool       `json:"active"`
	CreatedAt   time.Time  `json:"created_at"`
	DisabledAt  *time.Time `json:"disabled_at"`
}

func toServiceAccountResponse(u *types.User) ServiceAccountResponse {
	resp := ServiceAccountResponse{
		ID:          u.ID,
		Name:        u.Name,
		Description: u.Description,
		Active:      u.IsActive(),
		CreatedAt:   u.CreatedAt,
	}
	if u.DeletedAt.Valid {
		resp.DisabledAt = &u.DeletedAt.Time
	}
	return resp
}

// ListHandler handles GET /api/admin/service-accounts.
func (h *ServiceAccountHandlers) ListHandler(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.store.ListServiceAccounts(r.Context())
	if err != nil {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusInternalServerError, "Failed to list service accounts", err))
		return
	}

	out := make([]ServiceAccountResponse, 0, len(accounts))
	for i := range accounts {
		out = append(out, toServiceAccountResponse(&accounts[i]))
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// CreateHandler handles POST /api/admin/service-accounts.
func (h *ServiceAccountHandlers) CreateHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req ServiceAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusBadRequest, "Invalid request body", err))
		return
	}
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)
	if name == "" || len(name) > maxServiceAccountName {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusBadRequest, "Name must be between 1 and 100 characters", nil))
		return
	}
	if description == "" || len(description) > maxServiceAccountDescription {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusBadRequest, "Say what the account is for and who answers for it, in up to 500 characters", nil))
		return
	}

	id := uuid.New()
	// Users have an address, and it is unique. A service account's is made up from
	// its name and ID.
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	account := &types.User{
		ID:               id,
		Email:            strings.Trim(slug+"-"+id.String()[:8], "-") + "@" + serviceAccountDomain,
		Name:             name,
		DisplayName:      name,
		IsServiceAccount: true,
		Description:      description,
		CreatedAt:        time.Now(),
	}
	if err := h.store.CreateServiceAccount(ctx, account); err != nil {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusInternalServerError, "Failed to create the service account", err))
		return
	}

	h.record(r, types.ActionServiceAccountCreated, account, map[string]any{"name": name, "description": description})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toServiceAccountResponse(account))
}

// DisableHandler handles DELETE /api/admin/service-accounts/{id}. A disabled account's
// tokens stop working at once. It stays in the list, since the audit log names it.
func (h *ServiceAccountHandlers) DisableHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusBadRequest, "Invalid service account ID", err))
		return
	}
	account, err := h.store.GetUserByID(ctx, id)
	if err != nil || !account.IsServiceAccount {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusNotFound, "Service account not found", err))
		return
	}
	if !account.IsActive() {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusConflict, "Service account already disabled", nil))
		return
	}

	account.DeletedAt = types.NewNullTime(time.Now())
	if err := h.store.UpdateUser(ctx, account); err != nil {
		types.WriteHTTPError(w, types.NewHTTPError(http.StatusInternalServerError, "Failed to disable the service account", err))
		return
	}

	h.record(r, types.ActionServiceAccountDisabled, account, map[string]any{"name": account.Name})

	w.WriteHeader(http.StatusNoContent)
}

func (h *ServiceAccountHandlers) record(r *http.Request, action string, account *types.User, changes map[string]any) {
	if h.audit == nil {
		return
	}
	entry := auth.NewAuditLogWithContext(r.Context(), action, types.ResourceTypeServiceAccount, account.ID.String()).
		WithChanges(changes).
		WithIPAddress(clientip.FromRequest(r)).
		WithUserAgent(r.UserAgent())
	if err := h.audit.CreateAuditLog(r.Context(), entry); err != nil {
		log.Error().Err(err).Str("action", action).Msg("Failed to create audit log for a service account")
	}
}
