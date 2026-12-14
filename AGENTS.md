# Repository instructions

- Keep application code in the module root; introduce packages only when they solve an actual problem. Generated CLI files under cmd/ and the manual under man/ are generated output, not implementation sources.
- Edit command comments and regenerate with `go generate ./...`. Use the pinned gosubc version and deterministic generation; do not hand-edit generated files.
- Prefer narrow injected interfaces, fs.FS and fstest.MapFS for unit tests; use temporary directories and actual Git for integration tests. Use descriptive independent TXTAR scenarios where multi-file or command input/output fixtures warrant them.
- Preserve terminal handoff, safe Git operations and existing launcher policy. No implicit stash/reset/rebase, container deletion or credential collection.
- Keep one CI/CD workflow, user-facing README and generated manual. Do not add development logs.
- Validate formatting, generation drift, tests, vet, build and GoReleaser snapshot. Release binaries for supported Linux platforms only. Pull Packager attaches recipes before the completed stable release is published.
- Follow the applicable standards at https://arran4.github.io/blog/ including the Go CLI, filesystem testing, CI/CD and PR forest guidance.
