// Package config defines the .prepush.yaml schema and loading.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// DefaultConfigName is the filename prepush looks for at the repo root.
const DefaultConfigName = ".prepush.yaml"

// SupportedSchemaVersion is the only schema version this binary understands.
// Bumped only on breaking config changes; old configs need a migration.
const SupportedSchemaVersion = 1

// Config is the top-level schema for .prepush.yaml.
type Config struct {
	Version    int                  `yaml:"version"`
	Hooks      HooksConfig          `yaml:"hooks"`
	Checklists map[string]Checklist `yaml:"checklists"`
}

// HooksConfig groups per-hook configuration. Only pre-push is supported in v1.
type HooksConfig struct {
	PrePush PrePushConfig `yaml:"pre-push"`
}

// PrePushConfig holds branch triggers for the pre-push hook.
type PrePushConfig struct {
	Triggers []Trigger `yaml:"triggers"`
}

// Trigger maps a target branch (exact name or glob) to a named checklist.
type Trigger struct {
	Branch    string `yaml:"branch,omitempty"`
	Pattern   string `yaml:"pattern,omitempty"`
	Checklist string `yaml:"checklist"`
}

// Checklist is a named, ordered set of items.
type Checklist struct {
	Items []Item `yaml:"items"`
}

// Item is a single checklist question. Every item must be confirmed before
// the push is allowed — there is intentionally no "optional" flag in v1, the
// guiding principle is that anything not worth confirming doesn't belong here.
type Item struct {
	ID   string `yaml:"id"`
	Ask  string `yaml:"ask"`
	Help string `yaml:"help,omitempty"`
}

// Load reads and parses .prepush.yaml under repoRoot.
func Load(repoRoot string) (*Config, error) {
	path := filepath.Join(repoRoot, DefaultConfigName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &cfg, nil
}

// Validate checks the config is internally consistent. Run on every load
// path so we fail fast with a clear error message.
//
// An empty checklist is allowed (no items = the push always passes through
// for that trigger). The UI lets users delete the last item from a list,
// and we don't want to invalidate the file because of it.
func (c *Config) Validate() error {
	if c.Version != SupportedSchemaVersion {
		return fmt.Errorf("unsupported config version: %d (this binary expects %d)", c.Version, SupportedSchemaVersion)
	}

	for i, t := range c.Hooks.PrePush.Triggers {
		if t.Branch == "" && t.Pattern == "" {
			return fmt.Errorf("trigger[%d] has neither branch nor pattern", i)
		}
		if t.Checklist == "" {
			return fmt.Errorf("trigger[%d] has no checklist", i)
		}
		if _, ok := c.Checklists[t.Checklist]; !ok {
			return fmt.Errorf("trigger[%d] references unknown checklist: %q", i, t.Checklist)
		}
	}

	for name, cl := range c.Checklists {
		seen := make(map[string]bool)
		for i, item := range cl.Items {
			if item.ID == "" {
				return fmt.Errorf("checklist %q item[%d] missing id", name, i)
			}
			if item.Ask == "" {
				return fmt.Errorf("checklist %q item %q missing ask", name, item.ID)
			}
			if seen[item.ID] {
				return fmt.Errorf("checklist %q has duplicate item id: %q", name, item.ID)
			}
			seen[item.ID] = true
		}
	}

	return nil
}

// MatchChecklist returns the checklist for a given target branch, or "" if no
// trigger matches (in which case the hook is a no-op for this branch).
func (c *Config) MatchChecklist(branch string) string {
	for _, t := range c.Hooks.PrePush.Triggers {
		if t.Branch != "" && t.Branch == branch {
			return t.Checklist
		}
		if t.Pattern != "" {
			ok, _ := filepath.Match(t.Pattern, branch)
			if ok {
				return t.Checklist
			}
		}
	}
	return ""
}
