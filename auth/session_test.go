package auth

import (
	"context"
	"encoding/gob"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/sessions"

	"github.com/juanfont/juango/types"
)

func init() {
	// The session store serialises these through gob, exactly as database.New does.
	gob.Register(types.User{})
	gob.Register(types.AdminModeState{})
	gob.Register(types.ImpersonationState{})
}

const testCookieName = "juango-test-session"

// stubUserStore is a minimal UserStore backed by an in-memory map.
type stubUserStore struct {
	users map[uuid.UUID]*types.User
}

func (s *stubUserStore) CreateOrUpdateUserFromClaim(claims *types.OIDCClaims) (*types.User, error) {
	return nil, nil
}

func (s *stubUserStore) UpdateLastLogin(ctx context.Context, userID uuid.UUID) error {
	return nil
}

func (s *stubUserStore) GetUserByID(ctx context.Context, userID uuid.UUID) (*types.User, error) {
	user, ok := s.users[userID]
	if !ok {
		return nil, types.NewHTTPError(http.StatusNotFound, "user not found", nil)
	}
	return user, nil
}

// impersonationFixture builds a middleware plus a request whose session is mid-impersonation.
// startedAgo controls how long ago the impersonation began, so callers can make it expired.
func impersonationFixture(t *testing.T, startedAgo time.Duration) (*SessionMiddleware, *http.Request, *types.User, *types.User) {
	t.Helper()

	store := newTestStore(t)

	admin := &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true}
	target := &types.User{ID: uuid.New(), Email: "user@test.local"}

	userStore := &stubUserStore{users: map[uuid.UUID]*types.User{
		admin.ID:  admin,
		target.ID: target,
	}}

	m := NewSessionMiddleware(store, testCookieName, userStore, nil, 30*time.Minute)

	// Build a session in the impersonating state and bake it into a request cookie.
	seedReq := httptest.NewRequest(http.MethodGet, "/", nil)
	seedRec := httptest.NewRecorder()

	session, err := store.Get(seedReq, testCookieName)
	if err != nil {
		t.Fatalf("seeding session: %v", err)
	}
	session.Values["logged"] = true
	session.Values["user_id"] = target.ID.String()
	session.Values["original_user_id"] = admin.ID.String()
	session.Values["impersonation_state"] = types.ImpersonationState{
		Enabled:         true,
		Since:           time.Now().Add(-startedAgo),
		Reason:          "debugging a support ticket",
		TargetUserID:    target.ID,
		TargetUserEmail: target.Email,
		OriginalAdminID: admin.ID,
	}
	if err := session.Save(seedReq, seedRec); err != nil {
		t.Fatalf("saving seeded session: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/whatever", nil)
	for _, c := range seedRec.Result().Cookies() {
		req.AddCookie(c)
	}

	return m, req, admin, target
}

// readBackSession decodes the session the middleware wrote to the response.
func readBackSession(t *testing.T, m *SessionMiddleware, rec *httptest.ResponseRecorder) *sessions.Session {
	t.Helper()

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected the middleware to write a session cookie, got none")
	}

	next := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		next.AddCookie(c)
	}

	session, err := m.sessionStore.Get(next, testCookieName)
	if err != nil {
		t.Fatalf("reading back session: %v", err)
	}
	return session
}

// An expired impersonation must be cleared and the original admin restored, and
// that cleanup must actually be persisted to the session cookie. Previously the
// save was attempted with a nil ResponseWriter, so it panicked and the session
// stayed stuck in the expired state, 401ing on every subsequent request.
func TestAuthenticateWithWriterClearsExpiredImpersonation(t *testing.T) {
	m, req, admin, _ := impersonationFixture(t, time.Hour)
	rec := httptest.NewRecorder()

	user, err := m.AuthenticateWithWriter(rec, req)
	if err == nil {
		t.Fatal("expected expired impersonation to be rejected, got nil error")
	}
	if user != nil {
		t.Fatalf("expected no user on rejection, got %v", user)
	}

	var httpErr types.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("expected types.HTTPError, got %T", err)
	}
	if httpErr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", httpErr.Code, http.StatusUnauthorized)
	}

	session := readBackSession(t, m, rec)

	if _, present := session.Values["impersonation_state"]; present {
		t.Error("impersonation_state should have been cleared from the session")
	}
	if _, present := session.Values["original_user_id"]; present {
		t.Error("original_user_id should have been cleared from the session")
	}
	if got := session.Values["user_id"]; got != admin.ID.String() {
		t.Errorf("user_id = %v, want the original admin %s", got, admin.ID)
	}
}

