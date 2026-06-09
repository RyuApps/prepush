package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// GenItemID returns an opaque 8-char hex identifier for a new checklist
// item. Random rather than slug-derived so the ID stays stable when the
// Ask text is edited.
func GenItemID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand only fails on truly broken systems; fall back to a
		// fixed token so callers don't have to deal with the error.
		return "00000000"
	}
	return hex.EncodeToString(b[:])
}

// AddItem appends an item to the named checklist in .prepush.yaml. It
// rewrites the file via yaml.Node so existing comments and ordering survive.
//
// id and ask are required; help is optional. ID must be unique within the
// target checklist.
func AddItem(repoRoot, checklistID string, item Item) error {
	if item.ID == "" {
		return fmt.Errorf("item id is required")
	}
	if item.Ask == "" {
		return fmt.Errorf("item ask is required")
	}

	path := filepath.Join(repoRoot, DefaultConfigName)
	root, err := readNode(path)
	if err != nil {
		return err
	}

	items, err := findItemsNode(root, checklistID)
	if err != nil {
		return err
	}

	// Reject duplicate id inside this checklist.
	for _, it := range items.Content {
		if mapGet(it, "id") == item.ID {
			return fmt.Errorf("an item with id %q already exists in %q", item.ID, checklistID)
		}
	}

	items.Content = append(items.Content, newItemNode(item))
	return writeNode(path, root)
}

// AddItemForBranch resolves the branch to a checklist and appends the item
// there, creating the checklist and its trigger if the branch has no match
// yet. Returns the resolved checklist id so the GUI can re-render.
//
// ID generation is handled here: callers pass ask + help only.
func AddItemForBranch(repoRoot, branch, ask, help string) (string, error) {
	if branch == "" {
		return "", fmt.Errorf("branch is required")
	}
	if ask == "" {
		return "", fmt.Errorf("item ask is required")
	}

	cfg, err := Load(repoRoot)
	if err != nil {
		return "", err
	}

	checklistID := cfg.MatchChecklist(branch)
	if checklistID == "" {
		// No existing trigger covers this branch — create a fresh
		// checklist + trigger pair before appending.
		checklistID = newChecklistName(cfg, branch)
		if err := createChecklistForBranch(repoRoot, branch, checklistID); err != nil {
			return "", err
		}
	}

	item := Item{ID: GenItemID(), Ask: ask, Help: help}
	if err := AddItem(repoRoot, checklistID, item); err != nil {
		return "", err
	}
	return checklistID, nil
}

// newChecklistName picks a unique checklist key derived from the branch
// name (slashes → underscores), appending -2, -3, … on conflict.
func newChecklistName(cfg *Config, branch string) string {
	base := strings.NewReplacer("/", "_", " ", "_").Replace(branch)
	if base == "" {
		base = "checklist"
	}
	if _, exists := cfg.Checklists[base]; !exists {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if _, exists := cfg.Checklists[candidate]; !exists {
			return candidate
		}
	}
}

// createChecklistForBranch appends a new entry under both
// `hooks.pre-push.triggers` and `checklists` so future AddItem calls have
// somewhere to land.
func createChecklistForBranch(repoRoot, branch, checklistID string) error {
	path := filepath.Join(repoRoot, DefaultConfigName)
	root, err := readNode(path)
	if err != nil {
		return err
	}
	doc := documentBody(root)
	if doc == nil {
		return fmt.Errorf("empty or invalid yaml document")
	}

	hooks := mapValue(doc, "hooks")
	if hooks == nil {
		return fmt.Errorf("no `hooks` key in .prepush.yaml")
	}
	prePush := mapValue(hooks, "pre-push")
	if prePush == nil {
		return fmt.Errorf("no `hooks.pre-push` key in .prepush.yaml")
	}
	triggers := mapValue(prePush, "triggers")
	if triggers == nil {
		key := scalar("triggers")
		triggers = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		prePush.Content = append(prePush.Content, key, triggers)
	}
	if triggers.Kind != yaml.SequenceNode {
		return fmt.Errorf("`hooks.pre-push.triggers` is not a sequence")
	}
	triggers.Content = append(triggers.Content, newTriggerNode(branch, checklistID))

	checklists := mapValue(doc, "checklists")
	if checklists == nil {
		key := scalar("checklists")
		checklists = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc.Content = append(doc.Content, key, checklists)
	}
	if checklists.Kind != yaml.MappingNode {
		return fmt.Errorf("`checklists` is not a mapping")
	}
	checklists.Content = append(checklists.Content,
		scalar(checklistID),
		newEmptyChecklistNode(),
	)
	return writeNode(path, root)
}

