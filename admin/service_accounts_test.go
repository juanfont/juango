package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"github.com/juanfont/juango/auth"
	"github.com/juanfont/juango/types"
)

// accountStore is what the service account and user handlers need, over a map.
type accountStore struct {
	stubUserStore
	audit []*types.AuditLog
}

func newAccountStore(users ...*types.User) *accountStore {
	s := &accountStore{stubUserStore: stubUserStore{users: map[uuid.UUID]*types.User{}}}
	for _, u := range users {
		s.users[u.ID] = u
	}
	return s
}

func (s *accountStore) CreateServiceAccount(_ context.Context, account *types.User) error {
	s.users[account.ID] = account
	return nil
}

func (s *accountStore) ListServiceAccounts(context.Context) ([]types.User, error) {
	var out []types.User
	for _, u := range s.users {
		if u.IsServiceAccount {
			out = append(out, *u)
		}
	}
	return out, nil
}

func (s *accountStore) UpdateUser(_ context.Context, user *types.User) error {
	s.users[user.ID] = user
	return nil
}

func (s *accountStore) CreateAuditLog(_ context.Context, l *types.AuditLog) error {
	s.audit = append(s.audit, l)
	return nil
}

func (s *accountStore) GetAllUsers(context.Context, string) ([]types.User, error) { return nil, nil }
func (s *accountStore) GetUserByEmail(context.Context, string) (*types.User, error) {
	return nil, nil
}
func (s *accountStore) CountUsers(context.Context) (int, error)               { return len(s.users), nil }
func (s *accountStore) CountAdminUsers(context.Context) (int, error)          { return 2, nil }
func (s *accountStore) CountActiveUsers(context.Context, string) (int, error) { return 0, nil }
func (s *accountStore) CountNewUsers(context.Context, string) (int, error)    { return 0, nil }
func (s *accountStore) GetAuditLogs(context.Context, types.AuditLogFilter) ([]types.AuditLog, error) {
	return nil, nil
}
func (s *accountStore) CountAuditLogs(context.Context, types.AuditLogFilter) (int, error) {
	return 0, nil
}
func (s *accountStore) GetDistinctActions(context.Context) ([]string, error)       { return nil, nil }
func (s *accountStore) GetDistinctResourceTypes(context.Context) ([]string, error) { return nil, nil }

// as runs a handler as the admin, with a JSON body and the URL's {id}.
func as(admin *types.User, handler http.HandlerFunc, body, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r = r.WithContext(context.WithValue(r.Context(), auth.ContextKeyUser, admin))
	if id != "" {
		r = mux.SetURLVars(r, map[string]string{"id": id})
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

func TestCreateServiceAccount(t *testing.T) {
	admin := &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true}
	store := newAccountStore(admin)
	h := NewServiceAccountHandlers(store, store)

	w := as(admin, h.CreateHandler, `{"name":"CI pipeline","description":"Uploads build reports. Owned by the platform team."}`, "")
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	var created ServiceAccountResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "CI pipeline" || !created.Active || created.Description == "" {
		t.Errorf("created = %+v", created)
	}

	account := store.users[created.ID]
	if account == nil || !account.IsServiceAccount || account.IsAdmin {
		t.Fatalf("stored account = %+v, want a service account that is not an admin", account)
	}
	// The address can't receive mail or belong to anyone at the identity provider.
	if !strings.HasSuffix(account.Email, "@service-accounts.invalid") || account.ProviderIdentifier.Valid {
		t.Errorf("email = %q, provider identifier = %v", account.Email, account.ProviderIdentifier)
	}

	if len(store.audit) != 1 || store.audit[0].Action != types.ActionServiceAccountCreated || store.audit[0].ActorUserID.UUID != admin.ID {
		t.Errorf("audit = %+v, want one entry by the admin", store.audit)
	}

	for name, body := range map[string]string{
		"no name":        `{"name":" ","description":"Something"}`,
		"no description": `{"name":"CI pipeline","description":""}`,
		"a long name":    `{"name":"` + strings.Repeat("x", 101) + `","description":"Something"}`,
	} {
		if w := as(admin, h.CreateHandler, body, ""); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, w.Code)
		}
	}
}

func TestListServiceAccountsLeavesPeopleOut(t *testing.T) {
	admin := &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true}
	live := &types.User{ID: uuid.New(), Name: "CI pipeline", IsServiceAccount: true, Description: "Builds"}
	off := &types.User{ID: uuid.New(), Name: "Old importer", IsServiceAccount: true, DeletedAt: types.NewNullTime(time.Now())}
	store := newAccountStore(admin, live, off)
	h := NewServiceAccountHandlers(store, store)

	w := as(admin, h.ListHandler, "", "")
	var listed []ServiceAccountResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	active := map[string]bool{}
	for _, account := range listed {
		active[account.Name] = account.Active
	}
	if len(active) != 2 || !active["CI pipeline"] || active["Old importer"] {
		t.Errorf("listed = %+v, want the two service accounts, one of them disabled", listed)
	}
}

func TestDisableServiceAccount(t *testing.T) {
	admin := &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true}
	bot := &types.User{ID: uuid.New(), Name: "CI pipeline", IsServiceAccount: true}
	person := &types.User{ID: uuid.New(), Email: "user@test.local"}
	store := newAccountStore(admin, bot, person)
	h := NewServiceAccountHandlers(store, store)

	if w := as(admin, h.DisableHandler, "", bot.ID.String()); w.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if store.users[bot.ID].IsActive() {
		t.Error("the account is still active")
	}
	if len(store.audit) != 1 || store.audit[0].Action != types.ActionServiceAccountDisabled {
		t.Errorf("audit = %+v", store.audit)
	}

	if w := as(admin, h.DisableHandler, "", bot.ID.String()); w.Code != http.StatusConflict {
		t.Errorf("disabling twice: status = %d, want 409", w.Code)
	}
	// People are deactivated on the users page, not here.
	if w := as(admin, h.DisableHandler, "", person.ID.String()); w.Code != http.StatusNotFound {
		t.Errorf("disabling a person: status = %d, want 404", w.Code)
	}
	if !store.users[person.ID].IsActive() {
		t.Error("a person was deactivated")
	}
}

// The users endpoint is for people. It can't make a service account an admin, or
// bring a disabled one back.
func TestUsersEndpointDoesNotChangeServiceAccounts(t *testing.T) {
	admin := &types.User{ID: uuid.New(), Email: "admin@test.local", IsAdmin: true}
	bot := &types.User{ID: uuid.New(), Name: "CI pipeline", IsServiceAccount: true, DeletedAt: types.NewNullTime(time.Now())}
	store := newAccountStore(admin, bot)
	h := NewAdminAPIHandlers(store, store)

	for _, body := range []string{`{"is_admin":true}`, `{"active":true}`} {
		if w := as(admin, h.UpdateUserHandler, body, bot.ID.String()); w.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", body, w.Code)
		}
	}
	if store.users[bot.ID].IsAdmin || store.users[bot.ID].IsActive() {
		t.Errorf("the service account was changed: %+v", store.users[bot.ID])
	}
}
