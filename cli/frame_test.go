package cli

import (
	"bytes"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func init() {
	// main embeds the module's source for Execute; the tests read it where it lies.
	frame = os.DirFS("..")
}

// generated is a project generated into a directory of the test's own.
func generated(t *testing.T, modulePath string) string {
	t.Helper()

	dir := t.TempDir()
	if _, err := generateProject(dir, newTemplateData("myapp", modulePath, "", 8080)); err != nil {
		t.Fatalf("generating the project: %v", err)
	}
	return dir
}

// goFiles are the Go files under dir, by path relative to it.
func goFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()

	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = content
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A generated project has its own copy of every frame package, tests included, and
// juango's licence with it.
func TestGeneratedProjectCarriesTheFrame(t *testing.T) {
	dir := generated(t, "git.example.com/team/myapp")

	for _, pkg := range framePackages {
		err := fs.WalkDir(frame, pkg, func(src string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if _, err := os.Stat(filepath.Join(dir, "internal", "web", filepath.FromSlash(src))); err != nil {
				t.Errorf("%s was not copied: %v", src, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"doc.go", "LICENSE", "auth/session_test.go", "database/sqliteconfig/config.go"} {
		if _, err := os.Stat(filepath.Join(dir, "internal", "web", filepath.FromSlash(name))); err != nil {
			t.Errorf("internal/web/%s is missing: %v", name, err)
		}
	}
}

// Nothing in a generated project depends on juango: it can change or go away and the
// project still builds.
func TestGeneratedProjectDoesNotDependOnJuango(t *testing.T) {
	dir := generated(t, "git.example.com/team/myapp")

	for name, content := range goFiles(t, dir) {
		if bytes.Contains(content, []byte(`"github.com/juanfont/juango`)) {
			t.Errorf("%s imports juango", name)
		}
	}

	goMod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(goMod, []byte("module git.example.com/team/myapp\n")) {
		t.Errorf("go.mod does not start with the project's module line:\n%.80s", goMod)
	}
	if bytes.Contains(goMod, []byte("github.com/juanfont/juango")) {
		t.Error("go.mod mentions juango")
	}

	// The versions the frame was tested with come along, the session store's among them.
	ours, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(ours), "\n") {
		if strings.Contains(line, "github.com/juanfont/sqlitestore ") || strings.Contains(line, "github.com/gorilla/sessions ") {
			if !bytes.Contains(goMod, []byte(line)) {
				t.Errorf("go.mod lacks juango's requirement %q", strings.TrimSpace(line))
			}
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "go.sum")); err != nil {
		t.Errorf("go.sum was not generated: %v", err)
	}
}

// Generated Go is gofmt's Go, whatever the module is called: a module path changes
// where the project's own imports sort among the others.
func TestGeneratedGoFilesAreFormatted(t *testing.T) {
	for _, modulePath := range []string{"a.example.com/team/myapp", "github.com/acme/myapp", "zz.example.com/team/myapp"} {
		for name, content := range goFiles(t, generated(t, modulePath)) {
			formatted, err := format.Source(content)
			if err != nil {
				t.Errorf("%s: %s: %v", modulePath, name, err)
				continue
			}
			if !bytes.Equal(formatted, content) {
				t.Errorf("%s: %s is not gofmt-formatted", modulePath, name)
			}
		}
	}
}

// With --existing, a frame file that is already there is kept like any other.
func TestCopyFrameKeepsExistingFiles(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "internal", "web", "auth", "session.go")
	if err := os.MkdirAll(filepath.Dir(mine), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("package auth // mine\n"), 0644); err != nil {
		t.Fatal(err)
	}

	kept, err := generateProject(dir, newTemplateData("myapp", "git.example.com/team/myapp", "", 8080))
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0] != "internal/web/auth/session.go" {
		t.Errorf("kept = %v, want only internal/web/auth/session.go", kept)
	}
	if got, _ := os.ReadFile(mine); string(got) != "package auth // mine\n" {
		t.Errorf("the file that was there was overwritten: %q", got)
	}
}

// The generated Dockerfile builds with the Go version the generated go.mod asks for.
// The official images don't download another toolchain, so an older one fails to build.
func TestGeneratedDockerfileUsesGoModsGoVersion(t *testing.T) {
	dir := generated(t, "git.example.com/team/myapp")

	goMod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^go (\S+)$`).FindSubmatch(goMod)
	if version == nil {
		t.Fatal("go.mod has no go directive")
	}

	dockerfile, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "FROM golang:" + string(version[1]) + "-alpine"; !bytes.Contains(dockerfile, []byte(want)) {
		t.Errorf("the Dockerfile does not build from %q", want)
	}
}

// A generated project explains itself: a README for people and an AGENTS.md for
// coding agents, both written for that project.
func TestGeneratedProjectHasItsOwnDocs(t *testing.T) {
	dir := t.TempDir()
	if _, err := generateProject(dir, newTemplateData("acme-portal", "git.example.com/team/acme-portal", "Acme's internal portal", 9000)); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string][]string{
		"README.md": {"# AcmePortal", "Acme's internal portal", "http://localhost:9000/api/oidc/callback", "ACME_PORTAL_OIDC_CLIENT_SECRET", "api.token_prefix"},
		"AGENTS.md": {"**acme-portal**", "git.example.com/team/acme-portal", "internal/web", "v1Routes"},
	} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%s was not generated: %v", name, err)
			continue
		}
		for _, text := range want {
			if !bytes.Contains(content, []byte(text)) {
				t.Errorf("%s does not mention %q", name, text)
			}
		}
		// Nothing of the template is left in what a person reads.
		for _, leftover := range []string{"{{", "}}", "<no value>"} {
			if bytes.Contains(content, []byte(leftover)) {
				t.Errorf("%s still holds %q", name, leftover)
			}
		}
	}
}
