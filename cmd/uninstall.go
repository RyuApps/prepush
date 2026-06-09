package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/RyuApps/prepush/internal/git"
	"github.com/spf13/cobra"
)

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove the pre-push hook from the current repo",
	Long: `Reverses prepush install:

  - unsets git config core.hooksPath
  - removes .prepush/hooks/ (entire .prepush/ if empty after)

.prepush.yaml is preserved on purpose — that's your data.`,
	RunE: runUninstall,
}

func init() {
	rootCmd.AddCommand(uninstallCmd)
}

func runUninstall(cmd *cobra.Command, args []string) error {
	repoRoot, err := git.RepoRoot()
	if err != nil {
		return err
	}

	if err := git.UnsetHooksPath(); err != nil {
		return fmt.Errorf("unset core.hooksPath: %w", err)
	}

	hooksDir := filepath.Join(repoRoot, ".prepush", "hooks")
	if err := os.RemoveAll(hooksDir); err != nil {
		return fmt.Errorf("remove %s: %w", hooksDir, err)
	}

	// Try to remove the .prepush/ parent dir, but only if empty. Leaves any
	// session.json / bypass.log alone.
	parent := filepath.Join(repoRoot, ".prepush")
	if entries, err := os.ReadDir(parent); err == nil && len(entries) == 0 {
		_ = os.Remove(parent)
	}

	fmt.Println("uninstalled. .prepush.yaml preserved.")
	return nil
}
