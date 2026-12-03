package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oauth2-proxy/mockoidc"
)

// Shared test infrastructure
var (
	testServer    *testServerInfo
	mockOIDC      *mockoidc.MockOIDC
	serverBaseURL string
)

type testServerInfo struct {
	tmpDir      string
	projectDir  string
	projectName string
	binPath     string
	configPath  string
	redisAddr   string
	cmd         *exec.Cmd
	cancel      context.CancelFunc
	output      *bytes.Buffer
}

// redisAddr returns the Redis address for the smoke test, honoring REDIS_ADDR
// (set by the containerized runner) and falling back to a local default.
func redisAddr() string {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return addr
	}
	return "localhost:6379"
}

// redisReachable reports whether a Redis server accepts TCP connections at addr.
func redisReachable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// freePort asks the kernel for a TCP port nothing is listening on. A fixed port fails
// on a machine where something else already has it, and worse than that: the app
// cannot bind, the readiness check is answered by the other process, and every test
// then runs against it.
func freePort() (int, error) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, fmt.Errorf("failed to find a free port: %w", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// projectRoot returns the root directory of the juango project
func projectRoot() string {
	_, filename, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(filename))
}

func TestMain(m *testing.M) {
	// Parse flags first (required before calling testing.Short())
	flag.Parse()

	// Skip setup in short mode
	if testing.Short() {
		os.Exit(m.Run())
	}

	var exitCode int
	defer func() {
		teardown()
		os.Exit(exitCode)
	}()

	if err := setup(); err != nil {
		fmt.Fprintf(os.Stderr, "Setup failed: %v\n", err)
		exitCode = 1
		return
	}

	exitCode = m.Run()
}

func setup() error {
	fmt.Println("=== SETUP: Building test infrastructure ===")

	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "juango-integration-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}

	projectName := "testapp"
	projectDir := filepath.Join(tmpDir, projectName)

	// Build the juango CLI
	fmt.Println("Building juango CLI...")
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to build juango CLI: %w\n%s", err, output)
	}

	// Initialize the project
	fmt.Println("Initializing test project...")
	initCmd := exec.Command(juangoBin, "init", projectName, "-m", "github.com/test/"+projectName)
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to init project: %w\n%s", err, output)
	}

	// Start mock OIDC provider
	fmt.Println("Starting mock OIDC provider...")
	mockOIDC, err = mockoidc.Run()
	if err != nil {
		return fmt.Errorf("failed to start mock OIDC: %w", err)
	}

	// Create config file
	port, err := freePort()
	if err != nil {
		return err
	}
	serverBaseURL = fmt.Sprintf("http://localhost:%d", port)

	configPath := filepath.Join(projectDir, "config.yml")
	config := fmt.Sprintf(`
listen_addr: ":%d"
advertise_url: "%s"
admin_mode_timeout: 30m

database:
  path: "%s/test.db"

session:
  cookie_name: "testapp_session"
  cookie_expiry: 24h
  authentication_key: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  encryption_key: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

oidc:
  issuer: "%s"
  client_id: "%s"
  client_secret: "%s"
  scopes:
    - openid
    - profile
    - email

tasks:
  enabled: true

redis:
  addr: "%s"

logging:
  level: debug
  format: text
`, port, serverBaseURL, projectDir, mockOIDC.Issuer(), mockOIDC.ClientID, mockOIDC.ClientSecret, redisAddr())

	if err := os.WriteFile(configPath, []byte(config), 0644); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	// Create minimal frontend dist directory
	fmt.Println("Creating frontend dist...")
	distDir := filepath.Join(projectDir, "frontend", "dist")
	if err := os.MkdirAll(distDir, 0755); err != nil {
		return fmt.Errorf("failed to create dist dir: %w", err)
	}

	indexHTML := `<!DOCTYPE html><html><head><title>Test</title></head><body><div id="root">Test App</div></body></html>`
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte(indexHTML), 0644); err != nil {
		return fmt.Errorf("failed to write index.html: %w", err)
	}

	// Add replace directive for local juango
	fmt.Println("Configuring go.mod...")
	goModPath := filepath.Join(projectDir, "go.mod")
	goModContent, err := os.ReadFile(goModPath)
	if err != nil {
		return fmt.Errorf("failed to read go.mod: %w", err)
	}
	replaceDirective := fmt.Sprintf("\nreplace github.com/juanfont/juango => %s\n", projectRoot())
	if err := os.WriteFile(goModPath, append(goModContent, []byte(replaceDirective)...), 0644); err != nil {
		return fmt.Errorf("failed to update go.mod: %w", err)
	}

	// Run go mod tidy
	fmt.Println("Running go mod tidy...")
	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Dir = projectDir
	if output, err := tidyCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to run go mod tidy: %w\n%s", err, output)
	}

	// Build the project
	fmt.Println("Building test project...")
	projectBin := filepath.Join(projectDir, projectName)
	goBuildCmd := exec.Command("go", "build", "-o", projectBin, "./cmd/"+projectName)
	goBuildCmd.Dir = projectDir
	if output, err := goBuildCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to build project: %w\n%s", err, output)
	}

	// Start the server
	fmt.Println("Starting test server...")
	ctx, cancel := context.WithCancel(context.Background())

	serverCmd := exec.CommandContext(ctx, projectBin, "serve", "-c", configPath)
	serverCmd.Dir = projectDir

	var serverOutput bytes.Buffer
	serverCmd.Stdout = &serverOutput
	serverCmd.Stderr = &serverOutput

	if err := serverCmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("failed to start server: %w", err)
	}

	testServer = &testServerInfo{
		tmpDir:      tmpDir,
		projectDir:  projectDir,
		projectName: projectName,
		binPath:     projectBin,
		configPath:  configPath,
		redisAddr:   redisAddr(),
		cmd:         serverCmd,
		cancel:      cancel,
		output:      &serverOutput,
	}
	// Wait for server to be ready
	fmt.Println("Waiting for server to be ready...")
	if !waitForServer(serverBaseURL+"/api/auth/session", 10*time.Second) {
		return fmt.Errorf("server did not become ready in time.\nOutput: %s", serverOutput.String())
	}

	fmt.Println("=== SETUP COMPLETE ===")
	return nil
}

