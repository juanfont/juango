package auth

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/sessions"
	"github.com/juanfont/sqlitestore"
	_ "modernc.org/sqlite"

	"github.com/juanfont/juango/types"
)

// newTestStore is a session store on a SQLite file of the test's own.
func newTestStore(t *testing.T) *sqlitestore.Store {
	t.Helper()
	store, _ := newTestStoreDB(t)
	return store
}

// newTestStoreDB is newTestStore with the database under it, for tests that reach
// past the store.
func newTestStoreDB(t *testing.T) (*sqlitestore.Store, *sql.DB) {
	t.Helper()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "sessions.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatalf("opening the database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	store, err := sqlitestore.New(db, "sessions", time.Hour,
		[]byte("a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4"), []byte("f6e5d4c3b2a1f6e5d4c3b2a1f6e5d4c3"))
	if err != nil {
		t.Fatalf("making the store: %v", err)
	}
	return store, db
}

// seedSession saves a session holding values and returns the cookie that opens it.
func seedSession(t *testing.T, store SessionStore, values map[any]any) *http.Cookie {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	session, err := store.Get(r, testCookieName)
	if err != nil {
		t.Fatalf("seeding the session: %v", err)
	}
	for k, v := range values {
		session.Values[k] = v
	}
	if err := session.Save(r, w); err != nil {
		t.Fatalf("saving the seeded session: %v", err)
	}
	return sessionCookie(t, w)
}

// sessionCookie is the session cookie a response sets last, which is the one a
// browser keeps.
func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	var last *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == testCookieName {
			last = c
		}
	}
	if last == nil {
		t.Fatal("the response sets no session cookie")
	}
	return last
}

// open reads the session a cookie opens, as a later request would.
func open(t *testing.T, store SessionStore, c *http.Cookie) *sessions.Session {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(c)
	session, err := store.Get(r, testCookieName)
	if err != nil {
		t.Fatalf("opening the session: %v", err)
	}
	return session
}

func requestWith(method, target string, c *http.Cookie) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.AddCookie(c)
	return r
}

// Signing in gives the session a new ID and carries nothing over from before it.
// Whoever planted the earlier cookie in the browser holds nothing afterwards.
func TestSignInRenewsTheSession(t *testing.T) {
	store := newTestStore(t)
	user := &types.User{ID: uuid.New(), Email: "user@test.local"}
	h := NewOIDCHandlers(nil, store, testCookieName, &stubUserStore{}, nil)

	before := seedSession(t, store, map[any]any{
		"next":       "/reports",
		"admin_mode": types.AdminModeState{Enabled: true, Since: time.Now()},
	})

	r := requestWith(http.MethodGet, "/oidc/callback", before)
	w := httptest.NewRecorder()
	session, err := store.Get(r, testCookieName)
	if err != nil {
		t.Fatal(err)
	}
	next, err := h.signIn(w, r, session, user)
	if err != nil {
		t.Fatalf("signIn: %v", err)
	}
	if next != "/reports" {
		t.Errorf("next = %q, want /reports", next)
	}

	after := sessionCookie(t, w)
	if after.Value == before.Value {
		t.Error("the session cookie is the same after signing in")
	}
	if old := open(t, store, before); !old.IsNew || len(old.Values) != 0 {
		t.Errorf("the cookie from before the login still opens a session: %v", old.Values)
	}

	got := open(t, store, after)
	if got.Values["logged"] != true || got.Values["user_id"] != user.ID.String() {
		t.Errorf("signed-in session = %v", got.Values)
	}
	if _, ok := got.Values["admin_mode"]; ok {
		t.Error("a value from before the login came through it")
	}
}

// Logging out ends the session in the store, not only in the browser: the cookie
// opens nothing afterwards, whoever still has it.
func TestLogoutEndsTheSession(t *testing.T) {
	store := newTestStore(t)
	h := NewOIDCHandlers(nil, store, testCookieName, &stubUserStore{}, nil)

	cookie := seedSession(t, store, map[any]any{"logged": true, "user_id": uuid.NewString()})

	w := httptest.NewRecorder()
	h.LogoutHandler(w, requestWith(http.MethodPost, "/api/auth/logout", cookie))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	if dropped := sessionCookie(t, w); dropped.MaxAge >= 0 {
		t.Errorf("the browser is not told to drop the cookie: MaxAge = %d", dropped.MaxAge)
	}
	if old := open(t, store, cookie); !old.IsNew || len(old.Values) != 0 {
		t.Errorf("the cookie still opens a session after logout: %v", old.Values)
	}
}

