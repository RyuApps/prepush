// Package git wraps the minimal set of git CLI calls prepush needs.
package git

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// RepoRoot returns the absolute path to the current Git repo's root, or an
// error if cwd is not inside a Git working tree.
func RepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("not inside a Git repository (run `git init` first)")
	}
	return strings.TrimSpace(string(out)), nil
}

// CurrentBranch returns the name of the currently checked-out branch.
// Returns "" (no error) if HEAD is detached.
func CurrentBranch() (string, error) {
	out, err := exec.Command("git", "branch", "--show-current").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// SetHooksPath sets the repo-local git config core.hooksPath.
func SetHooksPath(path string) error {
	return exec.Command("git", "config", "core.hooksPath", path).Run()
}

// UnsetHooksPath removes the repo-local core.hooksPath. Not an error if it
// was never set.
func UnsetHooksPath() error {
	err := exec.Command("git", "config", "--unset", "core.hooksPath").Run()
	if err == nil {
		return nil
	}
	// `git config --unset` returns exit code 5 when the key was not set.
	// Treat that as a no-op success.
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 5 {
		return nil
	}
	return err
}

// GetHooksPath returns the current repo-local core.hooksPath, or "" if unset.
func GetHooksPath() (string, error) {
	out, err := exec.Command("git", "config", "--get", "core.hooksPath").Output()
	if err != nil {
		// Exit code 1 from `git config --get` means the key is not set.
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
