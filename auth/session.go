package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/sessions"
	"github.com/rs/zerolog/log"

	"github.com/juanfont/juango/types"
)

// ContextKey is a custom type for context keys to avoid collisions.
type ContextKey string

const (
	// ContextKeyUser is the context key for the authenticated user.
	ContextKeyUser ContextKey = "user"
	// ContextKeyImpersonationState is the context key for impersonation state.
	ContextKeyImpersonationState ContextKey = "impersonation_state"
	// ContextKeyOriginalAdminID is the context key for the original admin ID.
	ContextKeyOriginalAdminID ContextKey = "original_admin_id"
)

// SessionMiddleware provides session-based authentication middleware.
type SessionMiddleware struct {
	sessionStore     SessionStore
	cookieName       string
	userStore        UserStore
	auditLogger      AuditLogger
	adminModeTimeout time.Duration
}

// NewSessionMiddleware creates a new session middleware.
func NewSessionMiddleware(
	sessionStore SessionStore,
	cookieName string,
	userStore UserStore,
	auditLogger AuditLogger,
	adminModeTimeout time.Duration,
) *SessionMiddleware {
	return &SessionMiddleware{
		sessionStore:     sessionStore,
		cookieName:       cookieName,
		userStore:        userStore,
		auditLogger:      auditLogger,
		adminModeTimeout: adminModeTimeout,
	}
}

// Authenticate validates the session and returns the user, or an error.
//
// Prefer AuthenticateWithWriter where a http.ResponseWriter is available: without
// one, cleanup of an expired impersonation cannot be written back to the session
// cookie, so the session stays stuck in the expired state.
func (m *SessionMiddleware) Authenticate(r *http.Request) (*types.User, error) {
	return m.AuthenticateWithWriter(nil, r)
}

// AuthenticateWithWriter validates the session and returns the user, or an error.
// The writer is used to persist session changes made during authentication (i.e.
// restoring the original user when an impersonation has expired). It may be nil.
func (m *SessionMiddleware) AuthenticateWithWriter(w http.ResponseWriter, r *http.Request) (*types.User, error) {
	session, err := getSession(m.sessionStore, w, r, m.cookieName)
	if err != nil {
		return nil, types.NewHTTPError(http.StatusInternalServerError, "Failed to get session", err)
	}

	logged, ok := session.Values["logged"].(bool)
	if !ok || !logged {
		log.Warn().
			Str("path", r.URL.Path).
			Msg("Authentication required")
		return nil, types.NewHTTPError(http.StatusUnauthorized, "Authentication required", nil)
	}

	// Check if impersonation is active and handle expiration
	if impState, ok := session.Values["impersonation_state"].(types.ImpersonationState); ok && impState.Enabled {
		if impState.IsExpired(m.adminModeTimeout) {
			log.Warn().
				Str("admin_id", impState.OriginalAdminID.String()).
				Str("target_user_id", impState.TargetUserID.String()).
				Msg("Impersonation session expired, restoring original user")

			if originalUserIDStr, ok := session.Values["original_user_id"].(string); ok {
				session.Values["user_id"] = originalUserIDStr
				delete(session.Values, "impersonation_state")
				delete(session.Values, "original_user_id")

				// Back to the admin is more than the impersonated user could do, so the
				// session gets a new ID.
				if w != nil {
					if err := m.sessionStore.Renew(r, w, session); err != nil {
						log.Error().Err(err).Msg("Failed to save session while restoring user after expired impersonation")
					}
				} else {
					log.Warn().Msg("No response writer available; expired impersonation state could not be cleared from the session")
				}

				// Log expiration
				if m.auditLogger != nil {
					ctx := r.Context()
					auditLog := types.NewAuditLog(
						&types.NullUUID{UUID: impState.OriginalAdminID, Valid: true},
						types.ActionImpersonationExpired,
						types.ResourceTypeUser,
						impState.TargetUserID.String(),
					).WithChanges(map[string]interface{}{
						"target_user_id":    impState.TargetUserID.String(),
						"target_user_email": impState.TargetUserEmail,
						"reason":            impState.Reason,
						"duration":          impState.Duration().String(),
					})
					m.auditLogger.CreateAuditLog(ctx, auditLog)
				}
			}

			return nil, types.NewHTTPError(http.StatusUnauthorized, "Impersonation session expired", nil)
		}

		// The impersonation is the admin's access, lent: it ends when the admin's does.
		if err := impersonatorMay(r.Context(), m.userStore, impState); err != nil {
			m.end(w, r, session)
			return nil, types.NewHTTPError(http.StatusUnauthorized, "Impersonation ended", err)
		}
	}

	userIDStr, ok := session.Values["user_id"].(string)
	if !ok {
		return nil, types.NewHTTPError(http.StatusUnauthorized, "Invalid session", nil)
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, types.NewHTTPError(http.StatusUnauthorized, "Invalid user ID in session", nil)
	}

	user, err := m.userStore.GetUserByID(r.Context(), userID)
	if err != nil {
		return nil, types.NewHTTPError(http.StatusUnauthorized, "User not found", err)
	}

	// Taking someone's access away ends the session they already have.
	if err := mayHaveSession(user); err != nil {
		m.end(w, r, session)
		return nil, types.NewHTTPError(http.StatusUnauthorized, "Account is deactivated", err)
	}

	return user, nil
}