func teardown() {
	fmt.Println("\n=== TEARDOWN ===")

	if testServer != nil {
		fmt.Println("Stopping test server...")
		testServer.cancel()
		testServer.cmd.Wait()

		fmt.Println("Cleaning up temp directory...")
		os.RemoveAll(testServer.tmpDir)
	}

	if mockOIDC != nil {
		fmt.Println("Stopping mock OIDC...")
		mockOIDC.Shutdown()
	}

	fmt.Println("=== TEARDOWN COMPLETE ===")
}

func waitForServer(url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// newClient creates a new HTTP client with cookie jar
func newClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ============================================================================
// TESTS
// ============================================================================

func TestSessionUnauthenticated(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	client := newClient()

	resp, err := client.Get(serverBaseURL + "/api/auth/session")
	if err != nil {
		t.Fatalf("Failed to check session: %v", err)
	}
	defer resp.Body.Close()

	var sessionResp map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&sessionResp); err != nil {
		t.Fatalf("Failed to decode session response: %v", err)
	}

	if sessionResp["authenticated"] != false {
		t.Errorf("Expected unauthenticated, got: %v", sessionResp)
	}
}

func TestLoginRedirectsToOIDC(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	client := newClient()

	resp, err := client.Get(serverBaseURL + "/api/auth/login")
	if err != nil {
		t.Fatalf("Failed to call login: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusTemporaryRedirect {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("Expected redirect from login, got %d: %s", resp.StatusCode, body)
	}

	location := resp.Header.Get("Location")
	if !strings.Contains(location, mockOIDC.Issuer()) {
		t.Errorf("Expected redirect to OIDC issuer, got: %s", location)
	}
}

func TestProtectedEndpointReturns401(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	client := newClient()

	resp, err := client.Get(serverBaseURL + "/api/admin/mode/status")
	if err != nil {
		t.Fatalf("Failed to call admin endpoint: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected 401 from protected endpoint, got %d: %s", resp.StatusCode, body)
	}
}

func TestOIDCLoginFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Queue a user for the mock OIDC to return
	testUser := &mockoidc.MockUser{
		Subject:           "test-user-123",
		Email:             "test@example.com",
		PreferredUsername: "testuser",
		EmailVerified:     true,
	}
	mockOIDC.QueueUser(testUser)

	client := newClient()

	// Step 1: Call login endpoint and get OIDC redirect
	t.Log("Step 1: Starting OIDC login flow...")
	loginResp, err := client.Get(serverBaseURL + "/api/auth/login")
	if err != nil {
		t.Fatalf("Failed to call login: %v", err)
	}
	loginResp.Body.Close()

	if loginResp.StatusCode != http.StatusFound && loginResp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("Expected redirect from login, got %d", loginResp.StatusCode)
	}

	oidcAuthURL := loginResp.Header.Get("Location")
	t.Logf("  Redirected to OIDC: %s...", oidcAuthURL[:min(80, len(oidcAuthURL))])

	// Step 2: Follow redirect to mock OIDC and authenticate
	t.Log("Step 2: Authenticating with mock OIDC...")
	authResp, err := client.Get(oidcAuthURL)
	if err != nil {
		t.Fatalf("Failed to call OIDC auth: %v", err)
	}
	authResp.Body.Close()

	if authResp.StatusCode != http.StatusFound && authResp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("Expected redirect from OIDC auth, got %d", authResp.StatusCode)
	}

	callbackURL := authResp.Header.Get("Location")
	t.Logf("  OIDC callback: %s...", callbackURL[:min(80, len(callbackURL))])

	// Step 3: Follow callback redirect
	t.Log("Step 3: Following callback redirect...")
	callbackResp, err := client.Get(callbackURL)
	if err != nil {
		t.Fatalf("Failed to call callback: %v", err)
	}
	callbackResp.Body.Close()

	t.Logf("  Callback response status: %d", callbackResp.StatusCode)

	// Step 4: Verify session is now authenticated
	t.Log("Step 4: Verifying session is authenticated...")
	sessionResp, err := client.Get(serverBaseURL + "/api/auth/session")
	if err != nil {
		t.Fatalf("Failed to check session: %v", err)
	}
	defer sessionResp.Body.Close()

	var sessionData map[string]interface{}
	if err := json.NewDecoder(sessionResp.Body).Decode(&sessionData); err != nil {
		t.Fatalf("Failed to decode session response: %v", err)
	}

	if sessionData["authenticated"] != true {
		t.Logf("Session data: %+v", sessionData)
		t.Fatalf("Expected authenticated=true after login, got: %v", sessionData["authenticated"])
	}

	t.Log("  Session is authenticated!")

	// Verify user data
	if user, ok := sessionData["user"].(map[string]interface{}); ok {
		if user["email"] != "test@example.com" {
			t.Errorf("Expected email test@example.com, got %v", user["email"])
		}
		t.Logf("  User email: %v", user["email"])
	} else {
		t.Error("User data not found in session")
	}
}

