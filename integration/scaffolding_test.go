package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestScaffoldingRequiresModuleFlag tests that juango init requires -m flag
func TestScaffoldingRequiresModuleFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// Try init without -m flag - should fail
	initCmd := exec.Command(juangoBin, "init", "myapp")
	initCmd.Dir = tmpDir
	output, err := initCmd.CombinedOutput()

	if err == nil {
		t.Fatal("Expected init to fail without -m flag, but it succeeded")
	}

	if !strings.Contains(string(output), "required flag") || !strings.Contains(string(output), "module") {
		t.Errorf("Expected error about required module flag, got: %s", output)
	}
}

// TestScaffoldingRequiresNpm tests that juango init checks for npm
func TestScaffoldingRequiresNpm(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// Run init with empty PATH (no npm available)
	initCmd := exec.Command(juangoBin, "init", "myapp", "-m", "github.com/test/myapp")
	initCmd.Dir = tmpDir
	initCmd.Env = []string{"PATH="} // Empty PATH

	output, err := initCmd.CombinedOutput()

	if err == nil {
		t.Fatal("Expected init to fail without npm in PATH, but it succeeded")
	}

	if !strings.Contains(string(output), "npm not found") {
		t.Errorf("Expected error about npm not found, got: %s", output)
	}
}

// TestScaffoldingModulePath tests that the provided module path is used correctly
func TestScaffoldingModulePath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tests := []struct {
		name           string
		projectName    string
		moduleFlag     string
		expectedModule string
	}{
		{
			name:           "github module path",
			projectName:    "myapp",
			moduleFlag:     "github.com/myorg/myapp",
			expectedModule: "github.com/myorg/myapp",
		},
		{
			name:           "gitlab module path",
			projectName:    "myapp",
			moduleFlag:     "gitlab.com/myuser/myapp",
			expectedModule: "gitlab.com/myuser/myapp",
		},
		{
			name:           "custom domain",
			projectName:    "myapp",
			moduleFlag:     "git.example.com/team/myapp",
			expectedModule: "git.example.com/team/myapp",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir, err := os.MkdirTemp("", "juango-scaffold-test-*")
			if err != nil {
				t.Fatalf("Failed to create temp dir: %v", err)
			}
			defer os.RemoveAll(tmpDir)

			// Build juango CLI
			juangoBin := filepath.Join(tmpDir, "juango")
			buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
			buildCmd.Dir = projectRoot()
			if output, err := buildCmd.CombinedOutput(); err != nil {
				t.Fatalf("Failed to build juango: %v\n%s", err, output)
			}

			// Run init with module flag
			initCmd := exec.Command(juangoBin, "init", tt.projectName, "-m", tt.moduleFlag)
			initCmd.Dir = tmpDir
			if output, err := initCmd.CombinedOutput(); err != nil {
				t.Fatalf("juango init failed: %v\n%s", err, output)
			}

			// Check the generated go.mod
			goModPath := filepath.Join(tmpDir, tt.projectName, "go.mod")
			goModContent, err := os.ReadFile(goModPath)
			if err != nil {
				t.Fatalf("Failed to read go.mod: %v", err)
			}

			// Extract module path from go.mod
			moduleRegex := regexp.MustCompile(`module\s+(\S+)`)
			matches := moduleRegex.FindStringSubmatch(string(goModContent))
			if len(matches) < 2 {
				t.Fatalf("Could not find module path in go.mod:\n%s", goModContent)
			}

			actualModule := matches[1]
			if actualModule != tt.expectedModule {
				t.Errorf("Module path mismatch:\n  expected: %s\n  actual:   %s", tt.expectedModule, actualModule)
			}
		})
	}
}

