package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

			if err := generateProject(dir, data); err != nil {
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
	if err := generateProject(dir, data); err != nil {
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
