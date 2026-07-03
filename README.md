# linkrot

A fast, concurrent CLI that finds broken links in a directory of Markdown
files — dead remote URLs and broken relative file links — and exits non-zero
when it finds one. Point it at your `docs/`, your wiki export, or your repo's
READMEs and wire it into CI so link rot fails the build instead of quietly
piling up.

## The problem

Markdown docs accumulate links that die over time: a linked page gets moved,
a repo gets renamed, a file referenced by a relative path gets deleted in a
refactor. Nobody notices until a reader hits a 404. `linkrot` walks your
Markdown, extracts every link, checks it, and reports exactly which ones are
broken — file, line, and reason — so you can catch it in a pull request
instead of a bug report.

It intentionally does one thing: no HTML rendering, no site generator
integration, no config file. Point it at a path, get a report, get an exit
code.

## Install

```
go install github.com/Async360/linkrot@latest
```

This requires a Go toolchain (Go 1.23+). The binary has no runtime
dependencies — it's pure standard library.

Alternatively, clone and build:

```
git clone https://github.com/Async360/linkrot.git
cd linkrot
go build -o linkrot .
```

## Usage

```
linkrot [flags] <file-or-directory>
```

Run it against a single file:

```
$ linkrot README.md
```

Or recursively against a whole docs tree (any `.md`/`.markdown` file found
under the directory is checked):

```
$ linkrot ./docs
docs/getting-started.md:42: ./install.md -> file not found
docs/getting-started.md:58: https://example.com/old-api-docs -> 404 Not Found
docs/reference/api.md:11: https://api.example.internal/v1 -> dial tcp: lookup api.example.internal: no such host

linkrot: 3 of 47 link(s) broken
```

The exit code is `1` whenever at least one broken link is found, so this
plugs directly into CI:

```
$ linkrot ./docs; echo "exit code: $?"
linkrot: all 47 link(s) OK
exit code: 0
```

### JSON output

Pass `--format json` for a machine-readable report, useful for custom CI
tooling, bots that file issues for rot, or dashboards:

```
$ linkrot --format json ./docs
{
  "checked": 47,
  "broken": 2,
  "results": [
    {
      "file": "docs/getting-started.md",
      "line": 42,
      "url": "./install.md",
      "type": "local",
      "ok": false,
      "reason": "file not found"
    },
    {
      "file": "docs/getting-started.md",
      "line": 58,
      "url": "https://example.com/old-api-docs",
      "type": "remote",
      "ok": false,
      "reason": "404 Not Found"
    },
    {
      "file": "docs/index.md",
      "line": 3,
      "url": "https://github.com",
      "type": "remote",
      "ok": true
    }
  ]
}
```

`results` includes every link that was checked, not just the broken ones, so
tooling can compute its own diffs/trends over time.

## How it works

- **Extraction**: `linkrot` scans each Markdown file line by line for
  `[text](url)` and `![alt](url)` syntax. Links inside fenced code blocks
  (```` ``` ```` or `~~~`) are deliberately excluded, since example URLs in
  code samples aren't real links and shouldn't be checked.
- **Classification**: `http://` and `https://` targets are treated as remote;
  everything else that looks like a plain path is treated as a local file
  reference, resolved relative to the directory of the Markdown file that
  contains the link. `mailto:` links, bare `#fragment` links, and other URI
  schemes (`tel:`, `ftp:`, `data:`, ...) are skipped — they're out of scope
  for link rot checking.
- **Remote checks**: run concurrently through a bounded worker pool (see
  `--concurrency`). Each URL is tried with `HEAD` first; if the server
  responds with anything other than 2xx/3xx (including the classic
  HEAD-unsupported 405/501), `linkrot` retries with `GET` before deciding the
  link is actually broken. A single retry is attempted on transient network
  errors (timeouts, connection resets, DNS hiccups) before giving up.
- **Local checks**: verified with `os.Stat` relative to the referencing
  file's directory. Cheap, so these aren't rate-limited by `--concurrency`.

## Flags

| Flag            | Default | Description                                                                 |
|-----------------|---------|-------------------------------------------------------------------------------|
| `--timeout`     | `10s`   | HTTP timeout per remote link check (Go duration syntax, e.g. `5s`, `1m`).      |
| `--concurrency` | `10`    | Number of concurrent workers used for remote link checks.                     |
| `--format`      | `text`  | Output format: `text` or `json`.                                              |
| `--skip`        | (none)  | Regex pattern; any URL matching it is excluded from checking. Repeatable.      |

Example using `--skip` to ignore known-flaky or internal-only hosts:

```
linkrot --skip 'localhost' --skip 'internal\.example\.com' ./docs
```

## Exit codes

| Code | Meaning                                  |
|------|-------------------------------------------|
| `0`  | No broken links found.                    |
| `1`  | One or more broken links found.           |
| `2`  | Usage error (bad flags, bad path, etc.).  |

## Using it in CI

A minimal GitHub Actions job that fails a PR when docs rot:

```yaml
name: docs

on:
  pull_request:
  push:
    branches: [main]

jobs:
  linkrot:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: stable

      - name: Install linkrot
        run: go install github.com/Async360/linkrot@latest

      - name: Check for broken links
        run: linkrot --timeout 15s --concurrency 20 ./docs
```

If you only want to fail on local link rot (not flaky third-party sites),
pair `--skip` with the domains you don't control, or run against `text` and
grep for `"type": "local"` in the JSON output in a slightly more involved
step.

## Known limitations

- **Anchors are not validated.** A link like `./guide.md#installation` is
  only checked for the existence of `guide.md` — the `#installation` fragment
  is stripped and ignored. Validating that a heading actually exists (and
  matches Markdown's slug rules) is meaningfully more work and out of scope
  for now.
- Only `http://` and `https://` are checked as remote links. Other schemes
  (`ftp:`, `tel:`, `data:`, etc.) are silently skipped.
- `mailto:` links are silently skipped.
- Redirects are followed automatically by Go's default HTTP client behavior;
  `linkrot` does not flag redirected-but-resolving links as broken.
- Link extraction is regex/line-based, not a full CommonMark parser. It
  handles the common `[text](url)` / `![alt](url)` forms, including
  `<angle-bracket>` targets and `"title"` suffixes, but obscure or malformed
  Markdown may not extract exactly the way a full parser would.

## License

MIT. See [LICENSE](LICENSE).