// The restored session must authenticate cleanly as the admin on the next request.
func TestAuthenticateAfterExpiredImpersonationRestoresAdmin(t *testing.T) {
	m, req, admin, _ := impersonationFixture(t, time.Hour)
	rec := httptest.NewRecorder()

	if _, err := m.AuthenticateWithWriter(rec, req); err == nil {
		t.Fatal("expected expired impersonation to be rejected")
	}

	next := httptest.NewRequest(http.MethodGet, "/api/whatever", nil)
	for _, c := range rec.Result().Cookies() {
		next.AddCookie(c)
	}

	user, err := m.AuthenticateWithWriter(httptest.NewRecorder(), next)
	if err != nil {
		t.Fatalf("expected the restored session to authenticate, got %v", err)
	}
	if user.ID != admin.ID {
		t.Errorf("authenticated as %s, want the original admin %s", user.ID, admin.ID)
	}
}

// A live impersonation must be left alone and resolve to the target user.
func TestAuthenticateWithWriterKeepsActiveImpersonation(t *testing.T) {
	m, req, _, target := impersonationFixture(t, time.Minute)
	rec := httptest.NewRecorder()

	user, err := m.AuthenticateWithWriter(rec, req)
	if err != nil {
		t.Fatalf("expected active impersonation to authenticate, got %v", err)
	}
	if user.ID != target.ID {
		t.Errorf("authenticated as %s, want the impersonated user %s", user.ID, target.ID)
	}
}

// Authenticate keeps the writerless signature for backwards compatibility; it must
// degrade to "cannot persist" rather than panicking on the nil ResponseWriter.
func TestAuthenticateWithoutWriterDoesNotPanic(t *testing.T) {
	m, req, _, _ := impersonationFixture(t, time.Hour)

	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("Authenticate panicked on expired impersonation: %v", p)
		}
	}()

	if _, err := m.Authenticate(req); err == nil {
		t.Fatal("expected expired impersonation to be rejected")
	}
}

// RequireAuth passes its ResponseWriter through, so the same cleanup happens there.
func TestRequireAuthClearsExpiredImpersonation(t *testing.T) {
	m, req, admin, _ := impersonationFixture(t, time.Hour)
	rec := httptest.NewRecorder()

	called := false
	handler := m.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	handler(rec, req)

	if called {
		t.Error("handler should not run once impersonation has expired")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	session := readBackSession(t, m, rec)
	if got := session.Values["user_id"]; got != admin.ID.String() {
		t.Errorf("user_id = %v, want the original admin %s", got, admin.ID)
	}
}

// Whether an impersonation is still good is decided once, when the request is
// authenticated. A request that got through as the impersonated user carries the
// mark even if the impersonation ran out a moment later: without it, what follows
// would take the request for the user's own, and write the audit log in their name.
func TestRequestLetThroughAsImpersonatedIsAlwaysMarked(t *testing.T) {
	admin, target := uuid.New(), uuid.New()
	session := sessions.NewSession(newTestStore(t), testCookieName)
	session.Values["impersonation_state"] = types.ImpersonationState{
		Enabled:         true,
		Since:           time.Now().Add(-time.Hour), // ran out since the request was authenticated
		TargetUserID:    target,
		TargetUserEmail: "user@test.local",
		OriginalAdminID: admin,
	}

	ctx := withImpersonation(context.Background(), session)

	if id, _, impersonating := GetImpersonationContext(ctx); !impersonating || id != target {
		t.Errorf("impersonating = %v as %s, want the request marked as impersonating %s", impersonating, id, target)
	}
	if got := GetActorIDForAudit(ctx); got != admin {
		t.Errorf("audit actor = %s, want the admin %s", got, admin)
	}

	// A session that is not in an impersonation leaves the request unmarked.
	plain := sessions.NewSession(newTestStore(t), testCookieName)
	if _, _, impersonating := GetImpersonationContext(withImpersonation(context.Background(), plain)); impersonating {
		t.Error("a request outside an impersonation is marked as one")
	}
}

// An impersonation is the admin's access, lent. When the admin loses theirs, by being
// deactivated or by no longer being an admin, the impersonation ends with it.
func TestImpersonationEndsWhenTheAdminLosesAccess(t *testing.T) {
	tests := []struct {
		name string
		lose func(admin *types.User)
	}{
		{"deactivated", func(admin *types.User) { admin.DeletedAt = types.NewNullTime(time.Now()) }},
		{"no longer an admin", func(admin *types.User) { admin.IsAdmin = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, req, admin, _ := impersonationFixture(t, time.Minute)
			cookie := req.Cookies()[0]
			tt.lose(admin)

			_, err := m.AuthenticateWithWriter(httptest.NewRecorder(), req)

			var httpErr types.HTTPError
			if !errors.As(err, &httpErr) || httpErr.Code != http.StatusUnauthorized {
				t.Fatalf("err = %v, want a 401", err)
			}
			if again := open(t, m.sessionStore, cookie); !again.IsNew {
				t.Error("the impersonation's session is still there")
			}
		})
	}
}