func TestLogout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Queue a user and login first
	testUser := &mockoidc.MockUser{
		Subject:           "logout-test-user",
		Email:             "logout@example.com",
		PreferredUsername: "logoutuser",
		EmailVerified:     true,
	}
	mockOIDC.QueueUser(testUser)

	client := newClient()

	// Login
	loginResp, _ := client.Get(serverBaseURL + "/api/auth/login")
	loginResp.Body.Close()
	authResp, _ := client.Get(loginResp.Header.Get("Location"))
	authResp.Body.Close()
	callbackResp, _ := client.Get(authResp.Header.Get("Location"))
	callbackResp.Body.Close()

	// Verify logged in
	sessionResp, _ := client.Get(serverBaseURL + "/api/auth/session")
	var sessionData map[string]interface{}
	json.NewDecoder(sessionResp.Body).Decode(&sessionData)
	sessionResp.Body.Close()

	if sessionData["authenticated"] != true {
		t.Fatal("Expected to be authenticated before logout")
	}

	// Logout
	t.Log("Logging out...")
	logoutResp, err := client.Post(serverBaseURL+"/api/auth/logout", "application/json", nil)
	if err != nil {
		t.Fatalf("Failed to logout: %v", err)
	}
	logoutResp.Body.Close()

	// Verify logged out
	sessionResp2, _ := client.Get(serverBaseURL + "/api/auth/session")
	var sessionData2 map[string]interface{}
	json.NewDecoder(sessionResp2.Body).Decode(&sessionData2)
	sessionResp2.Body.Close()

	if sessionData2["authenticated"] != false {
		t.Errorf("Expected unauthenticated after logout, got: %v", sessionData2)
	}

	t.Log("Logout successful!")
}

