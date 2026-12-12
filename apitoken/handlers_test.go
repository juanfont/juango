package apitoken

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/types"
)

func (s *memStore) CreateAPIToken(_ context.Context, tok *types.APIToken) (*types.APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tok.ID == uuid.Nil {
		tok.ID = uuid.New()
	}
	s.tokens[tok.ID] = tok
	return tok, nil
}

func (s *memStore) GetAPITokenByID(_ context.Context, id uuid.UUID) (*types.APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tok, ok := s.tokens[id]; ok {
		copied := *tok
		return &copied, nil
	}
	return nil, ErrNotFound
}

func (s *memStore) ListAPITokensByUser(_ context.Context, userID uuid.UUID) ([]types.APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []types.APIToken{}
	for _, tok := range s.tokens {
		if tok.UserID == userID {
			out = append(out, *tok)
		}
	}
	return out, nil
}

func (s *memStore) ListAllAPITokens(context.Context) ([]types.APITokenWithOwner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []types.APITokenWithOwner{}
	for _, tok := range s.tokens {
		out = append(out, types.APITokenWithOwner{APIToken: *tok, UserEmail: s.users[tok.UserID].Email, UserName: s.users[tok.UserID].DisplayName})
	}
	return out, nil
}

func (s *memStore) RevokeAPIToken(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, ok := s.tokens[id]
	switch {
	case !ok:
		return ErrNotFound
	case tok.RevokedAt.Valid:
		return ErrAlreadyRevoked
	}
	tok.RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}
	return nil
}

// auditTrail keeps the audit log entries the handlers write.
type auditTrail struct{ logs []*types.AuditLog }

func (a *auditTrail) CreateAuditLog(_ context.Context, l *types.AuditLog) error {
	a.logs = append(a.logs, l)
	return nil
}

// last is the newest entry, which must be of the action.
func (a *auditTrail) last(t *testing.T, action string) *types.AuditLog {
	t.Helper()
	if len(a.logs) == 0 || a.logs[len(a.logs)-1].Action != action {
		t.Fatalf("the audit log's last entry is not %s: %d entries", action, len(a.logs))
	}
	return a.logs[len(a.logs)-1]
}

type handlerFixture struct {
	t     *testing.T
	store *memStore
	audit *auditTrail
	h     *Handlers
	user  *types.User
	other *types.User
}

func newHandlerFixture(t *testing.T) *handlerFixture {
	store := newMemStore()
	audit := &auditTrail{}
	return &handlerFixture{
		t: t, store: store, audit: audit,
		h:     NewHandlers(testPrefix, testScopes, store, audit),
		user:  store.addUser("user@test.local"),
		other: store.addUser("other@test.local"),
	}
}

// do runs a handler as user, signed in with a session, and returns the response.
func (f *handlerFixture) do(handler http.HandlerFunc, user *types.User, body any, vars map[string]string) *httptest.ResponseRecorder {
	f.t.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			f.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/", &buf)
	r = r.WithContext(context.WithValue(r.Context(), auth.ContextKeyUser, user))
	if vars != nil {
		r = mux.SetURLVars(r, vars)
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding the response: %v: %s", err, w.Body)
	}
	return v
}

func validRequest() CreateRequest {
	return CreateRequest{Name: "reporting script", Scopes: []string{"items:read"}, ExpiresInDays: 30}
}