// end ends a session whose user may not have one. Without a writer it can't be ended,
// and is only refused.
func (m *SessionMiddleware) end(w http.ResponseWriter, r *http.Request, session *sessions.Session) {
	if w == nil {
		return
	}
	if err := m.sessionStore.Delete(r, w, session); err != nil {
		log.Error().Err(err).Msg("Failed to end the session of a user who may not have one")
	}
}

// impersonatorMay says whether the admin behind an impersonation may still
// impersonate: they are there, may have a session of their own, and are an admin.
func impersonatorMay(ctx context.Context, users UserStore, state types.ImpersonationState) error {
	admin, err := users.GetUserByID(ctx, state.OriginalAdminID)
	if err != nil {
		return err
	}
	if err := mayHaveSession(admin); err != nil {
		return err
	}
	if !admin.IsAdmin {
		return types.NewHTTPError(http.StatusForbidden, "The impersonating user is no longer an admin", nil)
	}
	return nil
}

// mayHaveSession says whether user may be signed in at all: neither start a session
// nor keep one. A deactivated user may not, and neither may a service account, which
// acts through API tokens only.
func mayHaveSession(user *types.User) error {
	if !user.IsActive() {
		return types.NewHTTPError(http.StatusForbidden, "This account is deactivated", nil)
	}
	if user.IsServiceAccount {
		return types.NewHTTPError(http.StatusForbidden, "Service accounts can't sign in", nil)
	}
	return nil
}

// RequireAuth returns middleware that requires authentication.
func (m *SessionMiddleware) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := m.AuthenticateWithWriter(w, r)
		if err != nil {
			types.WriteHTTPError(w, err)
			return
		}

		ctx := context.WithValue(r.Context(), ContextKeyUser, user)
		if session, _ := m.sessionStore.Get(r, m.cookieName); session != nil {
			ctx = withImpersonation(ctx, session)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// withImpersonation marks ctx as an impersonated request when the session is in an
// impersonation. Whether the impersonation is still good was decided once, when the
// request was authenticated. A request let through as the impersonated user always
// carries the mark: checking the clock again here would let one through unmarked at
// the moment the impersonation runs out, and what follows would take it for the
// user's own.
func withImpersonation(ctx context.Context, session *sessions.Session) context.Context {
	impState, ok := session.Values["impersonation_state"].(types.ImpersonationState)
	if !ok || !impState.Enabled {
		return ctx
	}
	ctx = context.WithValue(ctx, ContextKeyImpersonationState, impState)
	return context.WithValue(ctx, ContextKeyOriginalAdminID, impState.OriginalAdminID)
}

// RequireAuthHandler wraps an http.Handler with authentication.
// Redirects to /login on authentication failure.
func (m *SessionMiddleware) RequireAuthHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := m.AuthenticateWithWriter(w, r)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), ContextKeyUser, user)
		if session, _ := m.sessionStore.Get(r, m.cookieName); session != nil {
			ctx = withImpersonation(ctx, session)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireAdmin returns middleware that requires admin privileges.
func (m *SessionMiddleware) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := r.Context().Value(ContextKeyUser).(*types.User)
		if !user.IsAdmin {
			log.Error().
				Str("user_id", user.ID.String()).
				Str("email", user.Email).
				Str("path", r.URL.Path).
				Msg("User is not an admin")
			types.WriteHTTPError(w, types.NewHTTPError(http.StatusForbidden, "Admin privileges required", nil))
			return
		}
		next.ServeHTTP(w, r)
	}
}