func newTriggerNode(branch, checklistID string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	n.Content = append(n.Content,
		scalar("branch"),
		quotedScalar(branch),
		scalar("checklist"),
		quotedScalar(checklistID),
	)
	return n
}

func newEmptyChecklistNode() *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	n.Content = append(n.Content,
		scalar("items"),
		&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"},
	)
	return n
}

// forceBlockStyle recursively clears the FlowStyle bit on a node and its
// children. The initial .prepush.yaml uses `triggers: []` / `checklists: {}`
// (flow-style empty containers), which yaml.Marshal would otherwise keep in
// flow style after we append children — producing one-line, hard-to-read
// output. We strip flow style when mutating so growth is always block-style.
func forceBlockStyle(n *yaml.Node) {
	if n == nil {
		return
	}
	n.Style &^= yaml.FlowStyle
	for _, c := range n.Content {
		forceBlockStyle(c)
	}
}

// DeleteItem removes the item with the given id from the named checklist.
// It's not an error to call this for an item that doesn't exist — the call
// is idempotent.
func DeleteItem(repoRoot, checklistID, itemID string) error {
	path := filepath.Join(repoRoot, DefaultConfigName)
	root, err := readNode(path)
	if err != nil {
		return err
	}

	items, err := findItemsNode(root, checklistID)
	if err != nil {
		return err
	}

	filtered := items.Content[:0]
	for _, it := range items.Content {
		if mapGet(it, "id") == itemID {
			continue
		}
		filtered = append(filtered, it)
	}
	items.Content = filtered
	return writeNode(path, root)
}

// =========================================================================
// yaml.Node helpers
// =========================================================================

func readNode(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &root, nil
}

func writeNode(path string, root *yaml.Node) error {
	forceBlockStyle(root)
	out, err := yaml.Marshal(root)
	if err != nil {
		return fmt.Errorf("marshal yaml: %w", err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// findItemsNode navigates root → checklists → <id> → items. Returns the
// sequence node so the caller can append / filter its Content directly.
func findItemsNode(root *yaml.Node, checklistID string) (*yaml.Node, error) {
	doc := documentBody(root)
	if doc == nil {
		return nil, fmt.Errorf("empty or invalid yaml document")
	}
	checklists := mapValue(doc, "checklists")
	if checklists == nil {
		return nil, fmt.Errorf("no `checklists` key in .prepush.yaml")
	}
	target := mapValue(checklists, checklistID)
	if target == nil {
		return nil, fmt.Errorf("checklist %q not found in .prepush.yaml", checklistID)
	}
	items := mapValue(target, "items")
	if items == nil {
		// `items:` key absent — create one in place.
		key := scalar("items")
		items = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		target.Content = append(target.Content, key, items)
	}
	if items.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("checklist %q `items` is not a sequence", checklistID)
	}
	return items, nil
}

// documentBody returns the top-level mapping node beneath the document.
func documentBody(root *yaml.Node) *yaml.Node {
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		return root.Content[0]
	}
	if root.Kind == yaml.MappingNode {
		return root
	}
	return nil
}

// mapValue returns the value node paired with the given key inside a
// MappingNode, or nil if not present.
func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// mapGet is mapValue + a scalar string read in one go.
func mapGet(m *yaml.Node, key string) string {
	v := mapValue(m, key)
	if v == nil {
		return ""
	}
	return v.Value
}

// newItemNode builds a MappingNode representing a single checklist item.
// We use double-quoted style for the values so any future special chars
// (e.g. apostrophes in `ask`) round-trip safely.
func newItemNode(item Item) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	n.Content = append(n.Content,
		scalar("id"),
		quotedScalar(item.ID),
		scalar("ask"),
		quotedScalar(item.Ask),
	)
	if item.Help != "" {
		n.Content = append(n.Content,
			scalar("help"),
			quotedScalar(item.Help),
		)
	}
	return n
}

func scalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func quotedScalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s, Style: yaml.DoubleQuotedStyle}
}