// TestScaffoldingFrontendDependencies tests that the frontend has no invalid npm dependencies
func TestScaffoldingFrontendDependencies(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-frontend-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build and run juango init
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	initCmd := exec.Command(juangoBin, "init", "testapp", "-m", "github.com/test/testapp")
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	// Read and validate package.json
	packageJSONPath := filepath.Join(tmpDir, "testapp", "frontend", "package.json")
	packageJSONContent, err := os.ReadFile(packageJSONPath)
	if err != nil {
		t.Fatalf("Failed to read package.json: %v", err)
	}

	var packageJSON map[string]interface{}
	if err := json.Unmarshal(packageJSONContent, &packageJSON); err != nil {
		t.Fatalf("Failed to parse package.json: %v", err)
	}

	// Check dependencies
	deps, ok := packageJSON["dependencies"].(map[string]interface{})
	if !ok {
		t.Fatal("Could not find dependencies in package.json")
	}

	// List of dependencies that should NOT exist (unpublished packages)
	forbiddenDeps := []string{
		"@juango/ui",
	}

	for _, forbidden := range forbiddenDeps {
		if _, exists := deps[forbidden]; exists {
			t.Errorf("package.json contains unpublished dependency: %s", forbidden)
		}
	}

	// List of dependencies that SHOULD exist
	requiredDeps := []string{
		"react",
		"react-dom",
		"react-router-dom",
		"@radix-ui/react-slot",
	}

	for _, required := range requiredDeps {
		if _, exists := deps[required]; !exists {
			t.Errorf("package.json missing required dependency: %s", required)
		}
	}
}

// TestScaffoldingFrontendImports tests that frontend files use valid local imports
func TestScaffoldingFrontendImports(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-imports-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build and run juango init
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	initCmd := exec.Command(juangoBin, "init", "testapp", "-m", "github.com/test/testapp")
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	// Files to check for @juango/ui imports
	filesToCheck := []string{
		"frontend/src/App.tsx",
		"frontend/src/pages/Home.tsx",
		"frontend/src/pages/Login.tsx",
		"frontend/src/components/Layout.tsx",
	}

	for _, file := range filesToCheck {
		filePath := filepath.Join(tmpDir, "testapp", file)
		content, err := os.ReadFile(filePath)
		if err != nil {
			t.Errorf("Failed to read %s: %v", file, err)
			continue
		}

		if strings.Contains(string(content), "@juango/ui") {
			t.Errorf("%s contains import from @juango/ui (unpublished package)", file)
		}
	}

	// Verify required files exist
	requiredFiles := []string{
		"frontend/src/contexts/AuthContext.tsx",
		"frontend/src/contexts/AdminContext.tsx",
		"frontend/src/contexts/BreadcrumbContext.tsx",
		"frontend/src/components/ProtectedRoute.tsx",
		"frontend/src/components/ui/button.tsx",
		"frontend/src/components/ui/card.tsx",
		"frontend/src/lib/api.ts",
		"frontend/src/lib/types.ts",
		"frontend/src/lib/utils.ts",
	}

	for _, file := range requiredFiles {
		filePath := filepath.Join(tmpDir, "testapp", file)
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			t.Errorf("Required file missing: %s", file)
		}
	}
}

// TestScaffoldingProjectStructure validates the overall project structure
func TestScaffoldingProjectStructure(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-structure-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build and run juango init
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	initCmd := exec.Command(juangoBin, "init", "myproject", "-m", "github.com/test/myproject")
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	projectDir := filepath.Join(tmpDir, "myproject")

	// Check required directories
	requiredDirs := []string{
		"cmd/myproject",
		"cmd/myproject/cli",
		"internal/api",
		"internal/database",
		"internal/database/sql",
		"internal/tasks",
		"internal/types",
		"internal/web/admin",
		"internal/web/apitoken",
		"internal/web/auth",
		"internal/web/clientip",
		"internal/web/database",
		"internal/web/frontend",
		"internal/web/middleware",
		"internal/web/tasks",
		"internal/web/types",
		"frontend/src",
		"frontend/src/components",
		"frontend/src/pages",
		"frontend/src/lib",
		"scripts",
	}

	for _, dir := range requiredDirs {
		dirPath := filepath.Join(projectDir, dir)
		if info, err := os.Stat(dirPath); os.IsNotExist(err) || !info.IsDir() {
			t.Errorf("Required directory missing: %s", dir)
		}
	}

	// Check required files
	requiredFiles := []string{
		"go.mod",
		"go.sum",
		"app.go",
		"config.example.yml",
		".gitignore",
		".goreleaser.yml",
		"justfile",
		"AGENTS.md",
		"README.md",
		"cmd/myproject/myproject.go",
		"cmd/myproject/cli/root.go",
		"cmd/myproject/cli/serve.go",
		"cmd/myproject/cli/make_admin.go",
		"cmd/myproject/cli/list_admins.go",
		"cmd/myproject/cli/remove_admin.go",
		"cmd/myproject/cli/db.go",
		"cmd/myproject/cli/worker.go",
		"internal/api/app.go",
		"internal/api/tasks.go",
		"internal/api/scopes.go",
		"internal/api/openapi.go",
		"internal/api/openapi_test.go",
		"internal/api/openapi/v1.yaml",
		"frontend/src/pages/ApiDocs.tsx",
		"frontend/src/lib/openapi.ts",
		"internal/api/v1.go",
		"internal/database/api_token.go",
		"internal/database/api_token_test.go",
		"internal/database/service_account.go",
		"internal/database/service_account_test.go",
		"frontend/src/pages/admin/ServiceAccounts.tsx",
		"internal/web/apitoken/auth.go",
		"frontend/src/pages/Tokens.tsx",
		"frontend/src/pages/Tokens.test.tsx",
		"frontend/src/pages/admin/Tokens.tsx",
		"internal/database/db.go",
		"internal/database/README.md",
		"internal/database/sql/schema.sql",
		"internal/tasks/registry.go",
		"internal/tasks/dummy.go",
		"internal/types/config.go",
		"internal/web/doc.go",
		"internal/web/LICENSE",
		"internal/web/auth/session.go",
		"internal/web/auth/session_test.go",
		"frontend/package.json",
		"frontend/vite.config.ts",
		"frontend/tsconfig.json",
		"frontend/index.html",
		"frontend/src/App.tsx",
		"frontend/src/main.tsx",
		"frontend/src/test/setup.ts",
		"frontend/src/lib/utils.test.ts",
		"scripts/build_frontend.sh",
	}

	for _, file := range requiredFiles {
		filePath := filepath.Join(projectDir, file)
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			t.Errorf("Required file missing: %s", file)
		}
	}
}

