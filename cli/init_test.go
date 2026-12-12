package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/juanfont/sqlitestore"
)

func TestGoPackageName(t *testing.T) {
	tests := []struct {
		projectName string
		want        string
	}{
		{"myapp", "myapp"},
		{"acme-portal", "acmeportal"},
		{"acme-internal-portal", "acmeinternalportal"},
		{"app2", "app2"},
		// None of these can name an importable Go package as they stand.
		{"2fa", "app2fa"},
		{"2fa-portal", "app2faportal"},
		{"go", "appgo"},
		{"type", "apptype"},
		{"main", "appmain"},
	}

	for _, tt := range tests {
		t.Run(tt.projectName, func(t *testing.T) {
			if !isValidProjectName(tt.projectName) {
				t.Fatalf("%q is not a valid project name; the case tests nothing", tt.projectName)
			}

			got := goPackageName(tt.projectName)
			if got != tt.want {
				t.Errorf("goPackageName(%q) = %q, want %q", tt.projectName, got, tt.want)
			}
			if !token.IsIdentifier(got) {
				t.Errorf("goPackageName(%q) = %q, which is not a Go identifier", tt.projectName, got)
			}
		})
	}
}

// Every Go file init generates must be valid Go whatever valid project name it is
// given. A hyphenated name used to produce "package acme-portal" in the root package.
func TestGeneratedGoFilesParse(t *testing.T) {
	for _, projectName := range []string{"myapp", "acme-portal", "2fa", "go"} {
		t.Run(projectName, func(t *testing.T) {
			dir := t.TempDir()
			data := newTemplateData(projectName, "git.example.com/team/"+projectName, "", 8080)

			if _, err := generateProject(dir, data); err != nil {
				t.Fatalf("generating project: %v", err)
			}

			parsed := 0
			fset := token.NewFileSet()
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || !strings.HasSuffix(path, ".go") {
					return nil
				}
				if _, err := parser.ParseFile(fset, path, nil, parser.AllErrors); err != nil {
					t.Errorf("generated file does not parse: %v", err)
				}
				parsed++
				return nil
			})
			if err != nil {
				t.Fatalf("walking generated project: %v", err)
			}
			if parsed == 0 {
				t.Fatal("no Go files were generated; the test checked nothing")
			}
		})
	}
}

// The root package and the command that imports it must agree on its name.
func TestRootPackageNameMatchesItsImport(t *testing.T) {
	const projectName = "acme-portal"

	dir := t.TempDir()
	data := newTemplateData(projectName, "git.example.com/team/"+projectName, "", 8080)
	if _, err := generateProject(dir, data); err != nil {
		t.Fatalf("generating project: %v", err)
	}

	fset := token.NewFileSet()

	app, err := parser.ParseFile(fset, filepath.Join(dir, "app.go"), nil, parser.PackageClauseOnly)
	if err != nil {
		t.Fatalf("parsing app.go: %v", err)
	}
	if app.Name.Name != "acmeportal" {
		t.Errorf("root package is %q, want %q", app.Name.Name, "acmeportal")
	}

	servePath := filepath.Join(dir, "cmd", projectName, "cli", "serve.go")
	if _, err := os.Stat(servePath); err != nil {
		t.Fatalf("serve.go was not generated where expected: %v", err)
	}
	serve, err := parser.ParseFile(fset, servePath, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsing serve.go: %v", err)
	}

	var rootImport *ast.ImportSpec
	for _, imp := range serve.Imports {
		if imp.Path.Value == `"`+data.ModulePath+`"` {
			rootImport = imp
		}
	}
	if rootImport == nil {
		t.Fatal("serve.go does not import the root package")
	}
	if rootImport.Name == nil || rootImport.Name.Name != app.Name.Name {
		t.Errorf("serve.go imports the root package as %v, want the explicit name %q", rootImport.Name, app.Name.Name)
	}
}

// Generating into a directory that already holds files never overwrites one: what is
// there is kept and reported, and only what is missing is written.
func TestGenerateProjectKeepsExistingFiles(t *testing.T) {
	dir := t.TempDir()
	mine := map[string]string{
		".gitignore":            "mine\n",
		"go.mod":                "module mine\n",
		"Design.md":             "# why\n",
		"internal/api/app.go":   "package api // mine\n",
		"frontend/package.json": "{}\n",
	}
	for name, content := range mine {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	kept, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080))
	if err != nil {
		t.Fatalf("generating project: %v", err)
	}

	// Design.md is nothing init generates, so it is neither touched nor reported.
	want := []string{".gitignore", "frontend/package.json", "go.mod", "internal/api/app.go"}
	if !slices.Equal(kept, want) {
		t.Errorf("kept = %v, want %v", kept, want)
	}
	for name, content := range mine {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("reading %s back: %v", name, err)
		}
		if string(got) != content {
			t.Errorf("%s was overwritten: %q", name, got)
		}
	}
	for _, generated := range []string{"app.go", "justfile", "cmd/myapp/myapp.go", "internal/database/db.go"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(generated))); err != nil {
			t.Errorf("%s was not generated: %v", generated, err)
		}
	}
}

func TestGenerateProjectIntoEmptyDirectoryKeepsNothing(t *testing.T) {
	kept, err := generateProject(t.TempDir(), newTemplateData("myapp", "git.example.com/team/myapp", "", 8080))
	if err != nil {
		t.Fatalf("generating project: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept = %v in an empty directory, want nothing", kept)
	}
}

