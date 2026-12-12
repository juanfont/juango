package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// juangoModule is this module's path, which a generated project must not depend on.
const juangoModule = "github.com/juanfont/juango"

// frameDir is where a generated project keeps its copy of the frame.
const frameDir = "internal/web"

// framePackages are the packages a generated project gets its own copy of.
var framePackages = []string{"admin", "apitoken", "auth", "clientip", "database", "frontend", "middleware", "tasks", "types"}

// frame is the module's own source: framePackages, go.mod, go.sum and LICENSE. Execute
// sets it from what main embeds, because only the module's root can embed them.
var frame fs.FS

// copyFrame writes the frame under internal/web as packages of the project's own, with
// juango's licence next to them. Like the templates, it overwrites nothing.
func copyFrame(root *os.Root, modulePath string, kept *[]string) error {
	if frame == nil {
		return errors.New("the frame's source is not set")
	}

	write := func(src, dst string, content []byte) error {
		written, err := writeNew(root, filepath.FromSlash(dst), 0644, content)
		if err != nil {
			return fmt.Errorf("copying %s: %w", src, err)
		}
		if !written {
			*kept = append(*kept, dst)
		}
		return nil
	}

	for _, pkg := range framePackages {
		err := fs.WalkDir(frame, pkg, func(src string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			dst := path.Join(frameDir, src)
			if d.IsDir() {
				if err := root.MkdirAll(filepath.FromSlash(dst), 0755); err != nil {
					return fmt.Errorf("creating %s: %w", dst, err)
				}
				return nil
			}
			content, err := fs.ReadFile(frame, src)
			if err != nil {
				return err
			}
			if strings.HasSuffix(src, ".go") {
				content = ownImports(content, modulePath)
			}
			return write(src, dst, content)
		})
		if err != nil {
			return err
		}
	}

	license, err := fs.ReadFile(frame, "LICENSE")
	if err != nil {
		return err
	}
	return write("LICENSE", path.Join(frameDir, "LICENSE"), license)
}

// ownImports turns a Go file's imports of juango's packages into imports of the
// project's copies.
func ownImports(src []byte, modulePath string) []byte {
	return bytes.ReplaceAll(src, []byte(`"`+juangoModule+`/`), []byte(`"`+modulePath+`/`+frameDir+`/`))
}

// writeGoMod gives the project its go.mod and go.sum.
func writeGoMod(root *os.Root, modulePath string, kept *[]string) error {
	goMod, err := projectGoMod(modulePath)
	if err != nil {
		return err
	}
	goSum, err := fs.ReadFile(frame, "go.sum")
	if err != nil {
		return err
	}
	for name, content := range map[string][]byte{"go.mod": goMod, "go.sum": goSum} {
		written, err := writeNew(root, name, 0644, content)
		if err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
		if !written {
			*kept = append(*kept, name)
		}
	}
	return nil
}

var moduleLine = regexp.MustCompile(`(?m)^module\s+\S+$`)

// projectGoMod is juango's go.mod under the project's module path. The project starts
// from the versions its copy of the frame was tested with, and go mod tidy drops the
// requirements only the CLI has.
func projectGoMod(modulePath string) ([]byte, error) {
	goMod, err := fs.ReadFile(frame, "go.mod")
	if err != nil {
		return nil, err
	}
	loc := moduleLine.FindIndex(goMod)
	if loc == nil {
		return nil, errors.New("juango's go.mod has no module line")
	}
	return slices.Concat(goMod[:loc[0]], []byte("module "+modulePath), goMod[loc[1]:]), nil
}
