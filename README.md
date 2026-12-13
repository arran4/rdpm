# RDPM

A keyboard-first Linux development project launcher for local Git checkouts, Go workspaces and ordinary directories. RDPM delegates container lifecycle to the [arran4/dotfiles development launchers](https://github.com/arran4/dotfiles/tree/main/containers/dev-dotfiles-debian).

## Install and run

```sh
go install github.com/arran4/rdpm@latest
rdpm
rdpm go-subcommand
rdpm --root ~/src
```

Requires Go 1.23 or later to build, Git, a Linux terminal with `stty`, and `run-dev-podman.sh` or `run-dev-docker.sh` on PATH. Agent shortcuts require a launcher supporting `-- command [args...]`; Shell works with older launchers. Codex and Antigravity own their session selection; RDPM never reads conversation databases.

Type to search, use arrows to select, Tab to focus options and Space to toggle. Enter or F10 launches. By default, the agent is **Ask me**, with Shell, new agent and resume choices. F2 opens the branch selector; the current branch is kept unless changed. F3 lists worktrees (linked worktree container launches are intentionally refused until their Git metadata can be mounted safely). F4 changes project root, F5 refreshes local status, F6 creates an empty directory, F7 clones into a new directory, F8 selects an agent and F9 fetches the selected repository. Escape cancels or exits. Ctrl-C exits the selector. The selector returns after the foreground command ends.

Git defaults to fetch all and fast-forward-only pull when an upstream exists. Status compares against locally cached remote refs; fetch to refresh them. Failed Git operations stop launch. No automatic stash, reset, push or rebase. Non-Git directories including `go.work` roots launch without mutating child repositories; use F4 to browse children. Container and image status are best-effort local checks, not registry checks. Container defaults otherwise remain those of the launcher.

## Development

```sh
go test ./...
go vet ./...
go build ./...
```
