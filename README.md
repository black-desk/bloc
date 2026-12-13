<!--
SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>

SPDX-License-Identifier: GPL-3.0-or-later
-->

# bloc

[![checks][badge-shields-io-checks]][actions]
[![commit activity][badge-shields-io-commit-activity]][commits]
[![release date][badge-shields-io-release-date]][releases]

[badge-shields-io-checks]:
  https://img.shields.io/github/check-runs/black-desk/bloc/master
[actions]: https://github.com/black-desk/bloc/actions
[badge-shields-io-commit-activity]:
  https://img.shields.io/github/commit-activity/w/black-desk/bloc/master
[commits]: https://github.com/black-desk/bloc/commits/master
[badge-shields-io-release-date]:
  https://img.shields.io/github/release-date/black-desk/bloc
[releases]: https://github.com/black-desk/bloc/releases

en | [zh_CN](README.zh_CN.md)

`bloc` (blame + LOC) counts **in-house / author-attributed lines of code** in a
Git repository, reporting total and matched **Code / Comment / Blank** lines by
language, by file, and by author.

## How It Works

- **Line classification**: embeds [`scc`](https://github.com/boyter/scc)'s
  deterministic byte-level state machine for language detection and per-line
  `Code` / `Comment` / `Blank` classification, streaming blobs directly from
  `git cat-file --batch` in memory.
- **Attribution**: runs `git blame --porcelain` per candidate file (respecting
  `.mailmap`), matching each line's author email against `--author` patterns
  (exact email, `*`/`?` globs, or `@domain` shorthand).
- **Fast prefiltering**: uses `git log --use-mailmap --author=...` plus rename
  tracking (automatically leveraging `--changed-paths` commit-graph Bloom
  filters when available) so large upstream forks like the Linux kernel finish
  in seconds.

## Ignoring & Excluding Commits

Both mechanisms can be used together:

1. **Ignore formatting commits (`--ignore-rev` / `--ignore-revs-file`)**:
   passed to `git blame --ignore-revs-file` to reattribute modified lines to
   previous authors. Automatically loads `.git-blame-ignore-revs` and
   `git config blame.ignoreRevsFile` unless `--no-auto-ignore-revs` is set.
2. **Exclude commits (`--exclude-commit` / `--exclude-commits-file`)**:
   lines attributed to these commits are never counted as matched, regardless of
   author email (useful for vendor/upstream imports committed by employees).

## Build & Test

Runtime dependency: **`git` only**.

```bash
make build
make test
```

## Usage

```bash
# Match personal emails or domain wildcards
bloc --author me@black-desk.cn --author '@corp.com'

# Ignore formatting commits and exclude vendor import commits
bloc --author '@corp.com' \
  --ignore-revs-file .git-blame-ignore-revs \
  --exclude-commits-file vendor-commits.txt

# Per-file & per-author JSON output with glob filters
bloc --author '@corp.com' \
  --include 'src/**/*.{c,h,go}' \
  --exclude '**/vendor/**' \
  --by-file --by-author --json
```

## Configuration (XDG)

`bloc` loads the first existing configuration file in priority order (disable
with `--no-config`):

1. `--config <path>`
2. `<repo>/.bloc.yaml`, `<repo>/.bloc.yml`
3. `$XDG_CONFIG_HOME/bloc/config.yaml`, `config.yml` (default `~/.config`)
4. `$XDG_CONFIG_DIRS/bloc/config.yaml`, `config.yml` (default `/etc/xdg`)

## License

[GPL-3.0-or-later](LICENSE)
