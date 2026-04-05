# go-seo-analyser

A small command-line SEO analyzer written in Go. It fetches pages over HTTP(S), runs on-page checks (titles, meta tags, headings, images, and more), and optionally crawls same-host links or renders pages with headless Chromium for JavaScript-heavy sites.

## Requirements

- [Go](https://go.dev/dl/) 1.26 or newer
- For `-render-js`: a Chromium-compatible browser (Rod manages this automatically on first use)

## Install

```bash
go install github.com/mzahan/go-seo-analyser/cmd/seo-analyser@latest
```

Or clone the repository and build from source:

```bash
git clone https://github.com/mzahan/go-seo-analyser.git
cd go-seo-analyser
go build -o seo-analyser ./cmd/seo-analyser
```

## Usage

Pass a single URL as the last argument. Put flags **before** the URL.

```bash
seo-analyser https://example.com
```

### Crawl multiple pages

Breadth-first crawl on the same host as the seed URL:

```bash
seo-analyser -crawl -max-pages 50 -max-depth 3 https://example.com
```

### Machine-readable output

```bash
seo-analyser -json https://example.com
```

### Respect robots.txt

When set, URLs disallowed for `User-agent: *` are skipped:

```bash
seo-analyser -crawl -respect-robots https://example.com
```

### JavaScript rendering (Rod)

After the static phase, analyze pages with headless Chromium—useful for SPAs and client-rendered content:

```bash
seo-analyser -crawl -render-js -render-workers 2 https://example.com
```

Tune concurrency, timeouts, and post-load wait:

- `-render-workers` — concurrent renders (default: `3`)
- `-render-timeout` — per-page timeout in seconds (default: `30`)
- `-render-wait-ms` — extra wait after `window.onload` in milliseconds (default: `500`)

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-crawl` | off | Enable same-host BFS crawl from the seed URL |
| `-max-pages` | `20` | Maximum pages when `-crawl` is set |
| `-max-depth` | `2` | Maximum link depth from the seed |
| `-timeout` | `30` | Per-request timeout (seconds) |
| `-user-agent` | `go-seo-analyser/0.1` | Override `User-Agent` |
| `-json` | off | Print JSON report instead of text |
| `-respect-robots` | off | Skip URLs disallowed in `robots.txt` for `User-agent: *` |
| `-render-js` | off | Analyze with headless Chromium after static fetch/crawl |
| `-render-workers` | `3` | Concurrent Rod renders when `-render-js` is set |
| `-render-timeout` | `30` | Per-page Rod timeout (seconds) |
| `-render-wait-ms` | `500` | Extra wait after load for SPAs (milliseconds) |

## What it checks

**Per page (HTML):** document title, meta description, `h1` and heading levels, canonical URL, `robots` / `noindex`, viewport meta, `html[lang]`, image `alt` text, basic readability signals, and HTTP status.

**Site-level:** `robots.txt` handling and related findings; probes for `llms.txt` at `/llms.txt` and `/.well-known/llms.txt` (AI crawler policy signals).

Findings are labeled with severity (`info`, `warn`, `fail`) and category (`search` vs `ai`) where relevant.

## Development

```bash
go test ./...
go run ./cmd/seo-analyser https://example.com
```
