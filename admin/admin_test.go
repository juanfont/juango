package admin

import (
	"context"
	"database/sql"
	"encoding/gob"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/sessions"
	"github.com/juanfont/sqlitestore"
	_ "modernc.org/sqlite"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/types"
)

func init() {
	// The session store serialises these through gob, exactly as database.New does.
	gob.Register(types.AdminModeState{})
	gob.Register(types.ImpersonationState{})
}

const testCookieName = "juango-test-session"

// stubUserStore is a UserStore over a map.
type stubUserStore struct {
	users map[uuid.UUID]*types.User
}

func (s *stubUserStore) CreateOrUpdateUserFromClaim(*types.OIDCClaims) (*types.User, error) {
	return nil, nil
}

func (s *stubUserStore) UpdateLastLogin(context.Context, uuid.UUID) error { return nil }

func (s *stubUserStore) GetUserByID(_ context.Context, id uuid.UUID) (*types.User, error) {
	user, ok := s.users[id]
	if !ok {
		return nil, types.NewHTTPError(http.StatusNotFound, "user not found", nil)
	}
	return user, nil
}

// fixture is the admin handlers over a real session store, with an admin signed in.
type fixture struct {
	t      *testing.T
	h      *Handlers
	store  *sqlitestore.Store
	admin  *types.User
	target *types.User
	cookie *http.Cookie // the admin's session, as the browser holds it
}

func newFixture(t *testing.T) *fixture {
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

	f := &fixture{
		t:      t,
		store:  store,
		admin:  &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true},
		target: &types.User{ID: uuid.New(), Email: "user@test.local"},
	}
	users := &stubUserStore{users: map[uuid.UUID]*types.User{f.admin.ID: f.admin, f.target.ID: f.target}}
	f.h = NewHandlers(store, testCookieName, users, nil, 30*time.Minute)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	session, err := store.Get(r, testCookieName)
	if err != nil {
		t.Fatalf("seeding the session: %v", err)
	}
	session.Values["logged"] = true
	session.Values["user_id"] = f.admin.ID.String()
	if err := session.Save(r, w); err != nil {
		t.Fatalf("saving the seeded session: %v", err)
	}
	f.cookie = f.lastCookie(w)
	return f
}

// lastCookie is the session cookie a response sets last, the one a browser keeps.
func (f *fixture) lastCookie(w *httptest.ResponseRecorder) *http.Cookie {
	f.t.Helper()

	var last *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == testCookieName {
			last = c
		}
	}
	if last == nil {
		f.t.Fatal("the response sets no session cookie")
	}
	return last
}

// call runs a handler as user with the fixture's cookie, and keeps the cookie the
// response sets, as a browser would. It returns the cookie the request was sent with.
func (f *fixture) call(handler http.HandlerFunc, user *types.User, body string) *http.Cookie {
	f.t.Helper()

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.AddCookie(f.cookie)
	r = r.WithContext(context.WithValue(r.Context(), auth.ContextKeyUser, user))
	w := httptest.NewRecorder()
	handler(w, r)
	if w.Code != http.StatusOK {
		f.t.Fatalf("status = %d: %s", w.Code, w.Body)
	}

	sent := f.cookie
	f.cookie = f.lastCookie(w)
	return sent
}

// open reads the session a cookie opens, as a later request would.
func (f *fixture) open(c *http.Cookie) *sessions.Session {
	f.t.Helper()

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(c)
	session, err := f.store.Get(r, testCookieName)
	if err != nil {
		f.t.Fatalf("opening the session: %v", err)
	}
	return session
}

// mustBeRenewed fails unless the session moved to a new ID: the cookie sent with the
// request opens nothing any more.
func (f *fixture) mustBeRenewed(sent *http.Cookie, after string) {
	f.t.Helper()

	if old := f.open(sent); !old.IsNew || len(old.Values) != 0 {
		f.t.Errorf("after %s the earlier cookie still opens the session: %v", after, old.Values)
	}
}