// RequireAdminMode returns middleware that requires admin mode to be enabled.
func (m *SessionMiddleware) RequireAdminMode(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := r.Context().Value(ContextKeyUser).(*types.User)
		if !user.IsAdmin {
			log.Error().
				Str("user_id", user.ID.String()).
				Str("email", user.Email).
				Str("path", r.URL.Path).
				Msg("User is not an admin")
			types.WriteHTTPError(w, types.NewHTTPError(http.StatusForbidden, "Admin privileges required", nil))
			return
		}

		session, err := m.sessionStore.Get(r, m.cookieName)
		if err != nil {
			types.WriteHTTPError(w, types.NewHTTPError(http.StatusInternalServerError, "Failed to get session", err))
			return
		}

		adminState, ok := session.Values["admin_mode"].(types.AdminModeState)
		if !ok || !adminState.Enabled {
			log.Error().
				Str("user_id", user.ID.String()).
				Str("email", user.Email).
				Str("path", r.URL.Path).
				Msg("Admin mode must be enabled to perform this action")
			types.WriteHTTPError(w, types.NewHTTPError(http.StatusForbidden, "Admin mode must be enabled to perform this action", nil))
			return
		}

		// Check if admin mode has expired
		if adminState.IsExpired(m.adminModeTimeout) {
			delete(session.Values, "admin_mode")
			session.Save(r, w)
			types.WriteHTTPError(w, types.NewHTTPError(http.StatusForbidden, "Admin mode session expired. Please re-enable admin mode.", nil))
			return
		}

		next.ServeHTTP(w, r)
	}
}

// GetUserFromContext retrieves the user from the request context.
func GetUserFromContext(ctx context.Context) *types.User {
	user, ok := ctx.Value(ContextKeyUser).(*types.User)
	if !ok {
		return nil
	}
	return user
}

// GetActorIDForAudit returns the correct user ID for audit logging.
// If impersonation is active, it returns the admin's ID.
func GetActorIDForAudit(ctx context.Context) uuid.UUID {
	if originalAdminID, ok := ctx.Value(ContextKeyOriginalAdminID).(uuid.UUID); ok && originalAdminID != uuid.Nil {
		return originalAdminID
	}

	if user, ok := ctx.Value(ContextKeyUser).(*types.User); ok {
		return user.ID
	}

	return uuid.Nil
}

// GetImpersonationContext returns impersonation details if active.
func GetImpersonationContext(ctx context.Context) (uuid.UUID, string, bool) {
	if impState, ok := ctx.Value(ContextKeyImpersonationState).(types.ImpersonationState); ok {
		return impState.TargetUserID, impState.TargetUserEmail, true
	}
	return uuid.Nil, "", false
}

// NewAuditLogWithContext creates an audit log with automatic impersonation handling.
func NewAuditLogWithContext(
	ctx context.Context,
	action string,
	resourceType string,
	resourceID string,
) *types.AuditLog {
	actorID := GetActorIDForAudit(ctx)
	var actorIDPtr *types.NullUUID
	if actorID != uuid.Nil {
		actorIDPtr = &types.NullUUID{UUID: actorID, Valid: true}
	}
	auditLog := types.NewAuditLog(actorIDPtr, action, resourceType, resourceID)

	// Add impersonation metadata if active
	if impersonatedUserID, impersonatedUserEmail, isImpersonating := GetImpersonationContext(ctx); isImpersonating {
		currentUser := ctx.Value(ContextKeyUser).(*types.User)

		existingChanges := make(map[string]interface{})
		existingChanges["_impersonation"] = map[string]interface{}{
			"impersonated_user_id":    impersonatedUserID.String(),
			"impersonated_user_email": impersonatedUserEmail,
			"impersonated_user_name":  currentUser.DisplayName,
			"performed_by_admin_id":   actorID.String(),
		}
		auditLog = auditLog.WithChanges(existingChanges)
	}

	return auditLog
}
