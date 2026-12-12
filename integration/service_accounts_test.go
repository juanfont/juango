package integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/oauth2-proxy/mockoidc"
)

// An admin creates a service account and issues it a token; a program uses the API as
// the account; disabling the account stops the token. The account is not a person:
// it is in no list of users, can't be made an admin and can't be impersonated.
func TestServiceAccountLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// TestAdminIsGrantedByHand accepts only admins with this prefix, on a database
	// that an earlier run left behind.
	run := time.Now().UnixNano()
	email := fmt.Sprintf("granted-by-hand-accounts-%d@example.com", run)
	browser := newClient()
	loginAs(t, browser, &mockoidc.MockUser{
		Subject:           fmt.Sprintf("accounts-admin-%d", run),
		Email:             email,
		EmailVerified:     true,
		PreferredUsername: "accounts-admin",
	}, "", nil)
	runApp(t, "make-admin", email)

	// Service accounts are for admins in admin mode.
	if resp := apiCall(t, browser, "GET", "/api/admin/service-accounts", "", nil, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("service accounts outside admin mode: status %d, want 403", resp.StatusCode)
	}
	if resp := apiCall(t, browser, "POST", "/api/admin/mode/enable", "", map[string]string{"reason": "setting up a service account"}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("enabling admin mode: status %d", resp.StatusCode)
	}

	var account struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}
	resp := apiCall(t, browser, "POST", "/api/admin/service-accounts", "", map[string]string{
		"name": "CI pipeline", "description": "Uploads build reports. Owned by the platform team.",
	}, &account)
	if resp.StatusCode != http.StatusCreated || account.ID == "" || !account.Active {
		t.Fatalf("creating the account: status %d, %+v", resp.StatusCode, account)
	}

	var created struct {
		Token string `json:"token"`
	}
	resp = apiCall(t, browser, "POST", "/api/admin/service-accounts/"+account.ID+"/tokens", "", map[string]any{
		"name": "pipeline", "scopes": []string{"profile:read"}, "expires_in_days": 30,
	}, &created)
	if resp.StatusCode != http.StatusCreated || !strings.HasPrefix(created.Token, "jgo_") {
		t.Fatalf("issuing a token: status %d, token %q", resp.StatusCode, created.Token)
	}

	// A program uses the API as the account, with nothing but the token.
	program := &http.Client{}
	var me struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		} `json:"user"`
	}
	if resp := apiCall(t, program, "GET", "/api/v1/me", created.Token, nil, &me); resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/v1/me as the account: status %d", resp.StatusCode)
	}
	if me.User.ID != account.ID || me.User.Name != "CI pipeline" || !strings.HasSuffix(me.User.Email, "@service-accounts.invalid") {
		t.Errorf("me = %+v, want the service account", me.User)
	}

	// The account is not a person.
	var users []struct {
		ID string `json:"id"`
	}
	apiCall(t, browser, "GET", "/api/admin/users", "", nil, &users)
	for _, u := range users {
		if u.ID == account.ID {
			t.Error("the service account is in the list of users")
		}
	}
	if len(users) == 0 {
		t.Error("the list of users is empty; the check above tested nothing")
	}
	if resp := apiCall(t, browser, "PATCH", "/api/admin/users/"+account.ID, "", map[string]bool{"is_admin": true}, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("making the account an admin: status %d, want 404", resp.StatusCode)
	}
	if resp := apiCall(t, browser, "POST", "/api/admin/impersonate/start", "", map[string]string{
		"target_user_id": account.ID, "reason": "trying to act as the account",
	}, nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("impersonating the account: status %d, want 403", resp.StatusCode)
	}

	// The admin's list of tokens says the token is a service account's.
	var tokens []struct {
		UserID               string `json:"user_id"`
		UserIsServiceAccount bool   `json:"user_is_service_account"`
	}
	apiCall(t, browser, "GET", "/api/admin/tokens", "", nil, &tokens)
	found := false
	for _, tok := range tokens {
		if tok.UserID == account.ID {
			found = tok.UserIsServiceAccount
		}
	}
	if !found {
		t.Errorf("the account's token is not listed as a service account's: %+v", tokens)
	}

	// Disabling the account stops its token.
	if resp := apiCall(t, browser, "DELETE", "/api/admin/service-accounts/"+account.ID, "", nil, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("disabling the account: status %d", resp.StatusCode)
	}
	var refused v1Error
	if resp := apiCall(t, program, "GET", "/api/v1/me", created.Token, nil, &refused); resp.StatusCode != http.StatusUnauthorized || refused.Code != "invalid_token" {
		t.Errorf("the disabled account's token: %d %+v, want 401 invalid_token", resp.StatusCode, refused)
	}
	if resp := apiCall(t, browser, "POST", "/api/admin/service-accounts/"+account.ID+"/tokens", "", map[string]any{
		"name": "another", "scopes": []string{"profile:read"}, "expires_in_days": 30,
	}, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("issuing a token for the disabled account: status %d, want 409", resp.StatusCode)
	}
}
