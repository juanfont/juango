package apitoken

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/types"
)

// memStore is the stores the package needs, over maps.
type memStore struct {
	mu      sync.Mutex
	users   map[uuid.UUID]*types.User
	tokens  map[uuid.UUID]*types.APIToken
	lookups int
	touches int
}

func newMemStore() *memStore {
	return &memStore{users: map[uuid.UUID]*types.User{}, tokens: map[uuid.UUID]*types.APIToken{}}
}

func (s *memStore) addUser(email string) *types.User {
	u := &types.User{ID: uuid.New(), Email: email, DisplayName: email}
	s.users[u.ID] = u
	return u
}

// mint stores a token of user's that lasts ttl, and returns it as its owner would
// hold it.
func (s *memStore) mint(user *types.User, ttl time.Duration, scopes ...Scope) (string, *types.APIToken) {
	gen := testPrefix.Generate()
	names := make(types.StringArray, len(scopes))
	for i, sc := range scopes {
		names[i] = string(sc)
	}
	tok := &types.APIToken{
		ID: uuid.New(), UserID: user.ID, Name: "test", TokenHash: gen.Hash, TokenHint: gen.Hint,
		Scopes: names, ExpiresAt: time.Now().Add(ttl), CreatedAt: time.Now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[tok.ID] = tok
	return gen.Plaintext, tok
}

func (s *memStore) GetUserByID(_ context.Context, id uuid.UUID) (*types.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return nil, types.NewHTTPError(http.StatusNotFound, "user not found", nil)
}

func (s *memStore) GetAPITokenByHash(_ context.Context, hash string) (*types.APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookups++
	for _, tok := range s.tokens {
		if tok.TokenHash == hash {
			copied := *tok
			return &copied, nil
		}
	}
	return nil, ErrNotFound
}

func (s *memStore) TouchAPIToken(_ context.Context, id uuid.UUID, at time.Time, ip string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touches++
	s.tokens[id].LastUsedAt = sql.NullTime{Time: at, Valid: true}
	s.tokens[id].LastUsedIP = sql.NullString{String: ip, Valid: true}
	return nil
}

// call sends a request with the Authorization header to a route that requires scope,
// and returns the response and the request the route's handler saw, nil if it never ran.
func call(a *Auth, scope Scope, authorization string) (*httptest.ResponseRecorder, *http.Request) {
	var seen *http.Request
	h := a.Require(scope, func(w http.ResponseWriter, r *http.Request) {
		seen = r
		w.WriteHeader(http.StatusOK)
	})

	r := httptest.NewRequest(http.MethodGet, "/api/v1/items", nil)
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w, seen
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()

	var body struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("the error body is not JSON: %v: %s", err, w.Body)
	}
	if body.Error == "" {
		t.Error("the error body has no message")
	}
	return body.Code
}

func TestRequireLetsAValidTokenThrough(t *testing.T) {
	store := newMemStore()
	user := store.addUser("user@test.local")
	plaintext, tok := store.mint(user, time.Hour, "items:read")
	a := NewAuth(testPrefix, "acme", store)

	// The scheme's case does not matter.
	for _, scheme := range []string{"Bearer ", "bearer "} {
		w, seen := call(a, "items:read", scheme+plaintext)
		if w.Code != http.StatusOK || seen == nil {
			t.Fatalf("%q: status = %d, want the handler to run: %s", scheme, w.Code, w.Body)
		}
		if got := auth.GetUserFromContext(seen.Context()); got == nil || got.ID != user.ID {
			t.Errorf("the handler's user = %v, want the token's owner", got)
		}
		if got := TokenFromContext(seen.Context()); got == nil || got.ID != tok.ID {
			t.Errorf("the handler's token = %v, want %s", got, tok.ID)
		}
		if id, ok := types.APITokenIDFromContext(seen.Context()); !ok || id != tok.ID {
			t.Error("the request is not marked as one that came with the token")
		}
	}
}