// Whatever changes what a session may do gives it a new ID, so a copy of the cookie
// taken before the change is worth nothing after it.
func TestChangesOfRightsRenewTheSession(t *testing.T) {
	f := newFixture(t)

	sent := f.call(f.h.AdminModeEnableHandler, f.admin, `{"reason":"looking into a report"}`)
	f.mustBeRenewed(sent, "enabling admin mode")
	if state, _ := f.open(f.cookie).Values["admin_mode"].(types.AdminModeState); !state.Enabled {
		t.Fatal("admin mode is not on in the renewed session")
	}

	sent = f.call(f.h.ImpersonationStartHandler, f.admin,
		`{"target_user_id":"`+f.target.ID.String()+`","reason":"reproducing a bug"}`)
	f.mustBeRenewed(sent, "starting an impersonation")
	if got := f.open(f.cookie).Values["user_id"]; got != f.target.ID.String() {
		t.Fatalf("user_id = %v, want the impersonated user", got)
	}

	sent = f.call(f.h.ImpersonationStopHandler, f.target, "")
	f.mustBeRenewed(sent, "stopping an impersonation")
	if got := f.open(f.cookie).Values["user_id"]; got != f.admin.ID.String() {
		t.Fatalf("user_id = %v, want the admin back", got)
	}

	// Turning admin mode off only takes rights away, and the page does it as it
	// unloads. The session keeps its ID: the page that loads next still holds the old
	// cookie, and must not find itself signed out.
	sent = f.call(f.h.AdminModeDisableHandler, f.admin, "")
	old := f.open(sent)
	if old.IsNew || old.Values["user_id"] != f.admin.ID.String() {
		t.Fatalf("after disabling admin mode the earlier cookie opens %v, want the admin's session still", old.Values)
	}
	if _, on := old.Values["admin_mode"]; on {
		t.Fatal("admin mode is still on")
	}
}

// An impersonation found expired by the status endpoint goes back to the admin under
// a new ID, as it does in the session middleware.
func TestExpiredImpersonationStatusRenewsTheSession(t *testing.T) {
	f := newFixture(t)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	session, err := f.store.Get(r, testCookieName)
	if err != nil {
		t.Fatal(err)
	}
	session.Values["user_id"] = f.target.ID.String()
	session.Values["original_user_id"] = f.admin.ID.String()
	session.Values["impersonation_state"] = types.ImpersonationState{
		Enabled:         true,
		Since:           time.Now().Add(-time.Hour),
		TargetUserID:    f.target.ID,
		OriginalAdminID: f.admin.ID,
	}
	if err := session.Save(r, w); err != nil {
		t.Fatal(err)
	}
	f.cookie = f.lastCookie(w)

	sent := f.call(f.h.ImpersonationStatusHandler, f.target, "")
	f.mustBeRenewed(sent, "an impersonation expired")
	if got := f.open(f.cookie).Values["user_id"]; got != f.admin.ID.String() {
		t.Fatalf("user_id = %v, want the admin back", got)
	}
}

// A deactivated user has no access to lend: nobody can act as them.
func TestDeactivatedUserCannotBeImpersonated(t *testing.T) {
	f := newFixture(t)
	f.call(f.h.AdminModeEnableHandler, f.admin, `{"reason":"looking into a report"}`)
	f.target.DeletedAt = types.NewNullTime(time.Now())

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"target_user_id":"`+f.target.ID.String()+`","reason":"reproducing a bug"}`))
	r.AddCookie(f.cookie)
	r = r.WithContext(context.WithValue(r.Context(), auth.ContextKeyUser, f.admin))
	w := httptest.NewRecorder()
	f.h.ImpersonationStartHandler(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403: %s", w.Code, w.Body)
	}
	if got := f.open(f.cookie).Values["user_id"]; got != f.admin.ID.String() {
		t.Errorf("user_id = %v, want the admin still", got)
	}
}

// A service account has no session to step into.
func TestServiceAccountCannotBeImpersonated(t *testing.T) {
	f := newFixture(t)
	f.call(f.h.AdminModeEnableHandler, f.admin, `{"reason":"looking into a report"}`)
	f.target.IsServiceAccount = true

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"target_user_id":"`+f.target.ID.String()+`","reason":"reproducing a bug"}`))
	r.AddCookie(f.cookie)
	r = r.WithContext(context.WithValue(r.Context(), auth.ContextKeyUser, f.admin))
	w := httptest.NewRecorder()
	f.h.ImpersonationStartHandler(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403: %s", w.Code, w.Body)
	}
}
