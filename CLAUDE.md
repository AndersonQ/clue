# Project rules for Claude Code

## Final check before completing any change

Before declaring a task complete — whether it's a code edit, a fix, a
refactor, or new feature work — run `make lint` and resolve every finding.
A change is not done if `make lint` reports any issues.

The lint command runs `golangci-lint run ./...` against the config in
`.golangci.yml`. `make lint-fix` will auto-apply the fixes that are safe to
apply mechanically (gofmt, goimports). Anything `make lint-fix` can't
resolve must be fixed by hand before reporting the task as complete.
