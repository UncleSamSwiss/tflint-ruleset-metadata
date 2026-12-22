package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/terraform-linters/tflint-plugin-sdk/logger"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// ModuleDirPlaceholder is the name of the {{ module_dir }} Placeholder.
const ModuleDirPlaceholder = "module_dir"

// ModuleLocator returns the absolute directory of the module being linted, given the
// file name of a resource's DefRange. Tests inject one, because TestRunner uses
// in-memory files.
type ModuleLocator func(runner tflint.Runner, filename string) (string, error)

// DefaultModuleLocator joins the file name, which is relative to tflint's start
// directory, with GetOriginalwd(). This is the route the SDK documents; it gives the
// same directory for a plain run, --chdir, --recursive and --chdir --recursive (#1).
// The plugin's own working directory, which tflint sets to the module directory,
// serves as a cross-check.
func DefaultModuleLocator(runner tflint.Runner, filename string) (string, error) {
	path := filename
	if !filepath.IsAbs(path) {
		wd, err := runner.GetOriginalwd()
		if err != nil {
			return "", err
		}
		path = filepath.Join(wd, path)
	}
	dir := filepath.Dir(path)
	if cwd, err := os.Getwd(); err == nil && cwd != dir {
		logger.Warn(fmt.Sprintf("module directory %s differs from the plugin's working directory %s", dir, cwd))
	}
	return dir, nil
}

// FindRepoRoot returns the nearest ancestor of dir (or dir itself) that contains
// .git, either as a directory or as a file (worktrees, submodules).
func FindRepoRoot(dir string) (string, bool) {
	dir = filepath.Clean(dir)
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// RelativeModuleDir returns the Module Directory of moduleDir: its path relative to
// baseDir, with forward slashes, and "." for baseDir itself. inside is false for an
// Outside Module; a "../…" value is never returned.
func RelativeModuleDir(baseDir, moduleDir string) (dir string, inside bool) {
	rel, err := filepath.Rel(baseDir, moduleDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// resolveBaseDir returns the absolute Base Directory for a module: baseDir itself if
// absolute, otherwise baseDir relative to the module's Repo Root.
func resolveBaseDir(baseDir, moduleDir string) (string, error) {
	if filepath.IsAbs(baseDir) {
		return filepath.Clean(baseDir), nil
	}
	root, ok := FindRepoRoot(moduleDir)
	if !ok {
		return "", fmt.Errorf("{{ %s }}: no .git found in %s or any parent directory; set an absolute base_dir", ModuleDirPlaceholder, moduleDir)
	}
	return filepath.Join(root, filepath.FromSlash(baseDir)), nil
}

// moduleLocation is where a module lies relative to the Base Directory.
type moduleLocation struct {
	baseDir string // absolute
	dir     string // Module Directory, if inside
	inside  bool
}

func locateModule(baseDir, moduleDir string) (moduleLocation, error) {
	base, err := resolveBaseDir(baseDir, moduleDir)
	if err != nil {
		return moduleLocation{}, err
	}
	dir, inside := RelativeModuleDir(base, moduleDir)
	return moduleLocation{baseDir: base, dir: dir, inside: inside}, nil
}
