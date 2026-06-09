package cmd

import (
	"fmt"

	"github.com/RyuApps/prepush/internal/config"
	"github.com/RyuApps/prepush/internal/git"
	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate .prepush.yaml syntax and references",
	RunE:  runValidate,
}

func init() {
	rootCmd.AddCommand(validateCmd)
}

func runValidate(cmd *cobra.Command, args []string) error {
	repoRoot, err := git.RepoRoot()
	if err != nil {
		return err
	}

	cfg, err := config.Load(repoRoot)
	if err != nil {
		return err
	}

	if err := cfg.Validate(); err != nil {
		return err
	}

	fmt.Println("ok:", config.DefaultConfigName, "is valid.")
	fmt.Printf("  %d trigger(s), %d checklist(s)\n",
		len(cfg.Hooks.PrePush.Triggers), len(cfg.Checklists))
	return nil
}