func TestRequireRefuses(t *testing.T) {
	store := newMemStore()
	user := store.addUser("user@test.local")
	gone := store.addUser("gone@test.local")
	gone.DeletedAt = types.NullTime{NullTime: sql.NullTime{Time: time.Now(), Valid: true}}

	valid, _ := store.mint(user, time.Hour, "items:read")
	expired, _ := store.mint(user, -time.Minute, "items:read")
	revoked, revokedTok := store.mint(user, time.Hour, "items:read")
	store.tokens[revokedTok.ID].RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}
	orphan, _ := store.mint(gone, time.Hour, "items:read")
	unknown := testPrefix.Generate().Plaintext

	tests := []struct {
		name          string
		authorization string
		scope         Scope
		status        int
		code          string
		challenge     string
	}{
		{"no header", "", "items:read", 401, "missing_token", `Bearer realm="acme"`},
		{"another scheme", "Basic " + valid, "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"not a token", "Bearer hello", "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"a token nobody was given", "Bearer " + unknown, "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"expired", "Bearer " + expired, "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"revoked", "Bearer " + revoked, "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"its owner is gone", "Bearer " + orphan, "items:read", 401, "invalid_token", `Bearer realm="acme", error="invalid_token"`},
		{"without the scope", "Bearer " + valid, "items:write", 403, "insufficient_scope", `Bearer realm="acme", error="insufficient_scope", scope="items:write"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, seen := call(NewAuth(testPrefix, "acme", store), tt.scope, tt.authorization)
			if seen != nil {
				t.Fatal("the handler ran")
			}
			if w.Code != tt.status {
				t.Errorf("status = %d, want %d", w.Code, tt.status)
			}
			if got := errorCode(t, w); got != tt.code {
				t.Errorf("code = %q, want %q", got, tt.code)
			}
			if got := w.Header().Get("WWW-Authenticate"); got != tt.challenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, tt.challenge)
			}
		})
	}
}

// Typos and garbage are turned away by the checksum, before the database is asked.
func TestRequireDoesNotLookUpWhatIsNotAToken(t *testing.T) {
	store := newMemStore()
	good := testPrefix.Generate().Plaintext

	for _, authorization := range []string{"Bearer hello", "Bearer " + good[:len(good)-1], "Bearer othr_" + good[len(testPrefix):]} {
		if w, _ := call(NewAuth(testPrefix, "acme", store), "", authorization); w.Code != http.StatusUnauthorized {
			t.Errorf("%q: status = %d, want 401", authorization, w.Code)
		}
	}
	if store.lookups != 0 {
		t.Errorf("the store was asked %d times about things that are not tokens", store.lookups)
	}
}

func TestRequireTakesAnyTokenWhereNoScopeIsNeeded(t *testing.T) {
	store := newMemStore()
	plaintext, _ := store.mint(store.addUser("user@test.local"), time.Hour, "items:read")

	if w, seen := call(NewAuth(testPrefix, "acme", store), "", "Bearer "+plaintext); seen == nil {
		t.Fatalf("status = %d, want the handler to run", w.Code)
	}
}

// A session cookie is not a way into /api/v1: without a token the request is refused
// whatever else it carries.
func TestRequireIgnoresCookies(t *testing.T) {
	store := newMemStore()
	a := NewAuth(testPrefix, "acme", store)

	h := a.Require("", func(http.ResponseWriter, *http.Request) { t.Fatal("the handler ran") })
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: "a-signed-in-session"})
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestRequireLimitsEachTokenOnItsOwn(t *testing.T) {
	store := newMemStore()
	user := store.addUser("user@test.local")
	busy, _ := store.mint(user, time.Hour, "items:read")
	quiet, _ := store.mint(user, time.Hour, "items:read")
	a := NewAuth(testPrefix, "acme", store)

	for i := range rateBurst {
		if w, _ := call(a, "items:read", "Bearer "+busy); w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200 within the burst", i+1, w.Code)
		}
	}

	w, seen := call(a, "items:read", "Bearer "+busy)
	if seen != nil || w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d past the burst, want 429", w.Code)
	}
	if got := errorCode(t, w); got != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", got)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("a 429 without Retry-After")
	}

	if w, _ := call(a, "items:read", "Bearer "+quiet); w.Code != http.StatusOK {
		t.Errorf("another token is limited too: status = %d", w.Code)
	}
}

// Last use is written once in a while, not on every request.
func TestRequireRecordsLastUseSparingly(t *testing.T) {
	store := newMemStore()
	plaintext, tok := store.mint(store.addUser("user@test.local"), time.Hour, "items:read")
	a := NewAuth(testPrefix, "acme", store)

	now := time.Now()
	a.state.now = func() time.Time { return now }

	for range 3 {
		call(a, "items:read", "Bearer "+plaintext)
	}
	if store.touches != 1 {
		t.Fatalf("last use written %d times for three requests in a row, want 1", store.touches)
	}
	if got := store.tokens[tok.ID]; !got.LastUsedAt.Valid || !strings.Contains(got.LastUsedIP.String, ".") {
		t.Errorf("last use = %v from %q, want a time and an address", got.LastUsedAt, got.LastUsedIP.String)
	}

	now = now.Add(touchInterval + time.Second)
	call(a, "items:read", "Bearer "+plaintext)
	if store.touches != 2 {
		t.Errorf("last use written %d times after the interval, want 2", store.touches)
	}
}
