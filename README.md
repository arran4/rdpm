# RDPM

A keyboard-first Linux development project launcher for local Git checkouts, Go workspaces and ordinary directories. RDPM delegates container lifecycle to the [arran4/dotfiles development launchers](https://github.com/arran4/dotfiles/tree/main/containers/dev-dotfiles-debian).

## Install and run

```sh
go install github.com/arran4/rdpm/cmd/rdpm@latest
rdpm
rdpm go-subcommand
rdpm --root ~/src
rdpm --fail-fast-git
rdpm agy-usage --runtime=host
rdpm agy-usage --runtime=podman
rdpm agy-usage --runtime=docker
```

Requires Go 1.23 or later to build, Git, a Linux terminal with a supported TERM/terminfo entry, and `run-dev-podman.sh` or `run-dev-docker.sh` on PATH. Agent shortcuts require a launcher supporting `-- command [args...]`; The Default shell works with older launchers. Codex and Antigravity own their session selection; RDPM never reads conversation databases. The agent picker is a keyboard grid: Up/Down selects a program and Left/Right selects its mode. Shell offers Default (leave the launcher’s configured/current shell unchanged), sh, bash and zsh. Explicit shells are passed to the launcher as commands in the development container; RDPM does not probe whether they are installed. Codex offers New, Resume (native picker), Latest and By ID. Antigravity offers New, Continue and By ID. For By ID, Tab to the session UUID field and paste or type the ID. RDPM passes it directly to the appropriate agent and does not save it across RDPM runs. Tab (or Shift+Tab) moves through recent configurations (initial focus when available), launch options, branch selection for Git projects, the agent grid, and the ID field when applicable. With no history, launch options receive initial focus. The picker remembers up to three distinct confirmed launch configurations in your local state directory (`$XDG_STATE_HOME/rdpm/recent-launches.json`, default `~/.local/state/rdpm/recent-launches.json`); the previous configuration is highlighted first. Use arrows to choose a recent configuration, Tab to edit the draft in clearly boxed sections, and Space to toggle checkboxes. Branch selections are reused only for the same checkout, and saved By ID modes require the UUID to be typed again. Escape discards edits. All seven main-page launch options are available above the grid: Fetch all, Pull ff-only, Engine, Persistent container, GPU, YOLO mode and Fail fast on Git errors. Use arrows and Space to change options. Tab to the inline Branch field, type to filter local and remote refs, and use Up/Down to select a matching branch or Keep current branch. A filter with no matches cannot launch. Enter confirms all selections or launches; Escape discards the draft, including branch changes. The main launch options heading shows the selected program; use F8 to change it in the grid. Narrow terminals show the selected mode with its position and use Tab to switch between sections.

**AGY usage:** Choose the AGY usage row (Podman, Docker, or Host) in the agent grid, even with no project selected. It runs only `agy usage`, without starting a conversation, applying permission bypasses, handling Git, requesting a GPU, retaining a new container, or mounting the checkout. Host requires AGY on PATH and your existing local login. Container usage uses the normal development launcher, preserving its named home and existing login: select a project whose container is authenticated (or run the CLI from that project's directory); use `SANDBOX_NAME` to explicitly select a different existing named home. Without a project, the selector uses the stable `rdpm-agy-usage` named home. RDPM does not collect credentials or fall back to a different account; errors from the native command remain visible. Press Enter after the TUI command exits to return; the direct CLI exits normally. The CLI defaults to Podman.

The terminal layout shows a highlighted searchable project list, selected project details, launch options and a preview of the commands RDPM will run. Wide terminals show side-by-side panels; narrower terminals stack or compact them. The agent launch dialog includes branch selection; standalone branch (F2), worktree, agent and path selection dialogs remain available. Set `NO_COLOR=1` for a monochrome interface. Type to search, use arrows to select, Tab to focus options and Space to toggle. Enter or F10 launches. By default, the agent is **Ask me**, with Shell, new agent and resume choices. F2 opens the branch selector; the current branch is kept unless changed. F3 lists worktrees (linked worktree container launches are intentionally refused until their Git metadata can be mounted safely). F4 changes project root, F5 refreshes local status, F6 creates an empty directory, F7 clones into a new directory, F8 opens the program/mode grid and F9 fetches the selected repository. Escape cancels or exits. Ctrl-C exits the selector. The selector restores normal terminal input and output for the foreground command. After a container session exits, RDPM leaves the normal terminal visible until you press Enter. Copy any resume command or session ID printed by the agent before returning to the selector. Agent input and output are passed directly to the terminal; RDPM does not record or parse them.

RDPM sets the terminal title to the active project and agent, including a non-default Git branch when known, keeps the project visible while waiting for Enter, and returns to `RDPM — Projects` in the selector. In a direct Konsole session RDPM also sets the local tab title format so the project is visible even with the default tab format. On exit it restores the original format if it can read it via D-Bus (`qdbus` or `busctl`), otherwise restores Konsole’s default `%d : %n`. Other terminals use standard title sequences and may let the child replace the title; title-stack restoration depends on terminal support. RDPM does not change terminal profiles or intercept child output.

**YOLO mode** defaults on for supported agents inside the development container. Codex receives `--dangerously-bypass-approvals-and-sandbox`; Antigravity receives `--dangerously-skip-permissions`, including when continuing a session. Turn it off (Tab, arrows, Space) to omit RDPM's permission override and use the agent's native defaults or existing configuration; this does not guarantee restricted permissions. Shell has no agent permission override. OpenCode server retains its native permissions (the existing server launcher does not support an override), which is indicated in the selector, preview and launch warning. RDPM does not change hook trust, container mounts, networking or privileges. Full access includes mounted files, and managed policy may still constrain effective permissions.

Git defaults to fetch all and fast-forward-only pull when an upstream exists. Status compares against locally cached remote refs; fetch to refresh them. By default, failed fetch or pull operations print a warning and launch the current checkout; use the **Fail fast on Git errors** checkbox (Tab, arrows, Space), or start with `rdpm --fail-fast-git`, to stop on synchronization errors instead. An explicitly selected branch must switch successfully regardless of this setting, so a failed switch never opens the wrong branch. No automatic stash, reset, push or rebase. Non-Git directories including `go.work` roots launch without mutating child repositories; use F4 to browse children. Container and image status are best-effort local checks, not registry checks. Container defaults otherwise remain those of the launcher.

Search ranks exact names first (case-insensitive), then complete word-separated names and uppercase acronyms (e.g. `GTI` for `git-tag-inc`), then prefixes, words, substrings and fuzzy subsequences. Directory-path matches rank below name matches. Multiple search terms must all match; clear the query to restore discovery order.

## Packages

Linux amd64 and arm64 archives and native DEB, RPM and APK packages are planned for the GitHub releases. Pull Packager supplies Linux Homebrew, Arch, Nix and Gentoo recipes. Install Git and the dotfiles development launcher separately; RDPM needs access to your host container engine. No Windows, macOS or Flatpak support is claimed.

## Development

Go 1.26 or newer is needed to regenerate the CLI with the pinned gosubc tool. Normal builds use the Go version in go.mod. Edit the root application and command grammar, never generated CLI files.

```sh
go generate ./...
```

The project is MIT licensed.

```sh
go test -race ./...
go vet ./...
go build ./...
```
