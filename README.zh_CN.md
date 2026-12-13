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

[en](README.md) | zh_CN

`bloc`（blame + LOC）用于统计 Git 仓库中的**自研 / 指定作者代码行数**，按语言、按文件、按作者输出总计与命中的 **代码行（Code）/ 注释行（Comm）/ 空白行（Blank）**。

## 工作原理

- **逐行分类**：内置 [`scc`](https://github.com/boyter/scc) 的确定性字节级状态机进行语言识别与逐行 `Code` / `Comment` / `Blank` 分类，直接从 `git cat-file --batch` 内存流式读取。
- **行级归属**：对候选文件并发执行 `git blame --porcelain`（遵循 `.mailmap`），按 `--author` 邮箱模式匹配（支持精确邮箱、`*`/`?` 通配符以及 `@domain` 简写）。
- **高速预筛**：通过 `git log --use-mailmap --author=...` 与 rename 追踪（自动识别 `--changed-paths` commit-graph 的 `BIDX` Bloom Filter），在 Linux 内核级别的大仓库上也能在数十秒内完成统计。

## 两种排除/忽略机制（可同时使用）

1. **忽略格式化等 commit（`--ignore-rev` / `--ignore-revs-file`）**：
   传给 `git blame --ignore-revs-file`，将修改行回溯归属到上一个修改者。默认自动加载 `.git-blame-ignore-revs` 及 `git config blame.ignoreRevsFile`（可用 `--no-auto-ignore-revs` 关闭）。
2. **排除指定 commit（`--exclude-commit` / `--exclude-commits-file`）**：
   凡 blame 归属到这些 commit 的行，无论 author email 是否匹配，均不计为自研（适用于员工身份提交的开源/上游引入 commit）。

## 构建与测试

运行时依赖：**仅 `git`**。

```bash
make build
make test
```

## 用法示例

```bash
# 精确匹配个人邮箱或通配符匹配域名
bloc --author me@black-desk.cn --author '@corp.com'

# 忽略格式化 commit + 排除上游/开源引入 commit
bloc --author '@corp.com' \
  --ignore-revs-file .git-blame-ignore-revs \
  --exclude-commits-file vendor-commits.txt

# 文件黑白名单、按文件/按作者输出 JSON
bloc --author '@corp.com' \
  --include 'src/**/*.{c,h,go}' \
  --exclude '**/vendor/**' \
  --by-file --by-author --json
```

## 配置文件（XDG 规范）

按以下优先级查找并仅加载第一个存在的文件（可用 `--no-config` 禁用）：

1. `--config <path>`
2. `<repo>/.bloc.yaml` / `<repo>/.bloc.yml`
3. `$XDG_CONFIG_HOME/bloc/config.yaml` / `config.yml`（默认 `~/.config`）
4. `$XDG_CONFIG_DIRS/bloc/config.yaml` / `config.yml`（默认 `/etc/xdg`）

## 许可证

[GPL-3.0-or-later](LICENSE)