// TestScaffoldingFullBuild tests that scaffolded project can build completely
func TestScaffoldingFullBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-build-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// Create scaffolded project
	initCmd := exec.Command(juangoBin, "init", "testapp", "-m", "github.com/test/testapp")
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	// What init left is built as it is: nothing is added to go.mod first.
	projectDir := filepath.Join(tmpDir, "testapp")

	// Build frontend
	npmBuildCmd := exec.Command("npm", "run", "build")
	npmBuildCmd.Dir = filepath.Join(tmpDir, "testapp", "frontend")
	if output, err := npmBuildCmd.CombinedOutput(); err != nil {
		t.Fatalf("npm run build failed: %v\n%s", err, output)
	}

	// Verify dist exists
	distPath := filepath.Join(tmpDir, "testapp", "frontend", "dist", "index.html")
	if _, err := os.Stat(distPath); os.IsNotExist(err) {
		t.Error("dist/index.html not created after build")
	}

	// Run the scaffolded frontend's vitest suite
	npmTestCmd := exec.Command("npm", "test")
	npmTestCmd.Dir = filepath.Join(tmpDir, "testapp", "frontend")
	if output, err := npmTestCmd.CombinedOutput(); err != nil {
		t.Fatalf("npm test (vitest) failed: %v\n%s", err, output)
	}

	// Build Go backend (needs frontend dist)
	goBuildCmd := exec.Command("go", "build", "-o", "testapp", "./cmd/testapp")
	goBuildCmd.Dir = projectDir
	if output, err := goBuildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}

	// Verify binary exists
	binaryPath := filepath.Join(tmpDir, "testapp", "testapp")
	if _, err := os.Stat(binaryPath); os.IsNotExist(err) {
		t.Error("testapp binary not created after build")
	}

	// The project has its own copy of the frame, and the copy's tests pass there.
	for _, args := range [][]string{
		{"vet", "./cmd/...", "./internal/...", "."},
		{"test", "./cmd/...", "./internal/...", "."},
		{"mod", "tidy", "-diff"},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = projectDir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("go %s failed in the generated project: %v\n%s", strings.Join(args, " "), err, output)
		}
	}

	// Nothing in it depends on juango.
	err = filepath.WalkDir(projectDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		// An import in Go source, a requirement in go.mod, a checksum in go.sum.
		var dependency string
		switch name := d.Name(); {
		case strings.HasSuffix(name, ".go"):
			dependency = `"github.com/juanfont/juango`
		case name == "go.mod", name == "go.sum":
			dependency = "github.com/juanfont/juango "
		default:
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(content), dependency) {
			rel, _ := filepath.Rel(projectDir, path)
			t.Errorf("%s depends on juango", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the generated project: %v", err)
	}
}

// TestScaffoldingExistingDirectory tests init against a directory that is already
// there: refused unless asked for, never overwriting what it holds, and never removed
// when a later step fails, which is what init does to a directory it made itself.
func TestScaffoldingExistingDirectory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the failing npm is a shell script")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-existing-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// A node that passes the version check and an npm that fails, ahead of the real
	// ones on PATH: init gets as far as installing dependencies and stops there.
	failingBin := filepath.Join(tmpDir, "failing-bin")
	if err := os.MkdirAll(failingBin, 0755); err != nil {
		t.Fatalf("Failed to create bin dir: %v", err)
	}
	for name, script := range map[string]string{
		"node": "#!/bin/sh\necho v22.13.0\n",
		"npm":  "#!/bin/sh\necho 'npm: simulated failure' >&2\nexit 1\n",
	} {
		if err := os.WriteFile(filepath.Join(failingBin, name), []byte(script), 0755); err != nil {
			t.Fatalf("Failed to write fake %s: %v", name, err)
		}
	}
	failingPath := "PATH=" + failingBin + string(os.PathListSeparator) + os.Getenv("PATH")

	// existing makes a directory holding a .gitignore and a file init knows nothing
	// about, as a freshly cloned repository would.
	const mine = "# mine\n/secrets\n"
	existing := func(t *testing.T, name string) string {
		t.Helper()
		dir := filepath.Join(tmpDir, name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("Failed to create %s: %v", name, err)
		}
		for _, file := range []string{".gitignore", "Design.md"} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(mine), 0644); err != nil {
				t.Fatalf("Failed to write %s: %v", file, err)
			}
		}
		return dir
	}
	untouched := func(t *testing.T, dir string) {
		t.Helper()
		for _, file := range []string{".gitignore", "Design.md"} {
			got, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatalf("%s is gone: %v", file, err)
			}
			if string(got) != mine {
				t.Errorf("%s was changed: %q", file, got)
			}
		}
	}
	initIn := func(name string, env []string, extraArgs ...string) (string, error) {
		args := append([]string{"init", name, "-m", "git.example.com/team/" + name}, extraArgs...)
		cmd := exec.Command(juangoBin, args...)
		cmd.Dir = tmpDir
		cmd.Env = append(os.Environ(), env...)
		output, err := cmd.CombinedOutput()
		return string(output), err
	}

	t.Run("refused without the flag", func(t *testing.T) {
		dir := existing(t, "refused")

		output, err := initIn("refused", nil)
		if err == nil {
			t.Fatalf("Expected init to refuse an existing directory, but it succeeded:\n%s", output)
		}
		if !strings.Contains(output, "--existing") {
			t.Errorf("Expected the error to name --existing, got:\n%s", output)
		}
		untouched(t, dir)
		if _, err := os.Stat(filepath.Join(dir, "app.go")); !os.IsNotExist(err) {
			t.Errorf("Expected nothing to be generated in a refused directory, app.go: %v", err)
		}
	})

	t.Run("survives a failed install", func(t *testing.T) {
		dir := existing(t, "survives")

		output, err := initIn("survives", []string{failingPath}, "--existing")
		if err == nil {
			t.Fatalf("Expected init to fail with a failing npm, but it succeeded:\n%s", output)
		}
		if !strings.Contains(output, "npm install failed") {
			t.Fatalf("Expected init to fail at npm install, got:\n%s", output)
		}
		untouched(t, dir)
		if _, err := os.Stat(filepath.Join(dir, "app.go")); err != nil {
			t.Errorf("Expected the files generated before the failure to be left in place, app.go: %v", err)
		}
	})

	t.Run("a directory init made is still removed when the install fails", func(t *testing.T) {
		output, err := initIn("made-by-init", []string{failingPath})
		if err == nil {
			t.Fatalf("Expected init to fail with a failing npm, but it succeeded:\n%s", output)
		}
		if _, err := os.Stat(filepath.Join(tmpDir, "made-by-init")); !os.IsNotExist(err) {
			t.Errorf("Expected init to remove the directory it made, stat: %v", err)
		}
	})

	t.Run("generates around what is there", func(t *testing.T) {
		dir := existing(t, "around")

		output, err := initIn("around", nil, "--existing")
		if err != nil {
			t.Fatalf("juango init --existing failed: %v\n%s", err, output)
		}
		untouched(t, dir)
		if !strings.Contains(output, "Kept 1 file(s)") || !strings.Contains(output, "  .gitignore\n") {
			t.Errorf("Expected init to report the .gitignore it kept, and only that, got:\n%s", output)
		}
		for _, generated := range []string{"app.go", "go.mod", "justfile", "frontend/package.json", "frontend/node_modules"} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(generated))); err != nil {
				t.Errorf("Expected %s in the scaffolded directory: %v", generated, err)
			}
		}
	})
}

