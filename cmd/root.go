package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// version is the current prepush version. Bump on each release.
var version = "0.1.0-dev"

var rootCmd = &cobra.Command{
	Use:           "prepush",
	Short:         "Catches the steps you'd forget before git push.",
	Long:          "A small interactive checklist that fires before git push and refuses to let it through until every item is acknowledged.",
	SilenceUsage:  true,
	SilenceErrors: true,
	// `prepush` with no arguments opens the window in manage mode — same as
	// `prepush check`. Subcommands like install / version still take over.
	RunE: runCheck,
}

// Execute runs the root command. Called from main.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "prepush: "+err.Error())
		os.Exit(1)
	}
}
