// Package gui shows the prepush window. There are three modes:
//
//   - push:   one checklist for the branch being pushed, with Confirm /
//             Cancel buttons that gate the push. Triggered by the pre-push
//             hook via cmd.runPushMode.
//   - manage: the current branch's checklist, with inline add / remove
//             item controls. Triggered by manual `prepush check`.
//   - fatal:  a single error message with a Close button. Used when we
//             can't proceed (missing config, not a Git repo, …) and want
//             the user to see something other than a stderr line.
package gui

import (
	"context"
	"embed"

	"github.com/RyuApps/prepush/internal/config"
	"github.com/RyuApps/prepush/internal/git"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var assets embed.FS

// Mode is the kind of UI to show. The page reads this from GetData() and
// renders the appropriate layout.
type Mode string

const (
	ModePush   Mode = "push"
	ModeManage Mode = "manage"
	ModeFatal  Mode = "fatal"
)

// PushResult is the user's decision from push mode.
type PushResult struct {
	Confirmed bool
	Picked    []string
}

// PushInput configures push mode.
type PushInput struct {
	RepoRoot    string
	Target      string // e.g. "origin/master"
	ChecklistID string
	Config      *config.Config
}

// ManageInput configures manage mode.
type ManageInput struct {
	RepoRoot string
	Config   *config.Config
}

// FatalInput configures fatal mode.
type FatalInput struct {
	RepoRoot string
	Title    string
	Body     string
}

// RunPush opens the window in push mode and blocks until the user submits,
// cancels, or closes the window. Window close without an explicit choice is
// reported as Confirmed=false.
func RunPush(in PushInput) (PushResult, error) {
	app := newApp(ModePush)
	app.repoRoot = in.RepoRoot
	app.cfg = in.Config
	app.push.target = in.Target
	app.push.checklistID = in.ChecklistID
	if err := run(app, "prepush — "+in.Target); err != nil {
		return PushResult{}, err
	}
	return app.push.result, nil
}

// RunManage opens the window in manage mode and blocks until the user
// closes it. There's no "result" to return — any add / delete the user
// does is persisted to the YAML file directly.
func RunManage(in ManageInput) error {
	app := newApp(ModeManage)
	app.repoRoot = in.RepoRoot
	app.cfg = in.Config
	return run(app, "prepush")
}

// RunFatal opens the window in fatal-error mode.
func RunFatal(in FatalInput) {
	app := newApp(ModeFatal)
	app.repoRoot = in.RepoRoot
	app.fatal.title = in.Title
	app.fatal.body = in.Body
	_ = run(app, "prepush")
}

func run(app *App, title string) error {
	return wails.Run(&options.App{
		Title:             title,
		Width:             520,
		Height:            720,
		DisableResize:     false,
		MinWidth:          400,
		MinHeight:         480,
		HideWindowOnClose: false,
		AssetServer:       &assetserver.Options{Assets: assets},
		BackgroundColour:  &options.RGBA{R: 250, G: 250, B: 250, A: 1},
		OnStartup:         app.onStartup,
		OnDomReady:        app.onDomReady,
		OnShutdown:        app.onShutdown,
		Bind:              []interface{}{app},
		Mac: &mac.Options{
			Appearance: mac.NSAppearanceNameAqua,
			About: &mac.AboutInfo{
				Title:   "prepush",
				Message: "Catches the steps you'd forget before git push.",
			},
		},
		Windows: &windows.Options{},
	})
}

// App is bound to the JS context. It dispatches all UI events from the
// page back to Go logic.
type App struct {
	ctx      context.Context
	mode     Mode
	repoRoot string
	cfg      *config.Config

	push struct {
		target      string
		checklistID string
		result      PushResult
		decided     bool
	}

	fatal struct {
		title string
		body  string
	}
}

func newApp(mode Mode) *App {
	return &App{mode: mode}
}

func (a *App) onStartup(ctx context.Context)  { a.ctx = ctx }
func (a *App) onDomReady(ctx context.Context) { runtime.WindowShow(a.ctx) }

// onShutdown finalises push-mode state. A window closed without an
// explicit Submit / Abort counts as a cancellation (push is aborted).
func (a *App) onShutdown(ctx context.Context) {
	if a.mode == ModePush && !a.push.decided {
		a.push.result = PushResult{Confirmed: false}
		a.push.decided = true
	}
}

// =========================================================================
// JS-callable methods (Bind exposes them on window.go.gui.App.*)
// =========================================================================

// PageData is the payload returned to the page on load.
type PageData struct {
	Mode       string         `json:"mode"`
	Push       *PagePush      `json:"push,omitempty"`
	Manage     *PageManage    `json:"manage,omitempty"`
	Fatal      *PageFatal     `json:"fatal,omitempty"`
}

type PagePush struct {
	Target string     `json:"target"`
	Items  []PageItem `json:"items"`
}

type PageManage struct {
	Checklists []PageChecklist `json:"checklists"`
}

type PageChecklist struct {
	ID       string     `json:"id"`
	Triggers []string   `json:"triggers"` // e.g. ["master", "main", "release/*"]
	Items    []PageItem `json:"items"`
}

type PageItem struct {
	ID   string `json:"id"`
	Ask  string `json:"ask"`
	Help string `json:"help,omitempty"`
}

type PageFatal struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// GetData is called by the page on startup.
func (a *App) GetData() PageData {
	out := PageData{Mode: string(a.mode)}
	switch a.mode {
	case ModePush:
		cl := a.cfg.Checklists[a.push.checklistID]
		out.Push = &PagePush{
			Target: a.push.target,
			Items:  toPageItems(cl.Items),
		}
	case ModeManage:
		// Manage view is scoped to the current branch: the user can only
		// add items for the branch they're on (yaml is a working-tree file),
		// so showing other branches' items would be misleading.
		branch, _ := git.CurrentBranch()
		out.Manage = &PageManage{
			Checklists: collectChecklistsForBranch(a.cfg, branch),
		}
	case ModeFatal:
		out.Fatal = &PageFatal{Title: a.fatal.title, Body: a.fatal.body}
	}
	return out
}

// Submit (push mode) — user confirmed the push with the given items ticked.
func (a *App) Submit(picked []string) {
	if a.mode != ModePush {
		return
	}
	a.push.result = PushResult{Confirmed: true, Picked: picked}
	a.push.decided = true
	runtime.Quit(a.ctx)
}

// Abort (push mode) — user clicked Cancel push.
func (a *App) Abort() {
	if a.mode != ModePush {
		return
	}
	a.push.result = PushResult{Confirmed: false}
	a.push.decided = true
	runtime.Quit(a.ctx)
}

// Close (manage / fatal mode) — user clicked the Close button.
func (a *App) Close() { runtime.Quit(a.ctx) }

// OpenURL opens a help URL externally (so the in-window app stays put).
func (a *App) OpenURL(url string) { runtime.BrowserOpenURL(a.ctx, url) }

// AddItem appends a new item targeted at the given branch. We resolve the
// branch to a checklist (creating one if needed) and auto-generate the
// item ID — the caller only supplies the human-facing ask + help. Returns
// the refreshed checklist list so the page can re-render.
func (a *App) AddItem(branch, ask, help string) ([]PageChecklist, error) {
	if _, err := config.AddItemForBranch(a.repoRoot, branch, ask, help); err != nil {
		return nil, err
	}
	if err := a.reloadConfig(); err != nil {
		return nil, err
	}
	return collectChecklistsForBranch(a.cfg, branch), nil
}

// CurrentBranch returns the currently checked-out branch name. The GUI
// uses this as the target for newly added items — we don't let the user
// pick a different branch from the UI because the yaml file is a working-
// tree file: any change only takes effect on the branch it was written on.
// Pinning to the current branch keeps the workflow predictable.
func (a *App) CurrentBranch() (string, error) {
	return git.CurrentBranch()
}

// DeleteItem removes an item from the given checklist.
func (a *App) DeleteItem(checklistID, itemID string) ([]PageChecklist, error) {
	if err := config.DeleteItem(a.repoRoot, checklistID, itemID); err != nil {
		return nil, err
	}
	if err := a.reloadConfig(); err != nil {
		return nil, err
	}
	branch, _ := git.CurrentBranch()
	return collectChecklistsForBranch(a.cfg, branch), nil
}

func (a *App) reloadConfig() error {
	cfg, err := config.Load(a.repoRoot)
	if err != nil {
		return err
	}
	a.cfg = cfg
	return nil
}

// =========================================================================
// helpers
// =========================================================================

func toPageItems(items []config.Item) []PageItem {
	out := make([]PageItem, 0, len(items))
	for _, it := range items {
		out = append(out, PageItem{ID: it.ID, Ask: it.Ask, Help: it.Help})
	}
	return out
}

// collectChecklistsForBranch returns the single checklist matching the
// given branch, wrapped in the same shape as the multi-checklist return
// (a slice) so the frontend code path doesn't need to branch. Returns nil
// when no trigger matches — the UI then shows the empty state.
func collectChecklistsForBranch(cfg *config.Config, branch string) []PageChecklist {
	if branch == "" {
		return nil
	}
	listName := cfg.MatchChecklist(branch)
	if listName == "" {
		return nil
	}
	cl, ok := cfg.Checklists[listName]
	if !ok {
		return nil
	}
	triggers := []string{}
	for _, t := range cfg.Hooks.PrePush.Triggers {
		if t.Checklist != listName {
			continue
		}
		key := t.Branch
		if key == "" {
			key = t.Pattern
		}
		triggers = append(triggers, key)
	}
	return []PageChecklist{{
		ID:       listName,
		Triggers: triggers,
		Items:    toPageItems(cl.Items),
	}}
}

