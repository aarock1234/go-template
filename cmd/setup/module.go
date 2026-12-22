package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// templateModule is the module path of the template repository. Scaffolding
	// with gonew rewrites go.mod and import paths but leaves string literals
	// alone, so this still names the template in a scaffolded project. That is
	// what lets setup find the places that must name the project instead.
	templateModule = "github.com/aarock1234/go-template"

	// templateAppName is the default cmd/ directory and binary name in the template.
	templateAppName = "template"

	// fileGoMod declares the project's module path on its module line.
	fileGoMod = "go.mod"
)

var (
	// moduleFiles lists the files outside Go sources that name the module path.
	// Scaffolding leaves them pointing at the template, so setup points them at
	// the project. Add a file here when it hardcodes the module path.
	moduleFiles = []string{fileGolangci}

	appNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	majorVersion   = regexp.MustCompile(`^v[0-9]+$`)
)

// validateAppName reports whether name is safe to use as a cmd/ subdirectory
// and binary name.
func validateAppName(name string) error {
	if !appNamePattern.MatchString(name) || name == "setup" {
		return fmt.Errorf("invalid app name %q: use letters, digits, dots, hyphens, or underscores (not \"setup\")", name)
	}

	return nil
}

// defaultAppName derives a cmd/ directory and binary name from a Go module
// path, stripping a trailing major-version suffix such as "/v2". It returns
// templateAppName when module is still the template or yields an unsafe name.
func defaultAppName(module string) string {
	if module == templateModule {
		return templateAppName
	}

	base := path.Base(module)
	if majorVersion.MatchString(base) {
		base = path.Base(path.Dir(module))
	}

	if err := validateAppName(base); err != nil {
		return templateAppName
	}

	return base
}

// adoptProjectIdentity points tool configuration at the project's module path
// and renames the cmd/template directory and binary references when an
// explicit name is supplied or the module differs from the template.
func adoptProjectIdentity(requestedName string) error {
	module, err := readModulePath()
	if err != nil {
		return err
	}

	var errs []error

	if module != templateModule {
		if err := replaceInFiles(moduleFiles, false, []replacement{
			{
				from: templateModule,
				to:   module,
			},
		}); err != nil {
			errs = append(errs, err)
		}
	}

	appName := requestedName
	if appName == "" {
		appName = defaultAppName(module)
	}

	if appName != templateAppName {
		if err := adoptAppName(appName); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// adoptAppName renames cmd/template to cmd/<name> and rewrites entrypoint and
// binary references across the project's files.
func adoptAppName(name string) error {
	oldDir := filepath.Join("cmd", templateAppName)
	newDir := filepath.Join("cmd", name)

	if err := os.Rename(oldDir, newDir); err != nil {
		return fmt.Errorf("rename %s to %s: %w", oldDir, newDir, err)
	}

	mainFile := filepath.Join(newDir, "main.go")

	return errors.Join(
		replaceInFiles([]string{mainFile}, false, []replacement{
			{
				from: "the " + templateAppName + " application.",
				to:   "the " + name + " application.",
			},
		}),
		replaceInFiles([]string{fileMakefile}, false, []replacement{
			{
				from: "./cmd/" + templateAppName,
				to:   "./cmd/" + name,
			},
			{
				from: "bin/" + templateAppName,
				to:   "bin/" + name,
			},
		}),
		replaceInFiles([]string{fileDockerfile}, true, []replacement{
			{
				from: "./cmd/" + templateAppName,
				to:   "./cmd/" + name,
			},
			{
				from: "/tmp/" + templateAppName,
				to:   "/tmp/" + name,
			},
			{
				from: "/bin/" + templateAppName,
				to:   "/bin/" + name,
			},
		}),
		replaceInFiles([]string{fileReadme}, false, []replacement{
			{
				from: "# go-template",
				to:   "# " + name,
			},
			{
				from: "cmd/" + templateAppName + "/",
				to:   "cmd/" + name + "/",
			},
			{
				from: "bin/" + templateAppName,
				to:   "bin/" + name,
			},
		}),
	)
}

type replacement struct {
	from string
	to   string
}

// readModulePath returns the module path declared by go.mod in the working
// directory, taken from the first line that starts with "module ". It returns
// an error if the file cannot be read or has no such line.
func readModulePath() (string, error) {
	data, err := os.ReadFile(fileGoMod)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", fileGoMod, err)
	}

	for line := range strings.Lines(string(data)) {
		if module, found := strings.CutPrefix(line, "module "); found {
			return strings.TrimSpace(module), nil
		}
	}

	return "", fmt.Errorf("read %s: no module line", fileGoMod)
}

// replaceInFiles applies replacements to each file in paths. When optional is
// true, missing files are skipped. Individual failures are joined.
func replaceInFiles(paths []string, optional bool, replacements []replacement) error {
	var errs []error

	for _, filePath := range paths {
		data, err := os.ReadFile(filePath)
		if err != nil {
			if optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}

			errs = append(errs, fmt.Errorf("read %s: %w", filePath, err))

			continue
		}

		for _, r := range replacements {
			data = bytes.ReplaceAll(data, []byte(r.from), []byte(r.to))
		}

		if err := os.WriteFile(filePath, data, 0o644); err != nil {
			errs = append(errs, fmt.Errorf("write %s: %w", filePath, err))
		}
	}

	return errors.Join(errs...)
}
