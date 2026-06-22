# clue

![clue](clue.png)

**clue** is a web-based viewer for elastic-agent diagnostic bundles. It reads
the directory produced by `elastic-agent diagnostics` and presents the contents
as an interactive browser UI, with views for the bundle overview, metrics,
logs, pprof profiles, and raw files.

The overview page summarizes the agent version, host OS/arch, and configured
components. The metrics view extracts the periodic "Non-zero metrics in the
last 30s" snapshots from the logs and, for each component, renders numeric
fields as line charts and non-numeric fields as value-count summaries. The
logs view groups and filters log entries by component, the pprof view serves
the bundled profiles through the standard `pprof` web UI, and the files view
browses the other artifacts in the bundle.

## Installing

With Go 1.26 or later, install the latest released version directly:

    go install github.com/leehinman/clue@latest

The `clue` binary will be placed in `$(go env GOBIN)` (or `$(go env GOPATH)/bin`
if `GOBIN` is unset).

## Building

To build from a local checkout (requires Go 1.26 or later):

    go build -o clue .

## Running

Point clue at the root of an elastic-agent diagnostic directory (the directory
produced by `elastic-agent diagnostics`):

    ./clue -dir /path/to/elastic-agent-diagnostics-2026-05-19T17-06-44Z-00

Then open http://localhost:8080 in your browser.

### Options

| Flag    | Default | Description                                                                                       |
|---------|---------|---------------------------------------------------------------------------------------------------|
| `-dir`  | `.`     | Elastic-agent diagnostic directory (must contain `logs/elastic-agent-*/`)                         |
| `-port` | `8080`  | HTTP port to listen on                                                                            |
| `-tmp`  | (none)  | Parent directory for the pprof cache (default: system temp). The cache itself is removed on exit. |