func TestCreateGivesTheTokenOnceAndKeepsOnlyItsHash(t *testing.T) {
	f := newHandlerFixture(t)

	w := f.do(f.h.CreateHandler, f.user, validRequest(), nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	created := decode[CreateResponse](t, w)

	if err := testPrefix.Validate(created.Token); err != nil {
		t.Fatalf("the token given back is not one: %v", err)
	}
	if created.APIToken.Status != "active" || created.APIToken.Name != "reporting script" {
		t.Errorf("api_token = %+v", created.APIToken)
	}
	if got := created.APIToken.ExpiresAt.Sub(time.Now()); got < 29*24*time.Hour || got > 31*24*time.Hour {
		t.Errorf("expires in %v, want 30 days", got)
	}

	stored := f.store.tokens[created.APIToken.ID]
	if stored == nil || stored.UserID != f.user.ID {
		t.Fatalf("stored token = %+v, want one of the user's", stored)
	}
	if stored.TokenHash != Hash(created.Token) {
		t.Error("what is stored is not the token's hash")
	}
	if !strings.HasSuffix(created.Token, stored.TokenHint) {
		t.Errorf("hint %q is not the token's end", stored.TokenHint)
	}

	// The token works as its owner would use it.
	if w, seen := call(NewAuth(testPrefix, "acme", f.store), "items:read", "Bearer "+created.Token); seen == nil {
		t.Errorf("the new token is refused: %d %s", w.Code, w.Body)
	}

	entry := f.audit.last(t, types.ActionAPITokenCreated)
	if entry.ResourceID != stored.ID.String() || entry.ActorUserID.UUID != f.user.ID {
		t.Errorf("audit entry = %+v", entry)
	}
	if strings.Contains(mustJSON(t, entry), created.Token) {
		t.Error("the audit log holds the token")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCreateRefusesBadRequests(t *testing.T) {
	tests := []struct {
		name   string
		change func(*CreateRequest)
	}{
		{"no name", func(r *CreateRequest) { r.Name = "   " }},
		{"a name too long", func(r *CreateRequest) { r.Name = strings.Repeat("x", 101) }},
		{"no expiry", func(r *CreateRequest) { r.ExpiresInDays = 0 }},
		{"more than a year", func(r *CreateRequest) { r.ExpiresInDays = 366 }},
		{"no scopes", func(r *CreateRequest) { r.Scopes = nil }},
		{"a scope that does not exist", func(r *CreateRequest) { r.Scopes = []string{"items:read", "everything"} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHandlerFixture(t)
			req := validRequest()
			tt.change(&req)

			if w := f.do(f.h.CreateHandler, f.user, req, nil); w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", w.Code, w.Body)
			}
			if len(f.store.tokens) != 0 {
				t.Error("a token was stored")
			}
		})
	}

	f := newHandlerFixture(t)
	req := validRequest()
	req.ExpiresInDays = 365
	if w := f.do(f.h.CreateHandler, f.user, req, nil); w.Code != http.StatusCreated {
		t.Errorf("a year is refused: %d %s", w.Code, w.Body)
	}
}

func TestCreateStopsAtTheLimitOfUsableTokens(t *testing.T) {
	f := newHandlerFixture(t)

	// Tokens that no longer work don't count.
	f.store.mint(f.user, -time.Hour, "items:read")
	_, revoked := f.store.mint(f.user, time.Hour, "items:read")
	f.store.tokens[revoked.ID].RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}

	for i := range maxUsableTokens {
		if w := f.do(f.h.CreateHandler, f.user, validRequest(), nil); w.Code != http.StatusCreated {
			t.Fatalf("token %d: status = %d: %s", i+1, w.Code, w.Body)
		}
	}
	if w := f.do(f.h.CreateHandler, f.user, validRequest(), nil); w.Code != http.StatusConflict {
		t.Errorf("status = %d past the limit, want 409", w.Code)
	}

	// The limit is each person's own.
	if w := f.do(f.h.CreateHandler, f.other, validRequest(), nil); w.Code != http.StatusCreated {
		t.Errorf("another user is refused: %d", w.Code)
	}
}

// An admin who is impersonating someone can't leave with a token of theirs: it would
// outlive the impersonation.
func TestCreateIsRefusedWhileImpersonating(t *testing.T) {
	f := newHandlerFixture(t)

	var buf bytes.Buffer
	json.NewEncoder(&buf).Encode(validRequest())
	r := httptest.NewRequest(http.MethodPost, "/api/tokens", &buf)
	ctx := context.WithValue(r.Context(), auth.ContextKeyUser, f.user)
	ctx = context.WithValue(ctx, auth.ContextKeyImpersonationState, types.ImpersonationState{Enabled: true, TargetUserID: f.user.ID})
	w := httptest.NewRecorder()
	f.h.CreateHandler(w, r.WithContext(ctx))

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
	if len(f.store.tokens) != 0 {
		t.Error("a token was stored")
	}
}

func TestListShowsOnesOwnTokensWithoutSecrets(t *testing.T) {
	f := newHandlerFixture(t)
	plaintext, active := f.store.mint(f.user, time.Hour, "items:read")
	_, expired := f.store.mint(f.user, -time.Hour, "items:read")
	_, revoked := f.store.mint(f.user, time.Hour, "items:read")
	f.store.tokens[revoked.ID].RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}
	f.store.mint(f.other, time.Hour, "items:read")

	w := f.do(f.h.ListHandler, f.user, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, plaintext) || strings.Contains(body, active.TokenHash) {
		t.Error("the list holds a token or its hash")
	}

	statuses := map[uuid.UUID]string{}
	for _, tok := range decode[[]TokenResponse](t, w) {
		statuses[tok.ID] = tok.Status
	}
	want := map[uuid.UUID]string{active.ID: "active", expired.ID: "expired", revoked.ID: "revoked"}
	if len(statuses) != len(want) {
		t.Fatalf("listed %d tokens, want the user's %d", len(statuses), len(want))
	}
	for id, status := range want {
		if statuses[id] != status {
			t.Errorf("token %s is %q, want %q", id, statuses[id], status)
		}
	}
}