// TestScaffoldingHyphenatedName tests that a hyphenated project name builds. The name
// goes into paths and the binary as written, but the root Go package cannot carry the
// hyphen: "package acme-portal" does not compile.
func TestScaffoldingHyphenatedName(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	const projectName = "acme-portal"

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-hyphen-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// Create scaffolded project
	initCmd := exec.Command(juangoBin, "init", projectName, "-m", "git.example.com/team/"+projectName)
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	projectDir := filepath.Join(tmpDir, projectName)

	// The backend embeds frontend/dist; a placeholder stands in for a frontend build.
	distDir := filepath.Join(projectDir, "frontend", "dist")
	if err := os.MkdirAll(distDir, 0755); err != nil {
		t.Fatalf("Failed to create dist dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<!DOCTYPE html><html></html>"), 0644); err != nil {
		t.Fatalf("Failed to write index.html: %v", err)
	}

	goBuildCmd := exec.Command("go", "build", "-o", projectName, "./cmd/"+projectName)
	goBuildCmd.Dir = projectDir
	if output, err := goBuildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}

	// The binary runs under the name as written.
	versionCmd := exec.Command(filepath.Join(projectDir, projectName), "--help")
	output, err := versionCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running the built binary failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), projectName) {
		t.Errorf("Expected the binary's help to name %s, got:\n%s", projectName, output)
	}
}

