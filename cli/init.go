package cli

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

//go:embed all:templates
var templates embed.FS

var initFlags struct {
	module      string
	description string
	port        int
	existing    bool
}

var initCmd = &cobra.Command{
	Use:   "init <project-name>",
	Short: "Create a new juango project",
	Long: `Creates a new full-stack web application with:
  - Go backend, with its own copy of juango's packages in internal/web
  - Vite/React frontend
  - SQLite database with WAL mode
  - OIDC authentication ready
  - Admin mode and impersonation support

Example:
  juango init myapp -m github.com/myorg/myapp
  juango init myapp -m gitlab.com/myuser/myapp

To scaffold into a directory that is already there, a repository you have
just cloned for one, run init from its parent with --existing. No file that
is already there is overwritten; the ones kept are listed.
  juango init myapp -m github.com/myorg/myapp --existing`,
	Args: cobra.ExactArgs(1),
	RunE: runInit,
}

func init() {
	initCmd.Flags().StringVarP(&initFlags.module, "module", "m", "", "Go module path (required, e.g. github.com/user/project)")
	initCmd.MarkFlagRequired("module")
	initCmd.Flags().StringVarP(&initFlags.description, "description", "d", "", "Project description")
	initCmd.Flags().IntVarP(&initFlags.port, "port", "p", 8080, "Default port")
	initCmd.Flags().BoolVar(&initFlags.existing, "existing", false, "Generate into <project-name>/ even if it exists, keeping every file already there")
}

// TemplateData holds all the data passed to templates
type TemplateData struct {
	ProjectName      string
	ModulePath       string
	Description      string
	Port             int
	ProjectNameTitle string // Title case version
	ProjectNameLower string // Lowercase version
	ProjectNameUpper string // Uppercase version
	PackageName      string // Go package name of the project's root package
	JuangoVersion    string // CLI version, named where the frame's copy says what it came from
}

// newTemplateData builds the data every template is rendered with.
func newTemplateData(projectName, modulePath, description string, port int) TemplateData {
	data := TemplateData{
		ProjectName:      projectName,
		ModulePath:       modulePath,
		Description:      description,
		Port:             port,
		ProjectNameTitle: toTitleCase(projectName),
		ProjectNameLower: strings.ToLower(projectName),
		ProjectNameUpper: strings.ToUpper(strings.ReplaceAll(projectName, "-", "_")),
		PackageName:      goPackageName(projectName),
		JuangoVersion:    Version,
	}

	if data.Description == "" {
		data.Description = fmt.Sprintf("%s - A juango application", data.ProjectNameTitle)
	}

	return data
}

