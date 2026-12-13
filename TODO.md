<!--
SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>

SPDX-License-Identifier: GPL-3.0-or-later
-->

# TODO

## SQLite 导出（方案 B）

用于支持大仓库（如 Linux 内核 fork）的二次多维查询与跨版本/跨仓库分析，继续保持 `git log` 预筛的高速特性与纯静态单文件部署（预计使用纯 Go 驱动 `modernc.org/sqlite`）。

### 预期表结构（归一化，Linux 全仓体量约 25~40 MB/快照）
- `runs`: `id, repo, ref, commit_sha, created_at, authors_pattern, ...`
- `authors`: `id, email`
- `files`: `id, run_id, path, language, code, comment, blank`（覆盖全仓所有被统计文件，作为分母）
- `matched_lines`: `file_id, line_no, author_id, commit_sha, kind`（仅记录命中 `--author` 且未被 `--exclude-commit` 排除的行；`kind` ∈ `{blank, comment, code}`）

### 待确认细节
- CLI 参数形式（如 `--sqlite <path>`，支持多次运行追加到同一个 DB）
- 是否需要按需记录 `excluded` / `ignored` 标记
