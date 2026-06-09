# Contributing to prepush

Technical reference for contributors.

prepush 贡献者技术参考。

## Build from source / 从源码编译

Requirements / 依赖：

- Go 1.22+
- C compiler — Xcode Command Line Tools on macOS, MSVC on Windows. The native window uses CGO.
- C 编译器——macOS 装 Xcode CLT，Windows 用 MSVC。原生窗口依赖 CGO。

```bash
make build      # build ./prepush in the project root
make install    # build + copy to /usr/local/bin (override with PREFIX=)
make test       # go test ./...
make clean
```

The Makefile sets the right Wails build tag and the macOS framework link flags. No need to remember `CGO_LDFLAGS=...` incantations.

Makefile 配置好了 Wails build tag 和 macOS framework 链接参数，不用记 `CGO_LDFLAGS=...`。

## How it works / 工作原理

```mermaid
flowchart LR
    A["git push"] --> B["pre-push hook"]
    B --> C{"branch matches\na trigger?"}
    C -->|no| Z["push proceeds"]
    C -->|yes| D["Native window\n(checklist)"]
    D -->|all ticked + Confirm| Z
    D -->|Cancel / window closed| X["push aborted"]
```

1. `prepush install` writes a small bash script at `.prepush/hooks/pre-push` that delegates to the prepush binary, and sets `core.hooksPath` to `.prepush/hooks`.
2. On `git push`, that script calls `prepush check --hook --branch <name>` once per branch being pushed.
3. If the branch matches a trigger in `.prepush.yaml`, the GUI opens in push mode. Otherwise the hook exits 0 silently.

## Non-invasive design / 非侵入式设计

prepush never modifies `.git/hooks/`. It uses Git's `core.hooksPath` (since Git 2.9) to redirect hooks into a directory tracked by your repo:

prepush 永不动 `.git/hooks/`。它依赖 Git 的 `core.hooksPath`（Git 2.9 起支持），把 hook 重定向到 repo 内目录：

```
.git/hooks/         ← never touched by prepush
.prepush/hooks/     ← prepush lives here, version-controlled with your code
.prepush.yaml       ← your checklist config
```

If `core.hooksPath` is already set (husky, lefthook), `prepush install` warns before overwriting. `prepush uninstall` cleanly reverses everything; only `.prepush.yaml` is preserved (it's your data).

如果 `core.hooksPath` 已被设置（husky、lefthook 等），`prepush install` 会在覆盖前警告。`prepush uninstall` 干净回退；只保留 `.prepush.yaml`（那是你的数据）。

## Window modes / 窗口模式

One window with three rendering modes, picked by how the binary was invoked.

只有一个窗口，三种渲染模式，由调用方式决定。

| Mode | When | What you see |
|---|---|---|
| **push** | pre-push hook calls prepush | The current branch's checklist + Confirm / Cancel buttons that gate the push |
| **manage** | `prepush` / `prepush check` manually | Same checklist scoped to current branch + inline `+ Add item` and per-item `×` delete |
| **fatal** | Precondition failed (no git repo, no config, bad yaml) | Single error message + Close button |

In **push mode**, Confirm is disabled until every item is ticked. Closing the window without an explicit choice counts as cancellation.

push 模式下，所有项勾完 Confirm 才亮。直接关窗等同于取消。

In **manage mode**, only the current branch's checklist is shown — the yaml is a working-tree file, so edits only take effect on the branch they're made on. To manage another branch's checklist, switch to that branch first.

manage 模式只展示**当前分支**的 checklist——yaml 是 working tree 文件，改动只对当前分支生效。要管理别的分支的 checklist，先切到那个分支。

## Configuration schema / 配置文件 schema

`.prepush.yaml` at the repo root:

```yaml
version: 1
hooks:
  pre-push:
    triggers:
      - branch: master                 # exact branch match
        checklist: master_release
      - pattern: "release/*"           # glob (filepath.Match)
        checklist: master_release
checklists:
  master_release:
    items:
      - id: "82cd3394"                 # opaque, auto-generated
        ask: "Tested locally?"
      - id: "abcd1234"
        ask: "DB migration applied?"
        help: "https://wiki/migrations"
```

Triggers match in file order; the first match wins. Branches with no matching trigger are silent no-ops — the push goes through without showing a window.

trigger 按文件顺序匹配，**第一个命中胜出**。没命中任何 trigger 的分支静默放行。

Item IDs are auto-generated 4-byte hex by `prepush add` and the GUI. They only need to be unique within their checklist; don't hand-write them unless you have a reason.

item 的 id 由 `prepush add` / GUI 自动生成（4 字节 hex），只需在 checklist 内唯一即可，无需手写。

The YAML is rewritten via `yaml.Node` on every edit, so existing comments and key ordering survive.

prepush 用 `yaml.Node` 改写文件，**保留你原有的注释和键顺序**。

## Project structure / 项目结构

```
prepush/
├── cmd/                    # Cobra commands (install, uninstall, check, add, validate, version)
├── internal/
│   ├── config/             # .prepush.yaml schema, validation, yaml.Node edits
│   ├── git/                # Git CLI wrappers (RepoRoot, CurrentBranch)
│   ├── gui/                # Wails native window — push / manage / fatal modes
│   │   └── frontend/       # HTML / CSS / JS for the window
│   └── hook/               # Embedded pre-push bash script + starter YAML
├── Makefile
└── main.go
```