func TestHealthEndpoint(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	client := newClient()

	resp, err := client.Get(serverBaseURL + "/api/health")
	if err != nil {
		t.Fatalf("Failed to get health endpoint: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("Expected 200 from health endpoint, got %d: %s", resp.StatusCode, string(body))
	}

	var healthData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&healthData); err != nil {
		t.Fatalf("Failed to decode health response: %v", err)
	}

	if healthData["status"] != "ok" {
		t.Errorf("Expected health status 'ok', got: %v", healthData["status"])
	}

	if healthData["database"] != "ok" {
		t.Errorf("Expected database status 'ok', got: %v", healthData["database"])
	}

	t.Log("Health endpoint is working!")
}

// loginAs runs the whole OIDC flow for user and returns the callback's response, the
// one that sets the session and says where to go next. loginQuery is appended to the
// login URL; callbackHeaders ride on the callback request, the one the login audit
// record is written from.
func loginAs(t *testing.T, client *http.Client, user *mockoidc.MockUser, loginQuery string, callbackHeaders http.Header) *http.Response {
	t.Helper()

	mockOIDC.QueueUser(user)

	loginResp, err := client.Get(serverBaseURL + "/api/auth/login" + loginQuery)
	if err != nil {
		t.Fatalf("Failed to call login: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusFound {
		t.Fatalf("Expected redirect from login, got %d", loginResp.StatusCode)
	}

	authResp, err := client.Get(loginResp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("Failed to call OIDC auth: %v", err)
	}
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusFound {
		t.Fatalf("Expected redirect from OIDC auth, got %d", authResp.StatusCode)
	}

	req, err := http.NewRequest(http.MethodGet, authResp.Header.Get("Location"), nil)
	if err != nil {
		t.Fatalf("Failed to build callback request: %v", err)
	}
	for name, values := range callbackHeaders {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	callbackResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to call callback: %v", err)
	}
	callbackResp.Body.Close()
	if callbackResp.StatusCode != http.StatusFound {
		t.Fatalf("Expected redirect from callback, got %d", callbackResp.StatusCode)
	}

	return callbackResp
}

// sessionUser returns the user the session endpoint reports for client.
func sessionUser(t *testing.T, client *http.Client) map[string]interface{} {
	t.Helper()

	resp, err := client.Get(serverBaseURL + "/api/auth/session")
	if err != nil {
		t.Fatalf("Failed to check session: %v", err)
	}
	defer resp.Body.Close()

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("Failed to decode session response: %v", err)
	}
	if data["authenticated"] != true {
		t.Fatalf("Expected authenticated=true, got: %v", data)
	}
	user, ok := data["user"].(map[string]interface{})
	if !ok {
		t.Fatalf("User data not found in session: %v", data)
	}
	return user
}

