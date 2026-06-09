package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/RyuApps/prepush/internal/config"
	"github.com/RyuApps/prepush/internal/git"
	"github.com/spf13/cobra"
)

var (
	addAsk string
	addURL string
)

var addCmd = &cobra.Command{
	Use:   "add [ask] [help-url]",
	Short: "Add a checklist item for the current branch",
	Long: `Append a checklist item to the .prepush.yaml of the current repo,
targeted at the branch you're currently on.

The item ID is auto-generated. The target branch is always the current
branch — same constraint as the GUI add flow, because .prepush.yaml is a
working-tree file and edits only take effect on the branch they're made
on.

Forms:

  prepush add "Tested locally?"
  prepush add "Tested locally?" "https://docs.example.com/test"
  prepush add --ask "Tested locally?"
  prepush add --ask "Tested locally?" --url "https://docs.example.com/test"`,
	Args: cobra.MaximumNArgs(2),
	RunE: runAdd,
}

func init() {
	addCmd.Flags().StringVar(&addAsk, "ask", "", "The question shown to the user (alternative to positional)")
	addCmd.Flags().StringVar(&addURL, "url", "", "Optional help URL (alternative to positional)")
	rootCmd.AddCommand(addCmd)
}

func runAdd(cmd *cobra.Command, args []string) error {
	ask := addAsk
	help := addURL
	if ask == "" && len(args) > 0 {
		ask = args[0]
	}
	if help == "" && len(args) > 1 {
		help = args[1]
	}
	if ask == "" {
		return fmt.Errorf("ask is required (pass as positional arg or --ask)")
	}

	repoRoot, err := git.RepoRoot()
	if err != nil {
		return err
	}

	branch, err := git.CurrentBranch()
	if err != nil {
		return fmt.Errorf("read current branch: %w", err)
	}
	if branch == "" {
		return fmt.Errorf("HEAD is detached — checkout a branch first")
	}

	if _, err := os.Stat(repoRoot + "/" + config.DefaultConfigName); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("prepush not initialized in this repo — run `prepush install` first")
	}

	checklistID, err := config.AddItemForBranch(repoRoot, branch, ask, help)
	if err != nil {
		return err
	}

	fmt.Printf("added item to branch %q (checklist %q)\n", branch, checklistID)
	return nil
}