// A symlink where a generated file would go is something already there. Writing
// through it would create or change a file outside the project.
func TestGenerateProjectDoesNotWriteThroughSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Symlink(outside, filepath.Join(dir, "justfile")); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}

	kept, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080))
	if err != nil {
		t.Fatalf("generating project: %v", err)
	}
	if !slices.Contains(kept, "justfile") {
		t.Errorf("kept = %v, want it to include the symlinked justfile", kept)
	}
	if _, err := os.Lstat(outside); !os.IsNotExist(err) {
		t.Errorf("the symlink's target was created: %v", err)
	}
}

// The generated justfile runs ./scripts/build_frontend.sh directly, so the script has
// to come out executable. The embedded templates carry no file modes.
func TestGeneratedScriptsAreExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no executable bit on Windows")
	}

	dir := t.TempDir()
	if _, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080)); err != nil {
		t.Fatalf("generating project: %v", err)
	}

	scripts := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if strings.HasSuffix(path, ".sh") {
			scripts++
			if info.Mode().Perm()&0111 == 0 {
				t.Errorf("%s is not executable: %v", rel, info.Mode().Perm())
			}
		} else if info.Mode().Perm()&0111 != 0 {
			t.Errorf("%s is executable and is not a script: %v", rel, info.Mode().Perm())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking generated project: %v", err)
	}
	if scripts == 0 {
		t.Fatal("no scripts were generated; the test checked nothing")
	}
}

// A directory that is already there may be a symlink to somewhere else. Generating
// through it would write outside the project, so init stops instead.
func TestGenerateProjectStaysInsideTheDirectory(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "scripts")); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}

	_, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080))
	if err == nil {
		t.Error("generating through a symlink that leaves the directory succeeded")
	}

	entries, readErr := os.ReadDir(outside)
	if readErr != nil {
		t.Fatal(readErr)
	}
	for _, entry := range entries {
		t.Errorf("%s was written outside the project directory", entry.Name())
	}
}

// A symlink that stays inside the project is the project's own layout, and is followed.
func TestGenerateProjectFollowsSymlinksInsideTheDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "tools"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tools", filepath.Join(dir, "scripts")); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}

	if _, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080)); err != nil {
		t.Fatalf("generating project: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tools", "build_frontend.sh")); err != nil {
		t.Errorf("the script was not written through the symlink inside the project: %v", err)
	}
}

// The generated schema declares the sessions table itself, because the database
// refuses to start on a table it wasn't told about. The declaration has to be the
// store's own, or the store's CREATE TABLE IF NOT EXISTS would hide a difference.
func TestGeneratedSchemaDeclaresTheStoresSessionsTable(t *testing.T) {
	dir := t.TempDir()
	if _, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080)); err != nil {
		t.Fatal(err)
	}

	schema, err := os.ReadFile(filepath.Join(dir, "internal", "database", "sql", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.TrimSpace(sqlitestore.Schema("sessions")); !strings.Contains(string(schema), want) {
		t.Errorf("schema.sql does not contain the store's schema:\n%s", want)
	}
}

// Everything init generates is the project's source, so git must see all of it. An
// entry in .gitignore that named the binary also matched cmd/<name>/, and hid the
// project's entry point and commands from git.
func TestGitIgnoresNothingThatIsGenerated(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	for _, projectName := range []string{"myapp", "acme-portal"} {
		t.Run(projectName, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := generateProject(dir, newTemplateData(projectName, "git.example.com/team/"+projectName, "", 8080)); err != nil {
				t.Fatal(err)
			}

			git := func(args ...string) string {
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
				}
				return string(out)
			}
			git("init", "--quiet")

			if ignored := git("ls-files", "--others", "--ignored", "--exclude-standard"); ignored != "" {
				t.Errorf("git ignores generated files:\n%s", ignored)
			}

			// What the project builds and writes when it runs stays out of git.
			for _, name := range []string{projectName, "config.yml", projectName + ".db", "frontend/node_modules/x/index.js", "frontend/dist/index.html"} {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
					t.Fatal(err)
				}
				if out := git("status", "--porcelain", "--untracked-files=all", "--", name); out != "" {
					t.Errorf("git does not ignore %s:\n%s", name, out)
				}
			}
		})
	}
}

// init refuses a Node the generated frontend's tools don't run on, and warns about
// one they run on but don't support.
func TestNodeSupport(t *testing.T) {
	tests := []struct {
		version string
		wantErr bool
		warns   bool
	}{
		{"v18.19.1\n", true, false},
		{"v20.19.0", true, false},
		{"v22.12.0", true, false}, // one short of what jsdom needs
		{"v22.13.0", false, false},
		{"v22.20.0\n", false, false},
		{"v23.6.0", false, true}, // runs, but vitest and jsdom leave 23 and 25 out
		{"v24.21.0", false, false},
		{"v25.1.0", false, true},
		{"v26.0.0", false, false},
		{"v27.1.0", false, false},
		{"not a version", true, false},
	}
	for _, tt := range tests {
		t.Run(strings.TrimSpace(tt.version), func(t *testing.T) {
			warning, err := nodeSupport(tt.version)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want an error: %v", err, tt.wantErr)
			}
			if (warning != "") != tt.warns {
				t.Errorf("warning = %q, want one: %v", warning, tt.warns)
			}
		})
	}
}