// runApp runs a command of the scaffolded app against the test config.
func runApp(t *testing.T, args ...string) string {
	t.Helper()

	cmd := exec.Command(testServer.binPath, append(args, "-c", testServer.configPath)...)
	cmd.Dir = testServer.projectDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// adminEmails reads the emails out of list-admins' table.
func adminEmails(listAdminsOutput string) []string {
	var emails []string
	for _, line := range strings.Split(listAdminsOutput, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.Contains(fields[0], "@") {
			emails = append(emails, fields[0])
		}
	}
	return emails
}

// Signing in makes nobody an admin, not even the first user: admins are granted by
// hand with make-admin. Earlier tests have signed users in by the time this runs, so
// the admin list also says the first of them was not promoted. The only admins it may
// hold are the ones this test granted on an earlier run against the same database.
//
// With an admin at hand the test also reads the audit log, for two things only an
// admin can see: the fields arrive as plain values, and the login's address is the
// hop the trusted proxy appended to X-Forwarded-For, never the entry the client sent.
func TestAdminIsGrantedByHand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	const grantedPrefix = "granted-by-hand-"
	run := time.Now().UnixNano()
	email := fmt.Sprintf("%s%d@example.com", grantedPrefix, run)

	for _, admin := range adminEmails(runApp(t, "list-admins")) {
		if !strings.HasPrefix(admin, grantedPrefix) {
			t.Fatalf("%s is an admin, and nobody granted that: signing in must not make admins", admin)
		}
	}

	client := newClient()
	// The test client is on loopback, the default trusted proxy, so the header counts.
	// Its last entry is what a proxy would have appended; the first is the client's word.
	loginAs(t, client, &mockoidc.MockUser{
		Subject:           fmt.Sprintf("%s%d", grantedPrefix, run),
		Email:             email,
		PreferredUsername: fmt.Sprintf("granted%d", run),
		EmailVerified:     true,
	}, "", http.Header{"X-Forwarded-For": {"6.6.6.6, 203.0.113.9"}})

	user := sessionUser(t, client)
	if user["is_admin"] != false {
		t.Fatalf("Expected a freshly signed-in user not to be an admin, got is_admin=%v", user["is_admin"])
	}
	if deletedAt, present := user["deleted_at"]; present && deletedAt != nil {
		t.Errorf("Expected deleted_at to be null for an active user, got %v", deletedAt)
	}

	resp, err := client.Get(serverBaseURL + "/api/admin/users")
	if err != nil {
		t.Fatalf("Failed to call admin endpoint: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("Expected 403 from an admin endpoint before the grant, got %d", resp.StatusCode)
	}

	runApp(t, "make-admin", email)
	if admins := adminEmails(runApp(t, "list-admins")); !slices.Contains(admins, email) {
		t.Fatalf("Expected %s among the admins after make-admin, got %v", email, admins)
	}

	user = sessionUser(t, client)
	if user["is_admin"] != true {
		t.Fatalf("Expected is_admin=true after make-admin, got %v", user["is_admin"])
	}

	enableResp, err := client.Post(serverBaseURL+"/api/admin/mode/enable", "application/json",
		strings.NewReader(`{"reason":"integration test reads the audit log"}`))
	if err != nil {
		t.Fatalf("Failed to enable admin mode: %v", err)
	}
	enableResp.Body.Close()
	if enableResp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 enabling admin mode, got %d", enableResp.StatusCode)
	}

	logsResp, err := client.Get(serverBaseURL + "/api/admin/audit-logs?action=user.logged_in&limit=500")
	if err != nil {
		t.Fatalf("Failed to list audit logs: %v", err)
	}
	defer logsResp.Body.Close()
	if logsResp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 listing audit logs, got %d", logsResp.StatusCode)
	}

	var logs []map[string]interface{}
	if err := json.NewDecoder(logsResp.Body).Decode(&logs); err != nil {
		t.Fatalf("Failed to decode audit logs: %v", err)
	}

	var login map[string]interface{}
	for _, entry := range logs {
		if entry["resource_id"] == user["id"] {
			login = entry
			break
		}
	}
	if login == nil {
		t.Fatalf("No login audit record for user %v among %d records", user["id"], len(logs))
	}

	if login["actor_user_id"] != user["id"] {
		t.Errorf("Expected actor_user_id to be the user's ID as a string, got %#v", login["actor_user_id"])
	}
	if _, ok := login["user_agent"].(string); !ok {
		t.Errorf("Expected user_agent to be a string, got %#v", login["user_agent"])
	}
	if login["ip_address"] != "203.0.113.9" {
		t.Errorf("Expected the audit record to name 203.0.113.9, the hop the proxy appended, got %#v", login["ip_address"])
	}
}

// Login sends the user back where they were going, when that is a page of the app's
// own. Another site, or the API, is never a destination.
func TestLoginReturnsToNext(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tests := []struct {
		name string
		next string
		want string
	}{
		{"a page of the app", "/admin/users?tab=1", "/admin/users?tab=1"},
		{"no next", "", "/"},
		{"another site, protocol-relative", "//evil.example/x", "/"},
		{"another site, absolute", "https://evil.example/x", "/"},
		{"the API", "/api/health", "/"},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := ""
			if tt.next != "" {
				query = "?" + url.Values{"next": {tt.next}}.Encode()
			}

			callbackResp := loginAs(t, newClient(), &mockoidc.MockUser{
				Subject:           fmt.Sprintf("next-user-%d", i),
				Email:             fmt.Sprintf("next%d@example.com", i),
				PreferredUsername: fmt.Sprintf("next%d", i),
				EmailVerified:     true,
			}, query, nil)

			if got := callbackResp.Header.Get("Location"); got != tt.want {
				t.Errorf("After login with next=%q, redirected to %q, want %q", tt.next, got, tt.want)
			}
		})
	}
}

// Every response keeps the app out of other sites' frames, API and pages alike.
func TestNoFramesHeaders(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	for _, path := range []string{"/", "/api/health", "/api/auth/session"} {
		resp, err := http.Get(serverBaseURL + path)
		if err != nil {
			t.Fatalf("Failed to get %s: %v", path, err)
		}
		resp.Body.Close()

		if got := resp.Header.Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q, want DENY", path, got)
		}
		if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s: Content-Security-Policy = %q, want frame-ancestors 'none'", path, got)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