func TestRevokeEndsOnesOwnToken(t *testing.T) {
	f := newHandlerFixture(t)
	plaintext, tok := f.store.mint(f.user, time.Hour, "items:read")
	vars := map[string]string{"id": tok.ID.String()}

	if w := f.do(f.h.RevokeHandler, f.user, nil, vars); w.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if w, seen := call(NewAuth(testPrefix, "acme", f.store), "items:read", "Bearer "+plaintext); seen != nil || w.Code != http.StatusUnauthorized {
		t.Errorf("the revoked token still works: %d", w.Code)
	}
	if entry := f.audit.last(t, types.ActionAPITokenRevoked); entry.ResourceID != tok.ID.String() {
		t.Errorf("audit entry is about %s, want %s", entry.ResourceID, tok.ID)
	}

	if w := f.do(f.h.RevokeHandler, f.user, nil, vars); w.Code != http.StatusConflict {
		t.Errorf("revoking twice: status = %d, want 409", w.Code)
	}
	if w := f.do(f.h.RevokeHandler, f.user, nil, map[string]string{"id": "not-an-id"}); w.Code != http.StatusBadRequest {
		t.Errorf("a bad id: status = %d, want 400", w.Code)
	}
}

// Someone else's token is not found, so token IDs can't be probed.
func TestRevokeDoesNotReachSomeoneElsesToken(t *testing.T) {
	f := newHandlerFixture(t)
	_, theirs := f.store.mint(f.other, time.Hour, "items:read")

	if w := f.do(f.h.RevokeHandler, f.user, nil, map[string]string{"id": theirs.ID.String()}); w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
	if f.store.tokens[theirs.ID].RevokedAt.Valid {
		t.Error("someone else's token was revoked")
	}
}

