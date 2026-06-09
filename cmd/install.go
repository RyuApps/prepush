package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/RyuApps/prepush/internal/config"
	"github.com/RyuApps/prepush/internal/git"
	"github.com/RyuApps/prepush/internal/hook"
	"github.com/spf13/cobra"
)

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install the pre-push hook in the current repo",
	Long: `Installs prepush into the current Git repo:

  - creates .prepush/hooks/pre-push that delegates to this binary
  - creates an empty .prepush.yaml at the repo root (if missing)
  - sets git config core.hooksPath to .prepush/hooks

Nothing inside .git/hooks/ is touched.`,
	RunE: runInstall,
}

func init() {
	rootCmd.AddCommand(installCmd)
}

func runInstall(cmd *cobra.Command, args []string) error {
	repoRoot, err := git.RepoRoot()
	if err != nil {
		return err
	}

	// Detect existing core.hooksPath to warn about coexistence with husky etc.
	existing, err := git.GetHooksPath()
	if err != nil {
		return fmt.Errorf("read core.hooksPath: %w", err)
	}
	if existing != "" && existing != ".prepush/hooks" {
		fmt.Fprintf(os.Stderr, "warning: core.hooksPath is currently set to %q (likely another hook manager).\n", existing)
		fmt.Fprintln(os.Stderr, "         prepush will overwrite this. Run `prepush uninstall` later to revert.")
	}

	// Find the path to this binary so the hook script can call back into it
	// reliably, regardless of the user's PATH.
	binPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate prepush binary: %w", err)
	}
	binPath, err = filepath.EvalSymlinks(binPath)
	if err != nil {
		// Fall back to the un-resolved path. The hook will still work.
		binPath, _ = os.Executable()
	}

	hooksDir := filepath.Join(repoRoot, ".prepush", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", hooksDir, err)
	}

	hookPath := filepath.Join(hooksDir, "pre-push")
	script := hook.PrePushScript(binPath)
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		return fmt.Errorf("write hook %s: %w", hookPath, err)
	}

	configPath := filepath.Join(repoRoot, config.DefaultConfigName)
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := os.WriteFile(configPath, []byte(hook.DefaultConfigYAML), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", configPath, err)
		}
		fmt.Println("created", config.DefaultConfigName)
	} else if err != nil {
		return fmt.Errorf("stat %s: %w", configPath, err)
	} else {
		fmt.Println(config.DefaultConfigName, "already exists, leaving as-is")
	}

	if err := git.SetHooksPath(".prepush/hooks"); err != nil {
		return fmt.Errorf("set core.hooksPath: %w", err)
	}

	fmt.Println("installed pre-push hook at", relPath(repoRoot, hookPath))
	fmt.Println("set core.hooksPath = .prepush/hooks")
	fmt.Println()
	fmt.Println("Next: add items with `prepush add \"<question>\"`, or run `prepush` to open the management UI.")
	return nil
}

// relPath returns p relative to base, falling back to p if rel fails.
func relPath(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}