func runInit(cmd *cobra.Command, args []string) error {
	projectName := args[0]

	// Check prerequisites
	if _, err := exec.LookPath("npm"); err != nil {
		return fmt.Errorf("npm not found in PATH. Please install Node.js and npm first")
	}

	// Check the Node version against what the frontend's tools need
	nodeVersionOutput, err := exec.Command("node", "--version").Output()
	if err != nil {
		return fmt.Errorf("node not found in PATH. Please install Node.js %s first", nodeWanted)
	}
	nodeWarning, err := nodeSupport(string(nodeVersionOutput))
	if err != nil {
		return err
	}
	if nodeWarning != "" {
		fmt.Printf("Warning: %s\n\n", nodeWarning)
	}

	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("go not found in PATH. Please install Go first")
	}

	// Validate project name
	if !isValidProjectName(projectName) {
		return fmt.Errorf("invalid project name: %s (must be lowercase alphanumeric with hyphens)", projectName)
	}

	// Module path is required (enforced by cobra)
	modulePath := initFlags.module

	// Create template data
	data := newTemplateData(projectName, modulePath, initFlags.description, initFlags.port)

	// Check if directory exists
	info, err := os.Stat(projectName)
	exists := err == nil
	switch {
	case err != nil && !os.IsNotExist(err):
		return fmt.Errorf("checking %s: %w", projectName, err)
	case exists && !info.IsDir():
		return fmt.Errorf("%s already exists and is not a directory", projectName)
	case exists && !initFlags.existing:
		return fmt.Errorf("directory %s already exists; pass --existing to generate into it, keeping the files already there", projectName)
	}

	// A failed init removes what it made. A directory that was already there is not
	// init's to remove, whatever went wrong inside it.
	cleanup := func() {
		if !exists {
			os.RemoveAll(projectName)
		}
	}

	if exists {
		fmt.Printf("Generating juango project into existing directory: %s\n", projectName)
	} else {
		fmt.Printf("Creating new juango project: %s\n", projectName)
	}
	fmt.Printf("  Module path: %s\n", modulePath)
	fmt.Printf("  Port: %d\n\n", initFlags.port)

	// Create project directory
	if err := os.MkdirAll(projectName, 0755); err != nil {
		return fmt.Errorf("creating project directory: %w", err)
	}

	// Generate files from templates
	kept, err := generateProject(projectName, data)
	if err != nil {
		cleanup()
		return fmt.Errorf("generating project: %w", err)
	}
	if len(kept) > 0 {
		fmt.Printf("Kept %d file(s) that were already there, not overwritten:\n", len(kept))
		for _, name := range kept {
			fmt.Printf("  %s\n", name)
		}
		fmt.Println()
	}

	// Run npm install
	fmt.Println("Installing frontend dependencies...")
	npmCmd := exec.Command("npm", "install")
	npmCmd.Dir = filepath.Join(projectName, "frontend")
	npmCmd.Stdout = os.Stdout
	npmCmd.Stderr = os.Stderr
	if err := npmCmd.Run(); err != nil {
		cleanup()
		if exists {
			return fmt.Errorf("npm install failed: %w (the files generated in %s were left in place)", err, projectName)
		}
		return fmt.Errorf("npm install failed: %w", err)
	}

	// Run go mod tidy
	fmt.Println("\nTidying Go modules...")
	goCmd := exec.Command("go", "mod", "tidy")
	goCmd.Dir = projectName
	goCmd.Stdout = os.Stdout
	goCmd.Stderr = os.Stderr
	if err := goCmd.Run(); err != nil {
		fmt.Printf("Warning: go mod tidy failed: %v\n", err)
		fmt.Println("You can run 'go mod tidy' manually")
	}

	// Print success message
	fmt.Printf("\n✓ Project created successfully!\n\n")
	fmt.Printf("Next steps:\n")
	fmt.Printf("  cd %s\n", projectName)
	fmt.Printf("  cp config.example.yml config.yml\n")
	fmt.Printf("  # Edit config.yml with your OIDC settings\n")
	fmt.Printf("  juango dev\n\n")
	fmt.Printf("Your app will be available at http://localhost:%d\n\n", initFlags.port)
	fmt.Printf("Signing in makes nobody an admin. After your first sign-in:\n")
	fmt.Printf("  go run ./cmd/%s make-admin -c config.yml <email>\n", projectName)

	return nil
}

// generateProject writes the project's files under projectDir. It never overwrites:
// where something is already there the file is left alone, and those paths are
// returned, relative to projectDir, slash-separated and sorted.
//
// Every write goes through an os.Root on projectDir, which refuses a path that leaves
// it. A directory that is already there may be a symlink to somewhere else, and
// following it would put files outside the project.
func generateProject(projectDir string, data TemplateData) ([]string, error) {
	// Walk through embedded templates
	entries, err := templates.ReadDir("templates")
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	var kept []string
	if err := walkTemplates(root, "templates", "", data, entries, &kept); err != nil {
		return nil, err
	}
	if err := copyFrame(root, data.ModulePath, &kept); err != nil {
		return nil, err
	}
	if err := writeGoMod(root, data.ModulePath, &kept); err != nil {
		return nil, err
	}
	slices.Sort(kept)

	return kept, nil
}

// walkTemplates writes the templates in srcDir to dstDir, a path relative to root.
func walkTemplates(root *os.Root, srcDir, dstDir string, data TemplateData, entries []os.DirEntry, kept *[]string) error {
	for _, entry := range entries {
		srcPath := filepath.Join(srcDir, entry.Name())

		// Process filename templates
		dstName := processFilename(entry.Name(), data)
		dstPath := filepath.Join(dstDir, dstName)

		if entry.IsDir() {
			// Create directory
			if err := root.MkdirAll(dstPath, 0755); err != nil {
				return fmt.Errorf("creating %s: %w", dstPath, err)
			}

			// Recurse into directory
			subEntries, err := templates.ReadDir(srcPath)
			if err != nil {
				return err
			}
			if err := walkTemplates(root, srcPath, dstPath, data, subEntries, kept); err != nil {
				return err
			}
		} else {
			// Process file
			written, err := processTemplate(root, srcPath, dstPath, data)
			if err != nil {
				return fmt.Errorf("processing %s: %w", srcPath, err)
			}
			if !written {
				*kept = append(*kept, filepath.ToSlash(dstPath))
			}
		}
	}
	return nil
}