func TestAdminSeesAndRevokesEveryToken(t *testing.T) {
	f := newHandlerFixture(t)
	admin := f.store.addUser("admin@test.local")
	admin.IsAdmin = true
	_, mine := f.store.mint(f.user, time.Hour, "items:read")
	_, theirs := f.store.mint(f.other, time.Hour, "items:read")

	w := f.do(f.h.AdminListHandler, admin, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	owners := map[uuid.UUID]string{}
	for _, tok := range decode[[]AdminTokenResponse](t, w) {
		owners[tok.ID] = tok.UserEmail
	}
	if owners[mine.ID] != f.user.Email || owners[theirs.ID] != f.other.Email {
		t.Errorf("owners = %v", owners)
	}

	if w := f.do(f.h.AdminRevokeHandler, admin, nil, map[string]string{"id": theirs.ID.String()}); w.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if !f.store.tokens[theirs.ID].RevokedAt.Valid {
		t.Error("the token was not revoked")
	}
	entry := f.audit.last(t, types.ActionAPITokenRevoked)
	if entry.ActorUserID.UUID != admin.ID || entry.Changes["owner_user_id"] != f.other.ID.String() {
		t.Errorf("audit entry = %+v, want the admin as actor and the owner named", entry)
	}
}

func TestScopesHandlerListsTheProjectsScopes(t *testing.T) {
	f := newHandlerFixture(t)

	got := decode[[]ScopeInfo](t, f.do(f.h.ScopesHandler, f.user, nil, nil))
	if !slices.Equal(got, []ScopeInfo(testScopes)) {
		t.Errorf("scopes = %v, want %v", got, testScopes)
	}
}

// An admin issues a service account's tokens: the account can't sign in to make its
// own. The token belongs to the account and acts as it.
func TestAdminIssuesAServiceAccountsTokens(t *testing.T) {
	f := newHandlerFixture(t)
	admin := f.store.addUser("admin@test.local")
	admin.IsAdmin = true
	bot := f.store.addUser("ci-1a2b3c4d@service-accounts.invalid")
	bot.IsServiceAccount = true

	w := f.do(f.h.ServiceAccountCreateHandler, admin, validRequest(), map[string]string{"id": bot.ID.String()})
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	created := decode[CreateResponse](t, w)

	if owner := f.store.tokens[created.APIToken.ID].UserID; owner != bot.ID {
		t.Fatalf("the token belongs to %s, want the service account %s", owner, bot.ID)
	}
	_, seen := call(NewAuth(testPrefix, "acme", f.store), "items:read", "Bearer "+created.Token)
	if seen == nil {
		t.Fatal("the service account's token is refused")
	}
	if got := auth.GetUserFromContext(seen.Context()); got.ID != bot.ID {
		t.Errorf("the token acts as %s, want the service account", got.Email)
	}

	// The audit log says which admin issued it, and for which account.
	entry := f.audit.last(t, types.ActionAPITokenCreated)
	if entry.ActorUserID.UUID != admin.ID || entry.Changes["owner_user_id"] != bot.ID.String() {
		t.Errorf("audit entry = %+v, want the admin as actor and the account as owner", entry)
	}
}

func TestServiceAccountTokensAreOnlyForLiveServiceAccounts(t *testing.T) {
	f := newHandlerFixture(t)
	admin := f.store.addUser("admin@test.local")
	admin.IsAdmin = true
	disabled := f.store.addUser("old-9f8e7d6c@service-accounts.invalid")
	disabled.IsServiceAccount = true
	disabled.DeletedAt = types.NewNullTime(time.Now())

	tests := []struct {
		name   string
		id     string
		status int
	}{
		// An admin can't mint a token that acts as a person.
		{"a person", f.user.ID.String(), http.StatusNotFound},
		{"nobody", uuid.NewString(), http.StatusNotFound},
		{"not an id", "ci", http.StatusBadRequest},
		{"a disabled account", disabled.ID.String(), http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := f.do(f.h.ServiceAccountCreateHandler, admin, validRequest(), map[string]string{"id": tt.id})
			if w.Code != tt.status {
				t.Errorf("status = %d, want %d: %s", w.Code, tt.status, w.Body)
			}
		})
	}
	if len(f.store.tokens) != 0 {
		t.Errorf("%d tokens were stored", len(f.store.tokens))
	}
}