// TestScaffoldingWithMockOIDC tests that scaffolded project runs with mock OIDC
func TestScaffoldingWithMockOIDC(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Skip if npm not available
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not available, skipping test")
	}

	tmpDir, err := os.MkdirTemp("", "juango-scaffold-oidc-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	projectDir := filepath.Join(tmpDir, "testapp")

	// Build juango CLI
	juangoBin := filepath.Join(tmpDir, "juango")
	buildCmd := exec.Command("go", "build", "-o", juangoBin, ".")
	buildCmd.Dir = projectRoot()
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build juango: %v\n%s", err, output)
	}

	// Create scaffolded project
	initCmd := exec.Command(juangoBin, "init", "testapp", "-m", "github.com/test/testapp")
	initCmd.Dir = tmpDir
	if output, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("juango init failed: %v\n%s", err, output)
	}

	// Build frontend
	npmBuildCmd := exec.Command("npm", "run", "build")
	npmBuildCmd.Dir = filepath.Join(projectDir, "frontend")
	if output, err := npmBuildCmd.CombinedOutput(); err != nil {
		t.Fatalf("npm run build failed: %v\n%s", err, output)
	}

	// Build the app
	appBuildCmd := exec.Command("go", "build", "-o", "testapp", "./cmd/testapp")
	appBuildCmd.Dir = projectDir
	if output, err := appBuildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}

	// Start mock OIDC server using juango mockoidc command
	mockOIDCPortNumber, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	mockOIDCPort := strconv.Itoa(mockOIDCPortNumber)
	mockOIDCUsers := `[{"subject":"test-user","email":"test@example.com","preferred_username":"testuser","email_verified":true}]`

	mockOIDCCmd := exec.Command(juangoBin, "mockoidc")
	mockOIDCCmd.Env = append(os.Environ(),
		"MOCKOIDC_CLIENT_ID=test-client",
		"MOCKOIDC_CLIENT_SECRET=test-secret",
		"MOCKOIDC_ADDR=localhost",
		"MOCKOIDC_PORT="+mockOIDCPort,
		"MOCKOIDC_USERS="+mockOIDCUsers,
	)
	var mockOIDCOutput strings.Builder
	mockOIDCCmd.Stdout = &mockOIDCOutput
	mockOIDCCmd.Stderr = &mockOIDCOutput
	if err := mockOIDCCmd.Start(); err != nil {
		t.Fatalf("Failed to start mock OIDC: %v", err)
	}
	defer func() {
		mockOIDCCmd.Process.Kill()
		mockOIDCCmd.Wait()
	}()

	// Wait for mock OIDC to be ready
	// mockoidc serves the OIDC endpoints under /oidc path
	mockOIDCBaseURL := "http://127.0.0.1:" + mockOIDCPort
	wellKnownURL := mockOIDCBaseURL + "/oidc/.well-known/openid-configuration"
	t.Logf("Waiting for mock OIDC at %s", wellKnownURL)
	if !waitForEndpoint(wellKnownURL, 10*time.Second) {
		t.Fatalf("Mock OIDC server did not become ready. Output:\n%s", mockOIDCOutput.String())
	}

	// Fetch the actual issuer from the well-known config
	resp, err := http.Get(wellKnownURL)
	if err != nil {
		t.Fatalf("Failed to fetch well-known config: %v", err)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("Failed to read well-known config body: %v", err)
	}
	t.Logf("Well-known config response: %s", string(bodyBytes))

	var oidcConfig map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &oidcConfig); err != nil {
		t.Fatalf("Failed to decode well-known config: %v\nBody: %s", err, string(bodyBytes))
	}
	mockOIDCIssuer, ok := oidcConfig["issuer"].(string)
	if !ok {
		t.Fatalf("Issuer not found or not a string in well-known config: %v", oidcConfig)
	}
	t.Logf("Mock OIDC ready, issuer: %s", mockOIDCIssuer)

	// Create config file
	appPortNumber, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	appPort := strconv.Itoa(appPortNumber)
	configPath := filepath.Join(projectDir, "config.yml")
	config := `
listen_addr: ":` + appPort + `"
advertise_url: "http://localhost:` + appPort + `"
admin_mode_timeout: 30m

database:
  path: "` + projectDir + `/test.db"

session:
  cookie_name: "testapp_session"
  cookie_expiry: 24h
  authentication_key: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  encryption_key: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

oidc:
  issuer: "` + mockOIDCIssuer + `"
  client_id: "test-client"
  client_secret: "test-secret"
  scopes:
    - openid
    - profile
    - email

redis:
  addr: "localhost:6379"

logging:
  level: debug
  format: text
`
	if err := os.WriteFile(configPath, []byte(config), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	// Start the app
	appCmd := exec.Command(filepath.Join(projectDir, "testapp"), "serve", "-c", configPath)
	appCmd.Dir = projectDir
	var appOutput strings.Builder
	appCmd.Stdout = &appOutput
	appCmd.Stderr = &appOutput
	if err := appCmd.Start(); err != nil {
		t.Fatalf("Failed to start app: %v", err)
	}
	defer func() {
		appCmd.Process.Kill()
		appCmd.Wait()
	}()

	// Wait for app to be ready (session endpoint returns 401 when unauthenticated)
	appURL := "http://localhost:" + appPort
	if !waitForEndpointAnyStatus(appURL+"/api/auth/session", 10*time.Second) {
		t.Fatalf("App server did not become ready. Output:\n%s", appOutput.String())
	}

	// Test unauthenticated session
	sessionResp, err := http.Get(appURL + "/api/auth/session")
	if err != nil {
		t.Fatalf("Failed to get session: %v", err)
	}
	defer sessionResp.Body.Close()

	var sessionData map[string]interface{}
	if err := json.NewDecoder(sessionResp.Body).Decode(&sessionData); err != nil {
		t.Fatalf("Failed to decode session: %v", err)
	}

	if sessionData["authenticated"] != false {
		t.Errorf("Expected unauthenticated session, got: %v", sessionData)
	}

	// Test health endpoint
	healthResp, err := http.Get(appURL + "/api/health")
	if err != nil {
		t.Fatalf("Failed to get health: %v", err)
	}
	defer healthResp.Body.Close()

	if healthResp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 from health endpoint, got: %d", healthResp.StatusCode)
	}

	var healthData map[string]interface{}
	if err := json.NewDecoder(healthResp.Body).Decode(&healthData); err != nil {
		t.Fatalf("Failed to decode health response: %v", err)
	}

	if healthData["status"] != "ok" {
		t.Errorf("Expected health status 'ok', got: %v", healthData["status"])
	}

	if healthData["database"] != "ok" {
		t.Errorf("Expected database status 'ok', got: %v", healthData["database"])
	}

	t.Log("Scaffolded app is running with mock OIDC!")
}

func waitForEndpoint(url string, timeout time.Duration) bool {
	return waitForEndpointWithStatus(url, timeout, func(status int) bool {
		return status >= 200 && status < 300
	})
}

func waitForEndpointAnyStatus(url string, timeout time.Duration) bool {
	return waitForEndpointWithStatus(url, timeout, func(status int) bool {
		return status > 0
	})
}

func waitForEndpointWithStatus(url string, timeout time.Duration, acceptStatus func(int) bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			status := resp.StatusCode
			resp.Body.Close()
			if acceptStatus(status) {
				return true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