func processFilename(name string, data TemplateData) string {
	// Remove .tmpl extension
	name = strings.TrimSuffix(name, ".tmpl")

	// Replace placeholders
	name = strings.ReplaceAll(name, "{{ProjectName}}", data.ProjectName)
	name = strings.ReplaceAll(name, "{{projectname}}", data.ProjectNameLower)

	return name
}

// processTemplate writes one file to dstPath, relative to root, and reports whether
// it did. It does not when something is already there.
func processTemplate(root *os.Root, srcPath, dstPath string, data TemplateData) (bool, error) {
	content, err := templates.ReadFile(srcPath)
	if err != nil {
		return false, err
	}

	// A .tmpl file is executed; anything else is copied as-is. Parse before creating
	// the file, so a template that does not parse leaves nothing behind.
	var tmpl *template.Template
	if strings.HasSuffix(srcPath, ".tmpl") {
		tmpl, err = template.New(filepath.Base(srcPath)).Parse(string(content))
		if err != nil {
			return false, fmt.Errorf("parsing template: %w", err)
		}
		dstPath = strings.TrimSuffix(dstPath, ".tmpl")
	}

	if tmpl != nil {
		var rendered bytes.Buffer
		if err := tmpl.Execute(&rendered, data); err != nil {
			return false, err
		}
		content = rendered.Bytes()
	}

	// The embedded templates carry no file modes, and the justfile runs its scripts
	// directly.
	mode := os.FileMode(0644)
	if strings.HasSuffix(dstPath, ".sh") {
		mode = 0755
	}

	return writeNew(root, dstPath, mode, content)
}

// writeNew writes content to dstPath, relative to root, and reports whether it did. It
// does not when something is already there.
func writeNew(root *os.Root, dstPath string, mode os.FileMode, content []byte) (bool, error) {
	// O_EXCL creates the file or fails: it never truncates a file that is there, and
	// never follows a symlink that is there to write somewhere else.
	f, err := root.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err == nil, err
}

func isValidProjectName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}
	return name[0] != '-' && name[len(name)-1] != '-'
}

// goPackageName derives the Go package name of the generated project's root package
// from the project name. A project name may hold hyphens and start with a digit, and
// may spell a Go keyword or "main"; none of those can name an importable package, so
// hyphens are dropped and the rest get an "app" prefix.
func goPackageName(projectName string) string {
	name := strings.ReplaceAll(strings.ToLower(projectName), "-", "")
	if name == "" {
		return "app"
	}
	if (name[0] >= '0' && name[0] <= '9') || token.IsKeyword(name) || name == "main" {
		name = "app" + name
	}
	return name
}

func toTitleCase(s string) string {
	words := strings.Split(s, "-")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}
	return strings.Join(words, "")
}

// nodeWanted is the Node the generated frontend's tools support, in words. It comes
// from the engines of what frontend/package.json pins: vite 8 needs 20.19 or 22.12,
// jsdom 29 needs 22.13 on the 22 line, and vitest 5 supports only 22, 24 and 26 on.
// Look at it again when those pins move.
const nodeWanted = "22.13 or newer (22, 24 or 26 and later)"

// nodeSupport says whether the generated frontend's tools run on a Node version, as
// `node --version` prints it. It is an error when they don't. It is a warning when
// they run but say they don't support the version: 23 and 25, which vitest and jsdom
// leave out.
func nodeSupport(version string) (warning string, err error) {
	version = strings.TrimSpace(version)
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("can't read the Node.js version from %q", version)
	}
	major, errMajor := strconv.Atoi(parts[0])
	minor, errMinor := strconv.Atoi(parts[1])
	if errMajor != nil || errMinor != nil {
		return "", fmt.Errorf("can't read the Node.js version from %q", version)
	}

	if major < 22 || (major == 22 && minor < 13) {
		return "", fmt.Errorf("Node.js %s required, found %s", nodeWanted, version)
	}
	if major == 23 || major == 25 {
		return fmt.Sprintf("Node.js %s is not a release the frontend's tools support: npm will warn, and they may not work. Use Node.js %s.", version, nodeWanted), nil
	}
	return "", nil
}
