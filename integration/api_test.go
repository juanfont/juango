package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/oauth2-proxy/mockoidc"
)

// apiCall sends a request to the test server and decodes a JSON answer into out,
// which may be nil. bearer, when set, is sent as an API token.
func apiCall(t *testing.T, client *http.Client, method, path, bearer string, body, out any) *http.Response {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, serverBaseURL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: decoding the %d answer: %v", method, path, resp.StatusCode, err)
		}
	}
	return resp
}

type v1Error struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// A signed-in person makes an API token, a script uses it under /api/v1, and it stops
// working when it is revoked. The session and the token each open only their own side.
func TestAPITokenLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	run := time.Now().UnixNano()
	email := fmt.Sprintf("api-token-%d@example.com", run)
	browser := newClient()
	loginAs(t, browser, &mockoidc.MockUser{
		Subject:           fmt.Sprintf("api-token-%d", run),
		Email:             email,
		EmailVerified:     true,
		PreferredUsername: "api-token-user",
	}, "", nil)
	script := &http.Client{} // no cookies: a script has only its token

	// The session is not a way into /api/v1.
	var refused v1Error
	if resp := apiCall(t, browser, "GET", "/api/v1/me", "", nil, &refused); resp.StatusCode != http.StatusUnauthorized || refused.Code != "missing_token" {
		t.Fatalf("/api/v1/me with a session and no token: %d %+v, want 401 missing_token", resp.StatusCode, refused)
	}

	var scopes []struct {
		Scope       string `json:"scope"`
		Description string `json:"description"`
	}
	apiCall(t, browser, "GET", "/api/tokens/scopes", "", nil, &scopes)
	if len(scopes) == 0 || scopes[0].Scope != "profile:read" || scopes[0].Description == "" {
		t.Fatalf("scopes = %+v, want profile:read with a description", scopes)
	}

	var created struct {
		Token    string `json:"token"`
		APIToken struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"api_token"`
	}
	resp := apiCall(t, browser, "POST", "/api/tokens", "", map[string]any{
		"name": "integration test", "scopes": []string{"profile:read"}, "expires_in_days": 7,
	}, &created)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("creating a token: status %d", resp.StatusCode)
	}
	// The default prefix, since the test's config sets none.
	if !strings.HasPrefix(created.Token, "jgo_") || created.APIToken.Status != "active" {
		t.Fatalf("created = %+v, want an active token that starts with jgo_", created)
	}

	var me struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
		Token struct {
			ID     string   `json:"id"`
			Scopes []string `json:"scopes"`
		} `json:"token"`
	}
	if resp := apiCall(t, script, "GET", "/api/v1/me", created.Token, nil, &me); resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/v1/me with the token: status %d", resp.StatusCode)
	}
	if me.User.Email != email || me.Token.ID != created.APIToken.ID || len(me.Token.Scopes) != 1 {
		t.Errorf("me = %+v, want the token's owner %s and the token", me, email)
	}

	// A path that is not an endpoint answers in JSON, not with the frontend's page.
	var missing v1Error
	resp = apiCall(t, script, "GET", "/api/v1/nothing-here", created.Token, nil, &missing)
	if resp.StatusCode != http.StatusNotFound || missing.Code != "not_found" {
		t.Errorf("an unknown /api/v1 path: %d %+v, want 404 not_found", resp.StatusCode, missing)
	}

	// The token is not a way into the endpoints for signed-in people.
	if resp := apiCall(t, script, "GET", "/api/tokens", created.Token, nil, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("/api/tokens with a token and no session: status %d, want 401", resp.StatusCode)
	}

	// Everyone's tokens are for admins in admin mode.
	if resp := apiCall(t, browser, "GET", "/api/admin/tokens", "", nil, nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("/api/admin/tokens as an ordinary user: status %d, want 403", resp.StatusCode)
	}

	var listed []struct {
		ID         string  `json:"id"`
		LastUsedAt *string `json:"last_used_at"`
	}
	apiCall(t, browser, "GET", "/api/tokens", "", nil, &listed)
	if len(listed) != 1 || listed[0].ID != created.APIToken.ID || listed[0].LastUsedAt == nil {
		t.Errorf("tokens = %+v, want the one token, with its last use", listed)
	}

	if resp := apiCall(t, browser, "DELETE", "/api/tokens/"+created.APIToken.ID, "", nil, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoking: status %d", resp.StatusCode)
	}
	var revoked v1Error
	if resp := apiCall(t, script, "GET", "/api/v1/me", created.Token, nil, &revoked); resp.StatusCode != http.StatusUnauthorized || revoked.Code != "invalid_token" {
		t.Errorf("the revoked token: %d %+v, want 401 invalid_token", resp.StatusCode, revoked)
	}
}

// The API describes itself to anyone, signed in or not, and what it describes is there.
func TestAPIDescription(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	var doc struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
		Paths map[string]map[string]struct {
			Scope string `json:"x-required-scope"`
		} `json:"paths"`
	}
	resp := apiCall(t, &http.Client{}, "GET", "/api/v1/openapi.json", "", nil, &doc)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("openapi.json: status %d, Content-Type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if doc.OpenAPI != "3.1.0" || doc.Info.Title != "Testapp API" {
		t.Errorf("openapi %q, title %q, want 3.1.0 and the project's title", doc.OpenAPI, doc.Info.Title)
	}
	if got := doc.Paths["/api/v1/me"]["get"].Scope; got != "profile:read" {
		t.Errorf("/api/v1/me requires %q in the description, want profile:read", got)
	}

	resp = apiCall(t, &http.Client{}, "GET", "/api/v1/openapi.yaml", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/yaml") {
		t.Errorf("openapi.yaml: status %d, Content-Type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}