// When an impersonation expires the session goes back to the admin, which is more
// than the impersonated user could do, so it gets a new ID.
func TestExpiredImpersonationRenewsTheSession(t *testing.T) {
	m, req, admin, _ := impersonationFixture(t, time.Hour)
	before := req.Cookies()[0]
	rec := httptest.NewRecorder()

	if _, err := m.AuthenticateWithWriter(rec, req); err == nil {
		t.Fatal("expected the expired impersonation to be rejected")
	}

	after := sessionCookie(t, rec)
	if after.Value == before.Value {
		t.Error("the session cookie is the same after the impersonation expired")
	}
	if old := open(t, m.sessionStore, before); !old.IsNew {
		t.Errorf("the impersonation's cookie still opens a session: %v", old.Values)
	}
	if got := open(t, m.sessionStore, after).Values["user_id"]; got != admin.ID.String() {
		t.Errorf("user_id = %v, want the admin %s", got, admin.ID)
	}
}

// A session whose values can't be read any more is ended, so its user is asked to
// log in again instead of meeting an error until it expires.
func TestUnreadableSessionIsEnded(t *testing.T) {
	store, db := newTestStoreDB(t)
	m := NewSessionMiddleware(store, testCookieName, &stubUserStore{}, nil, 30*time.Minute)

	// What a release that stops registering a stored type leaves behind: a row that
	// is there and does not decode.
	cookie := seedSession(t, store, map[any]any{"logged": true, "user_id": uuid.NewString()})
	if _, err := db.Exec("UPDATE sessions SET data = 'unreadable'"); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	_, err := m.AuthenticateWithWriter(rec, requestWith(http.MethodGet, "/api/whatever", cookie))

	var httpErr types.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a 401", err)
	}
	if dropped := sessionCookie(t, rec); dropped.MaxAge >= 0 {
		t.Errorf("the browser is not told to drop the cookie: MaxAge = %d", dropped.MaxAge)
	}
	if again := open(t, store, cookie); !again.IsNew {
		t.Error("the unreadable session is still there")
	}
}

// Deactivating a user takes their access away: the session they already have stops
// working and is ended, and they can't start another.
func TestDeactivatedUserIsSignedOutAndCannotSignIn(t *testing.T) {
	store := newTestStore(t)
	gone := &types.User{ID: uuid.New(), Email: "gone@test.local", DeletedAt: types.NewNullTime(time.Now())}
	users := &stubUserStore{users: map[uuid.UUID]*types.User{gone.ID: gone}}
	m := NewSessionMiddleware(store, testCookieName, users, nil, 30*time.Minute)

	cookie := seedSession(t, store, map[any]any{"logged": true, "user_id": gone.ID.String()})
	rec := httptest.NewRecorder()
	_, err := m.AuthenticateWithWriter(rec, requestWith(http.MethodGet, "/api/whatever", cookie))

	var httpErr types.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a 401", err)
	}
	if again := open(t, store, cookie); !again.IsNew {
		t.Error("the deactivated user's session is still there")
	}

	h := NewOIDCHandlers(nil, store, testCookieName, users, nil)
	r := httptest.NewRequest(http.MethodGet, "/oidc/callback", nil)
	w := httptest.NewRecorder()
	session, _ := store.Get(r, testCookieName)
	_, err = h.signIn(w, r, session, gone)
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusForbidden {
		t.Fatalf("signing in: err = %v, want a 403", err)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("signing in as a deactivated user set a cookie")
	}
}

// A service account stands for a program. It acts through API tokens only: it can't
// be signed in, and a session that names one is ended.
func TestServiceAccountNeverHasASession(t *testing.T) {
	store := newTestStore(t)
	bot := &types.User{ID: uuid.New(), Email: "ci@service-accounts.invalid", IsServiceAccount: true}
	users := &stubUserStore{users: map[uuid.UUID]*types.User{bot.ID: bot}}
	m := NewSessionMiddleware(store, testCookieName, users, nil, 30*time.Minute)

	cookie := seedSession(t, store, map[any]any{"logged": true, "user_id": bot.ID.String()})
	_, err := m.AuthenticateWithWriter(httptest.NewRecorder(), requestWith(http.MethodGet, "/api/whatever", cookie))

	var httpErr types.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a 401", err)
	}
	if again := open(t, store, cookie); !again.IsNew {
		t.Error("the service account's session is still there")
	}

	h := NewOIDCHandlers(nil, store, testCookieName, users, nil)
	r := httptest.NewRequest(http.MethodGet, "/oidc/callback", nil)
	session, _ := store.Get(r, testCookieName)
	if _, err := h.signIn(httptest.NewRecorder(), r, session, bot); !errors.As(err, &httpErr) || httpErr.Code != http.StatusForbidden {
		t.Fatalf("signing in: err = %v, want a 403", err)
	}
}
