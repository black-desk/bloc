<!--
SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>

SPDX-License-Identifier: GPL-3.0-or-later
-->

# gbc

[![checks][badge-shields-io-checks]][actions]
[![commit activity][badge-shields-io-commit-activity]][commits]
[![release date][badge-shields-io-release-date]][releases]

[badge-shields-io-checks]:
  https://img.shields.io/github/check-runs/black-desk/gbc/master
[actions]: https://github.com/black-desk/gbc/actions
[badge-shields-io-commit-activity]:
  https://img.shields.io/github/commit-activity/w/black-desk/gbc/master
[commits]: https://github.com/black-desk/gbc/commits/master
[badge-shields-io-release-date]:
  https://img.shields.io/github/release-date/black-desk/gbc
[releases]: https://github.com/black-desk/gbc/releases

en | [zh_CN](README.zh_CN.md)

## Name

`gbc` stands for ~~Girls Band Cry~~ **Git Blame Counter** — as the name
suggests, a line-of-code counter powered by `git blame`.

## Features

`gbc` answers one very specific question: **how many lines** of code were
contributed by one or more authors in a Git repository. It classifies and
attributes every line in the target commit snapshot, and computes the ratio of
matched lines of code.

What is this good for? I have no idea either. Unfortunately,
[certain regulatory certifications](https://www.itsec.gov.cn/aqkkcp/) require
submitting materials like this.

Judging from
[this conversation between the two Linuses](https://youtu.be/mfv0V1SxbNA?t=2218),
it is not hard to see that the China Information Technology Security Evaluation
Center (CNITSEC) has already achieved a world-leading understanding of
engineering capability:

> LTT: A large tech company recently did something where they required
> developers to report how many lines of code they wrote, and if it wasn’t
> enough, they would be fired. Some people are very unhappy with this way of
> measuring productivity because it is meaningless.
>
> Linus Torvalds: Oh, yeah, you shouldn’t be angry in that situation. That’s
> pure incompetence. Anyone who thinks this is an effective measure is too
> stupid to work in a tech company.
>
> LTT: You know who you just referred to, right?
>
> Linus Torvalds: No?
>
> LTT: Oh. Uh… he has recently played a significant role in improving efficiency
> in the U.S. government.
>
> Linus Torvalds: Oh, looks like my prediction was completely correct.

Key features:

- **Flexible author matching**: supports exact emails, `*`/`?` wildcards, and
  `@domain` shorthand (case-insensitive), automatically respecting `.mailmap`.
- **Both ignore and exclude mechanisms**: supports `git blame` **ignored
  revisions** (reattributing formatting or bulk-reordering commits back to prior
  authors) alongside **excluded commits**.
- **Fine-grained filtering**: supports path allow/deny lists (gitignore-style
  globs or exact path lists) and language allow/deny lists.
- **Multiple output views**: defaults to a `cloc`-style language summary table,
  with `--by-file`, `--by-author`, and `--json` for downstream processing.
- **No external line-counter dependencies**: requires **`git` only** at runtime,
  and works directly on bare repositories or any historical `--ref` snapshot.

## Usage

### Installation & Build

The only runtime dependency is `git`. To build or install from source:

```bash
# Build locally (produces a static binary ./gbc)
make build

# Install to /usr/local/bin (override with prefix=... / DESTDIR=...)
make install

# Or install directly via Go
go install github.com/black-desk/gbc/cmd/gbc@latest
```

Prebuilt binaries for supported platforms are also available from
[Releases][releases].

### Common Examples

```bash
# Match personal emails or team domain wildcards
gbc --author '@example.com'

# Use git blame's --ignore-revs-file and exclude specific commits
gbc --author '@example.com' \
  --ignore-revs-file .git-blame-ignore-revs \
  --exclude-commits-file commits.txt

# Filter by path/language and emit per-file & per-author JSON output
gbc --author '@example.com' \
  --include 'src/**/*.{c,h,go}' \
  --exclude '**/vendor/**' \
  --include-lang C,Go \
  --by-file --by-author --json
```

### Output

By default, the table is grouped by language with the following columns:

- `Code` / `Comm` / `Blank`: total code, comment, and blank lines in the target
  snapshot.
- `OCode` / `OComm` / `OBlank`: code, comment, and blank lines attributed to
  `--author` (and not excluded by `--exclude-commit`).
- `Own%`: matched code ratio (`OCode / Code`); `--json` includes both the code
  ratio (`code_self_pct`) and total-line ratio (`self_pct`).

When `--by-author` is enabled, an additional breakdown table per matched author
email is printed (`Own%` is that author's code lines divided by total code
lines).

### Flags

| Flag | Description |
| --- | --- |
| `--repo <path>` | Path to the Git repository, defaults to `.` (supports bare repositories) |
| `--ref <rev>` | Git revision to analyze (branch, tag, SHA, etc.), defaults to `HEAD` |
| `--author <pat>` | Author email pattern supporting `*`/`?` wildcards and `@domain` shorthand (repeatable, comma-separated) |
| `--authors-file <file>` | File containing one author pattern per line, `#` comments allowed (repeatable) |
| `--ignore-rev <rev>` | Revision to ignore in `git blame`, reattributing lines to previous authors (repeatable) |
| `--ignore-revs-file <file>` | Ignore-revs file passed to `git blame --ignore-revs-file` (repeatable) |
| `--no-auto-ignore-revs` | Do not auto-load `.git-blame-ignore-revs` or `git config blame.ignoreRevsFile` |
| `--exclude-commit <rev>` | Excluded commit: lines attributed to it are never counted as matched (repeatable) |
| `--exclude-commits-file <file>` | File containing excluded commits, one per line (repeatable) |
| `--include` / `--exclude <glob>` | Path allow/deny globs supporting `*`, `?`, `**`, `[...]`, `{a,b}` (repeatable) |
| `--include-from` / `--exclude-from <file>` | File containing include/exclude path globs, one per line (repeatable) |
| `--files-from <file>` | File containing exact repository-relative paths to analyze (repeatable) |
| `--include-lang` / `--exclude-lang <lang>` | Language allow/deny lists, case-insensitive (repeatable, comma-separated) |
| `--by-file` / `--by-author` | Report per-file results / append per-author breakdown |
| `--json` / `--output <path>` | Output JSON / write report to a file (defaults to `-` for stdout) |
| `--jobs <n>` | Number of parallel `git blame` workers (defaults to `min(NumCPU, 8)`) |
| `--git <path>` | Path to the `git` executable (defaults to `git`) |
| `--config <path>` / `--no-config` | Explicit config file path / disable all config file loading |
| `--no-prefilter` | Disable `git log` prefiltering and run `git blame` on all selected files |
| `--no-progress` / `--verbose` | Disable terminal progress bar / print detailed warnings to stderr |

### Configuration (XDG)

`gbc` searches the following locations in priority order and **loads only the
first existing file** (disable with `--no-config`):

1. `--config <path>`
2. `<repo>/.gbc.yaml` / `<repo>/.gbc.yml`
3. `$XDG_CONFIG_HOME/gbc/config.yaml` / `config.yml` (default `~/.config`)
4. `$XDG_CONFIG_DIRS/gbc/config.yaml` / `config.yml` (default `/etc/xdg`)

Every CLI flag can be configured in YAML using its kebab-case flag name (common
`snake_case` and plural aliases such as `authors`, `authors_file`,
`ignore_revs_file`, `exclude_commits_file`, `by_file`, and `by_author` are also
accepted). Flags passed explicitly on the command line always override config
file values.

Example (`.gbc.yaml`):

```yaml
author:
  - '@example.com'
exclude:
  - '**/tests/**'
  - '**/vendor/**'
exclude-commits-file:
  - vendor-commits.txt
```

### Speeding Up Large Repositories

For massive upstream forks such as the Linux kernel, generating a commit-graph
with changed-path Bloom filters is strongly recommended:

```bash
git commit-graph write --reachable --changed-paths
```

Without it, `gbc` prints a warning at startup and falls back to a slower mode.

## How It Works

A run proceeds in three stages:

1. **Snapshot traversal and streaming line classification**
   - Lists all regular file blobs (`100644` and `100755`) at the target commit
     with `git ls-tree -r -z --full-tree <commit>`. Because it reads directly
     from the Git object database rather than the working tree, it supports bare
     repositories and ignores uncommitted local changes.
   - Applies path filters (`--files-from`, `--include`, `--exclude`), then
     streams candidate blobs into memory over a single `git cat-file --batch`
     pipe.
   - Embeds [`boyter/scc`](https://github.com/boyter/scc)'s deterministic
     byte-level state machine for language detection, binary detection, and
     per-line `Code` / `Comment` / `Blank` classification (automatically
     skipping empty, binary, and unrecognized files), followed by
     `--include-lang` / `--exclude-lang` filtering.
2. **Fast prefiltering with `git log` and rename tracing**
   - On large repositories dominated by upstream code, running `git blame` on
     every file wastes most of its time on untouched upstream files.
   - Enabled by default (disable with `--no-prefilter`): runs
     `git log <commit> --use-mailmap --regexp-ignore-case --extended-regexp --author=<regex> --format=COMMIT:%H --name-only -z -m`
     to gather all paths modified by commits whose author matches `--author` and
     which are not in `--exclude-commit`.
   - Paths that still exist at `<commit>` go straight into the `blame` candidate
     set; paths no longer present at `<commit>` may have been deleted or
     renamed, so `gbc` traces renames forward:
     - **When a commit-graph with a `BIDX` chunk exists**: `gbc` inspects the
       `CGPH` header to verify the changed-path Bloom filter (`BIDX`) chunk is
       present, then traces missing paths in parallel via iterative
       `git rev-list -n 1 <commit> -- <path>` and `git diff-tree -r -m -M` (up
       to 20 hops) to find their final paths at `<commit>`.
     - **When no `BIDX` commit-graph is present**: computes a common-ancestor
       lower bound across matched commits with `git merge-base --octopus`,
       builds a directed rename graph in a single pass with
       `git log --diff-filter=R -M --no-merges`, and traces paths via BFS.
   - Files filtered out by prefiltering skip `git blame`, while their total line
     counts are still included in the denominator.
3. **Parallel `git blame`, ignored revisions, and excluded commits**
   - Runs `git blame --porcelain` (respecting `.mailmap`) across candidate files
     using a worker pool.
   - **Ignored revisions (`--ignore-rev` / `--ignore-revs-file`)**: merges all
     configured ignore-revs (automatically including
     `<repo>/.git-blame-ignore-revs` and `git config blame.ignoreRevsFile`
     unless disabled), resolves them to full SHAs, writes a temporary file, and
     passes it to `git blame --ignore-revs-file` so Git reattributes lines to
     earlier authors.
   - **Excluded commits (`--exclude-commit` / `--exclude-commits-file`)**:
     aligns per-line `blame` attribution with `scc`'s per-line classification;
     if a line's final commit is in the excluded set, it is never counted as
     matched regardless of author email, and is tracked separately in report
     diagnostics.

## Development Notes

### Build & Test Commands

```bash
make build
make test
make clean
```

### Writing Tests

This project **does not keep scattered Go unit tests under `internal/...`**. All
automated tests live in [`test/e2e/e2e_test.go`](test/e2e/e2e_test.go) as
**binary-level black-box end-to-end (E2E) tests**:

- **Coverage collection**: `make test` compiles an instrumented binary into
  `.test/gbc` with
  `go build -cover -coverpkg=./cmd/...,./internal/... -covermode=atomic`, runs
  `go test -v ./test/e2e/...` with `GBC_BIN` and `GOCOVERDIR=.test/covdata`, and
  converts the collected profile into `coverage.txt` via
  `go tool covdata textfmt`. Running `go test ./test/e2e/...` directly also
  works out of the box (`TestMain` builds a temporary `gbc` binary automatically
  when `GBC_BIN` is unset).
- **Conventions for adding test cases**:
  1. Add a `TestE2E...` function in `test/e2e/e2e_test.go` using `t.TempDir()`
     for an isolated temporary Git repository.
  2. Reuse the existing `gitRun`, `writeFile`, and `commitAll` helpers to build
     real Git histories (multiple authors, rename chains, `commit-graph`,
     ignored/excluded commits, binary files, etc.) instead of mocking `git`
     output.
  3. Invoke the binary via `runGbc(t, env, args...)`. Unless explicitly testing
     config loading, pass `--no-config` or override `XDG_CONFIG_HOME` /
     `XDG_CONFIG_DIRS` in `env` to isolate tests from host configuration.
  4. Prefer asserting exact counts by unmarshaling `--json` output into
     `report.Report`, and verify text tables, exit codes, and `stderr` warnings
     where relevant.

### Code Style & Contribution Guidelines

- **REUSE / SPDX headers**: every new file must include REUSE-compliant
  `SPDX-FileCopyrightText` and `SPDX-License-Identifier` headers (using
  `GPL-3.0-or-later`); files that cannot contain comments need a companion
  `.license` file (see `go.sum.license`).
- **Formatting & CI**: keep `gofmt` clean and ensure `make test` passes (CI
  checks formatting, general hygiene, and test coverage).
- **AI-assisted contributions**: if an LLM or coding assistant helped produce a
  contribution, follow the transparency rules in [`AGENTS.md`](AGENTS.md)
  (document the problem, solution, validation, and scope of AI assistance in the
  commit message, and never have an AI add `Signed-off-by`).

## License

This project is licensed under the
[GNU General Public License v3.0 or later (GPL-3.0-or-later)](LICENSE). See
[LICENSE](LICENSE) and [LICENSES/GPL-3.0-or-later.txt](LICENSES/GPL-3.0-or-later.txt)
for the full text.
