package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/RyuApps/prepush/internal/config"
	"github.com/RyuApps/prepush/internal/git"
	"github.com/RyuApps/prepush/internal/gui"
	"github.com/spf13/cobra"
)

// Exit codes returned by `prepush check`. exitChecklist (1) means items
// are pending or the user cancelled; exitConfigErr (2) means a precondition
// failed (no repo, no yaml, parse error). 0 means push is allowed.
const (
	exitChecklist = 1
	exitConfigErr = 2
)

var (
	checkBranch   string
	checkRemote   string
	checkJSON     bool
	checkFromHook bool
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Open the prepush window for the current branch",
	Long: `Without arguments, opens the prepush window in manage mode — you see
every checklist in the project and can add or remove items inline.

When invoked from the pre-push hook (via --hook), runs in push mode: only
the checklist for the branch being pushed is shown, with Confirm / Cancel
buttons that gate the push.

--json prints the matching checklist as JSON without showing any UI;
intended for scripts and CI integrations.`,
	RunE: runCheck,
}

func init() {
	checkCmd.Flags().StringVar(&checkBranch, "branch", "", "Target branch (default: current branch)")
	checkCmd.Flags().StringVar(&checkRemote, "remote", "", "Target remote name (e.g. origin); used only for display")
	checkCmd.Flags().BoolVar(&checkJSON, "json", false, "Non-interactive: print checklist as JSON")
	checkCmd.Flags().BoolVar(&checkFromHook, "hook", false, "Invoked from the pre-push hook — runs in push mode")
	_ = checkCmd.Flags().MarkHidden("branch")
	_ = checkCmd.Flags().MarkHidden("remote")
	_ = checkCmd.Flags().MarkHidden("hook")
	rootCmd.AddCommand(checkCmd)
}

// jsonOutput is the payload printed by `prepush check --json`.
type jsonOutput struct {
	Version   int        `json:"version"`
	Branch    string     `json:"branch"`
	Checklist string     `json:"checklist,omitempty"`
	Status    string     `json:"status"`
	Items     []jsonItem `json:"items"`
}

type jsonItem struct {
	ID     string `json:"id"`
	Ask    string `json:"ask"`
	Help   string `json:"help,omitempty"`
	Status string `json:"status"`
}

func runCheck(cmd *cobra.Command, args []string) error {
	repoRoot, err := git.RepoRoot()
	if err != nil {
		// Friendly: surface to the UI when we can; CLI when JSON / fast-path.
		return showFatal(repoRoot, "Not a Git repository", "Run `git init` first, then `prepush install`.")
	}

	branch := checkBranch
	if branch == "" {
		b, _ := git.CurrentBranch()
		branch = b
	}

	cfg, cfgErr := config.Load(repoRoot)
	if cfgErr != nil && errors.Is(cfgErr, fs.ErrNotExist) {
		// File existence is the "prepush is enabled here" signal — missing
		// file means the user never ran `prepush install` for this repo.
		// Surface that as an actionable error rather than silently passing.
		return showFatal(repoRoot, "prepush not initialized in this repo", "Run `prepush install` first.")
	}
	if cfgErr == nil {
		if vErr := cfg.Validate(); vErr != nil {
			cfgErr = vErr
		}
	}

	// JSON path is fast and non-UI. Resolve checklist and emit, then exit.
	if checkJSON {
		if cfgErr != nil {
			fmt.Fprintln(os.Stderr, cfgErr)
			os.Exit(exitConfigErr)
		}
		return outputJSON(branch, cfg)
	}

	// Push mode (called from hook). One checklist or no-op.
	if checkFromHook {
		if cfgErr != nil {
			return showFatal(repoRoot, "Configuration error", cfgErr.Error())
		}
		listName := cfg.MatchChecklist(branch)
		if listName == "" {
			// No trigger for this branch — let the push through silently.
			return nil
		}
		return runPushMode(repoRoot, branch, listName, cfg)
	}

	// Manage mode (manual prepush / prepush check). Show the current
	// branch's checklist scoped via gui.collectChecklistsForBranch.
	if cfgErr != nil {
		return showFatal(repoRoot, "Configuration error", cfgErr.Error())
	}
	return runManageMode(repoRoot, cfg)
}

// runPushMode shows the single checklist matched by the branch and gates
// the push on the user's response.
func runPushMode(repoRoot, branch, listName string, cfg *config.Config) error {
	target := branch
	if checkRemote != "" {
		target = checkRemote + "/" + branch
	}
	res, err := gui.RunPush(gui.PushInput{
		RepoRoot:     repoRoot,
		Target:       target,
		ChecklistID:  listName,
		Config:       cfg,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "prepush:", err)
		os.Exit(exitConfigErr)
	}
	if !res.Confirmed {
		fmt.Fprintln(os.Stderr, "prepush: cancelled. push aborted.")
		os.Exit(exitChecklist)
	}

	picked := make(map[string]bool, len(res.Picked))
	for _, id := range res.Picked {
		picked[id] = true
	}
	cl := cfg.Checklists[listName]
	if missing := unconfirmed(cl, picked); len(missing) > 0 {
		failOnMissing(missing)
	}

	fmt.Println("push allowed.")
	return nil
}

// runManageMode shows every checklist in the project so the user can
// review them and add or remove items.
func runManageMode(repoRoot string, cfg *config.Config) error {
	if err := gui.RunManage(gui.ManageInput{
		RepoRoot: repoRoot,
		Config:   cfg,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "prepush:", err)
		os.Exit(exitConfigErr)
	}
	return nil
}

// showFatal opens the GUI with a fatal-error screen so users invoked from
// a GUI Git client see something useful instead of a hidden stderr line.
func showFatal(repoRoot, title, body string) error {
	gui.RunFatal(gui.FatalInput{
		RepoRoot: repoRoot,
		Title:    title,
		Body:     body,
	})
	os.Exit(exitConfigErr)
	return nil
}

// unconfirmed returns the IDs of items the user did not tick.
func unconfirmed(cl config.Checklist, picked map[string]bool) []string {
	var missing []string
	for _, item := range cl.Items {
		if !picked[item.ID] {
			missing = append(missing, item.ID)
		}
	}
	return missing
}

// failOnMissing prints the unconfirmed item IDs and exits non-zero.
func failOnMissing(missing []string) {
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "✗ items not confirmed:")
	for _, id := range missing {
		fmt.Fprintln(os.Stderr, "  - "+id)
	}
	fmt.Fprintln(os.Stderr, "push aborted. tick all items, then push again.")
	os.Exit(exitChecklist)
}

func outputJSON(branch string, cfg *config.Config) error {
	listName := cfg.MatchChecklist(branch)
	out := jsonOutput{
		Version:   1,
		Branch:    branch,
		Checklist: listName,
		Status:    "pending",
		Items:     []jsonItem{},
	}
	if listName != "" {
		cl := cfg.Checklists[listName]
		out.Items = make([]jsonItem, 0, len(cl.Items))
		for _, it := range cl.Items {
			out.Items = append(out.Items, jsonItem{
				ID:     it.ID,
				Ask:    it.Ask,
				Help:   it.Help,
				Status: "pending",
			})
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		os.Exit(exitConfigErr)
	}
	if len(out.Items) > 0 {
		os.Exit(exitChecklist)
	}
	return nil
}
