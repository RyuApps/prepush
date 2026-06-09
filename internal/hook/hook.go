// Package hook holds the embedded pre-push hook script and starter config.
package hook

import "fmt"

// PrePushScript returns a pre-push hook script that delegates to the given
// prepush binary path. The binary path is baked in at install time so the
// hook keeps working even if the user's $PATH changes later.
//
// Git invokes the pre-push hook with two positional args (remote name and
// remote URL) and feeds it stdin lines of the form:
//
//	<local-ref> <local-sha> <remote-ref> <remote-sha>
//
// We iterate those refs and call `prepush check --hook` once per branch,
// passing the remote name through so the UI can label the push target
// as e.g. "origin/master" the way `git` itself does.
func PrePushScript(prepushBin string) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
# Managed by prepush. Do not edit by hand.
# See https://github.com/RyuApps/prepush

set -e

remote_name="$1"

while read local_ref local_sha remote_ref remote_sha; do
    # Skip branch deletions.
    if [ "$local_sha" = "0000000000000000000000000000000000000000" ]; then
        continue
    fi

    case "$remote_ref" in
        refs/heads/*)
            branch="${remote_ref#refs/heads/}"
            "%s" check --branch "$branch" --remote "$remote_name" --hook || exit 1
            ;;
    esac
done

exit 0
`, prepushBin)
}

// DefaultConfigYAML is the starter .prepush.yaml written by `prepush install`
// when no config exists. It's intentionally empty — no triggers, no items —
// so prepush is wired into the repo but doesn't gate any push until the
// user adds items (via `prepush check` or by hand).
const DefaultConfigYAML = `# prepush configuration. Add items via ` + "`prepush check`" + ` or by hand.
# Docs: https://github.com/RyuApps/prepush

version: 1

hooks:
  pre-push:
    triggers: []

checklists: {}
`
