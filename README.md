# clue

![clue](clue.png)

**clue** is a web-based viewer for elastic-agent metrics logs. It reads an
elastic-agent diagnostic bundle, extracts periodic metric snapshots ("Non-zero
metrics in the last 30s" log lines), and presents them as an interactive
browser UI.

For each component found in the logs, clue shows the set of metric fields
reported over time. Numeric fields are rendered as line charts; non-numeric
fields show a value-count summary.

## Building

Requires Go 1.26 or later.

    go build -o clue .

## Running

Point clue at the root of an elastic-agent diagnostic directory (the directory
produced by `elastic-agent diagnostics`):

    ./clue -dir /path/to/elastic-agent-diagnostics-2026-05-19T17-06-44Z-00

Then open http://localhost:8080 in your browser.

### Options

| Flag    | Default | Description                                                               |
|---------|---------|---------------------------------------------------------------------------|
| `-dir`  | `.`     | Elastic-agent diagnostic directory (must contain `logs/elastic-agent-*/`) |
| `-port` | `8080`  | HTTP port to listen on                                                    |
