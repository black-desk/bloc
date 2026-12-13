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

[en](README.md) | zh_CN

## 名称由来

`gbc` 是 ~~Girls Band Cry~~ **Git Blame Counter** 的缩写——顾名思义，就是一个基于
`git blame` 的代码行数统计工具。

## 功能

`gbc` 用来回答一个非常具体的问题：某个 Git 仓库里，某（些）人到底**贡献了多少行**代码。它会对目标提交快照中的代码逐行分类与归属，计算代码行数的占比。

这有什么用呢？我也不知道这有什么用。但是[一些评测](https://www.itsec.gov.cn/aqkkcp/)需要提交这种材料。

参考[两位 Linus 的对话](https://www.bilibili.com/video/BV1ueS4BUEEn/?t=2212)，我们不难注意到中国信息安全测评中心对研发能力的认识已经达到了世界领先水平：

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

主要特性：

- **灵活的作者匹配**：支持精确邮箱、`*`/`?` 通配符与 `@domain` 简写，大小写不敏感，并自动遵循仓库的 `.mailmap`。
- **忽略与排除双机制**：可同时配置 `git blame` 的**忽略提交**（将格式化、批量重排等 commit 的行回溯给前一位作者）和**排除提交**。
- **细粒度过滤**：支持路径黑白名单（gitignore 风格 glob、精确文件列表）以及语言黑白名单。
- **多维度输出**：默认输出类似 `cloc` 的按语言汇总表，支持 `--by-file`、`--by-author` 以及适合二次处理的 `--json` 输出。
- **零外置统计器依赖**：运行时**只需要 `git`**，可直接分析裸仓库或任意历史 `--ref` 快照。

## 用法

### 安装与构建

运行时依赖仅需系统已安装 `git`。从源码构建或安装：

```bash
# 本地构建（生成静态二进制 ./gbc）
make build

# 安装到 /usr/local/bin（可通过 prefix=... / DESTDIR=... 调整）
make install

# 或使用 Go 直接安装
go install github.com/black-desk/gbc/cmd/gbc@latest
```

也可以从 [Releases][releases] 下载对应平台的预编译二进制。

### 常用示例

```bash
# 精确匹配个人邮箱或按域名通配符匹配团队邮箱
gbc --author '@example.com'

# 支持 git blame 的 --ignore-revs-file 以及排除部分 commit 的功能
gbc --author '@example.com' \
  --ignore-revs-file .git-blame-ignore-revs \
  --exclude-commits-file commits.txt

# 指定路径/语言过滤，按文件和作者明细输出 JSON
gbc --author '@example.com' \
  --include 'src/**/*.{c,h,go}' \
  --exclude '**/vendor/**' \
  --include-lang C,Go \
  --by-file --by-author --json
```

### 输出说明

默认表格按语言汇总，列含义如下：

- `Code` / `Comm` / `Blank`：目标快照中的总代码行、总注释行、总空白行。
- `OCode` / `OComm` / `OBlank`：命中 `--author`（且未被 `--exclude-commit` 排除）的代码行、注释行、空白行。
- `Own%`：代码行占比（`OCode / Code`）；使用 `--json` 时会同时输出代码行占比 `code_self_pct` 与全行占比 `self_pct`。

开启 `--by-author` 后，还会追加一张按命中作者邮箱拆分的明细表（`Own%` 为该作者贡献代码行占总代码行的比例）。

### 常用参数

| 参数 | 说明 |
| --- | --- |
| `--repo <path>` | Git 仓库路径，默认当前目录 `.`（支持裸仓库） |
| `--ref <rev>` | 要统计的 Git revision（分支、tag、SHA 等），默认 `HEAD` |
| `--author <pat>` | 作者邮箱匹配模式，支持 `*`/`?` 与 `@domain` 简写（可重复、支持逗号分隔） |
| `--authors-file <file>` | 从文件读取作者模式，每行一条，支持 `#` 注释（可重复） |
| `--ignore-rev <rev>` | 在 `git blame` 中忽略的提交，行归属回溯到之前的作者（可重复） |
| `--ignore-revs-file <file>` | 传给 `git blame --ignore-revs-file` 的忽略提交列表文件（可重复） |
| `--no-auto-ignore-revs` | 禁用自动加载 `.git-blame-ignore-revs` 与 `git config blame.ignoreRevsFile` |
| `--exclude-commit <rev>` | 强制排除的提交：凡最终归属到这些提交的行一律不计数（可重复） |
| `--exclude-commits-file <file>` | 从文件读取强制排除的提交列表（可重复） |
| `--include` / `--exclude <glob>` | 文件路径白名单 / 黑名单，支持 `*`、`?`、`**`、`[...]`、`{a,b}`（可重复） |
| `--include-from` / `--exclude-from <file>` | 从文件读取路径白名单 / 黑名单 glob（可重复） |
| `--files-from <file>` | 仅统计文件中列出的精确仓库相对路径（可重复） |
| `--include-lang` / `--exclude-lang <lang>` | 语言白名单 / 黑名单，大小写不敏感（可重复、逗号分隔） |
| `--by-file` / `--by-author` | 按文件输出明细 / 追加按作者拆分表 |
| `--json` / `--output <path>` | 输出 JSON / 将报告写入指定文件（默认 `-` 输出到 stdout） |
| `--jobs <n>` | 并发执行 `git blame` 的 worker 数（默认 `min(CPU 核心数, 8)`） |
| `--git <path>` | 指定 `git` 可执行文件路径（默认 `git`） |
| `--config <path>` / `--no-config` | 指定配置文件路径 / 禁用所有配置文件加载 |
| `--no-prefilter` | 禁用 `git log` 预筛，对所有候选文件直接执行 `git blame` |
| `--no-progress` / `--verbose` | 关闭终端进度条 / 在 stderr 打印详细警告 |

### 配置文件（XDG 规范）

`gbc` 按以下优先级查找，并**仅加载第一个存在的文件**（可用 `--no-config` 关闭）：

1. `--config <path>`
2. `<repo>/.gbc.yaml` / `<repo>/.gbc.yml`
3. `$XDG_CONFIG_HOME/gbc/config.yaml` / `config.yml`（默认 `~/.config`）
4. `$XDG_CONFIG_DIRS/gbc/config.yaml` / `config.yml`（默认 `/etc/xdg`）

所有 CLI 参数均可在 YAML 中以相同的 kebab-case 名称配置（同时也兼容 `authors`、`authors_file`、`ignore_revs_file`、`exclude_commits_file`、`by_file`、`by_author` 等常见 `snake_case`/复数别名）。命令行显式传入的参数始终覆盖配置文件中的同名设置。

示例（`.gbc.yaml`）：

```yaml
author:
  - '@example.com'
exclude:
  - '**/tests/**'
  - '**/vendor/**'
exclude-commits-file:
  - vendor-commits.txt
```

### 大仓库提速建议

对于 Linux 内核级别的大型上游 fork 仓库，建议先生成包含变更路径 Bloom Filter 的 commit-graph：

```bash
git commit-graph write --reachable --changed-paths
```

否则 `gbc` 在启动时会给出提示，并回退到较慢的工作模式。

## 工作原理

一次完整的统计大致分为三个阶段：

1. **快照遍历与流式逐行分类**
   - 通过 `git ls-tree -r -z --full-tree <commit>` 枚举目标版本中的所有普通文件 blob（模式为 `100644` 或 `100755`），不读取工作区文件，因此天然支持裸仓库，也不会受未提交修改干扰。
   - 先用路径过滤器（`--files-from` / `--include` / `--exclude`）筛选，再通过单个 `git cat-file --batch` 进程把候选文件内容顺序流式读入内存。
   - 内嵌 [`boyter/scc`](https://github.com/boyter/scc) 的确定性字节级状态机进行语言识别、二进制文件检测与逐行 `Code` / `Comment` / `Blank` 分类（自动跳过空文件、二进制文件与未识别语言的文件），最后应用 `--include-lang` / `--exclude-lang` 过滤。
2. **基于 `git log` 与重命名追踪的高速预筛（Prefilter）**
   - 在上游代码占比极高的大仓库中，对所有文件逐一执行 `git blame` 会浪费大量时间在完全没有改动的上游文件上。
   - 默认开启预筛（可用 `--no-prefilter` 关闭）：执行 `git log <commit> --use-mailmap --regexp-ignore-case --extended-regexp --author=<regex> --format=COMMIT:%H --name-only -z -m`，收集所有作者命中 `--author` 且不在 `--exclude-commit` 中的提交曾改动过的路径。
   - 如果这些路径在目标 `<commit>` 中仍然存在，直接加入 `blame` 候选集；如果已经不存在，说明文件可能被删除或被重命名，进入**前向重命名追踪**：
     - **存在带 `BIDX` chunk 的 commit-graph 时**：`gbc` 直接检查 commit-graph 的 `CGPH` 头部确认包含 changed-path Bloom Filter（`BIDX`），随后并发对每个缺失路径迭代执行 `git rev-list -n 1 <commit> -- <path>` 和 `git diff-tree -r -m -M`（最多追踪 20 跳），快速定位其在目标快照中的最终路径。
     - **不存在带 `BIDX` 的 commit-graph 时**：先用 `git merge-base --octopus` 算出命中提交的公共祖先下界，再单次执行 `git log --diff-filter=R -M --no-merges` 构建重命名有向图并通过 BFS 追踪到目标快照中的路径。
   - 未命中预筛的文件跳过 `git blame`，但其总行数依然会完整计入分母。
3. **并发 `git blame`、回溯忽略与硬排除**
   - 启动 worker 池对候选文件并发运行 `git blame --porcelain`（遵循 `.mailmap`）。
   - **忽略提交（`--ignore-rev` / `--ignore-revs-file`）**：合并所有需忽略的 revision（默认同时包含 `<repo>/.git-blame-ignore-revs` 和 `git config blame.ignoreRevsFile`）并解析为完整 SHA，写入临时文件传给 `git blame --ignore-revs-file`，让 Git 自动回溯原作者。
   - **排除提交（`--exclude-commit` / `--exclude-commits-file`）**：将 `blame` 的逐行归属与 `scc` 的逐行分类按行号对齐；若某行最终归属的 commit 属于排除集合，无论 author email 是否匹配 `--author`，该行都不会计入，并在报告的诊断信息中单独计数。

## 开发注意事项

### 构建与测试命令

```bash
make build
make test
make clean
```

### 测试怎么写

本项目**不在 `internal/...` 下维护零散的 Go 单元测试**，所有自动化测试统一以**二进制级黑盒端到端（E2E）测试**的形式写在 [`test/e2e/e2e_test.go`](test/e2e/e2e_test.go) 中：

- **覆盖率采集机制**：执行 `make test` 时，`Makefile` 会先使用 `go build -cover -coverpkg=./cmd/...,./internal/... -covermode=atomic` 编译带插桩的测试二进制 `.test/gbc`，再通过 `GBC_BIN` 与 `GOCOVERDIR=.test/covdata` 环境变量运行 `go test -v ./test/e2e/...`，最后用 `go tool covdata textfmt` 生成 `coverage.txt`。直接运行 `go test ./test/e2e/...` 也能独立工作（未设置 `GBC_BIN` 时 `TestMain` 会自动在临时目录编译一份 `gbc`）。
- **编写新测试用例的约定**：
  1. 在 `test/e2e/e2e_test.go` 中新增 `TestE2E...` 函数，通过 `t.TempDir()` 创建隔离的临时 Git 仓库；
  2. 复用现有的 `gitRun`、`writeFile`、`commitAll` 辅助函数构造真实的 Git 历史（多作者、重命名链、`commit-graph`、忽略/排除提交、二进制文件等），不要 mock `git` 输出；
  3. 通过 `runGbc(t, env, args...)` 调用被测二进制；除非专门测试配置文件加载，否则传入 `--no-config` 或在 `env` 中覆盖 `XDG_CONFIG_HOME` / `XDG_CONFIG_DIRS`，避免受宿主机用户配置干扰；
  4. 优先通过 `--json` 反序列化 `report.Report` 断言精确计数，同时按需校验文本表格输出、退出码与 `stderr` 提示信息。

### 代码规范与提交要求

- **REUSE / SPDX 许可证头**：所有新增文件都需要带有符合 REUSE 规范的 `SPDX-FileCopyrightText` 与 `SPDX-License-Identifier` 头部（许可证为 `GPL-3.0-or-later`）；无法直接写注释的文件需配套 `.license` 文件（参考 `go.sum.license`）。
- **格式与 CI**：改动后请确保 `gofmt` 无差异且 `make test` 通过（CI 会自动检查格式、通用规范与测试覆盖率）。
- **AI 辅助贡献披露**：若使用 LLM/编码助手协助开发，请遵循 [`AGENTS.md`](AGENTS.md) 的透明度约定，在 commit message 中如实说明问题、方案、验证结果与 AI 辅助范围，且 AI 不得代签 `Signed-off-by`。

## 许可证

本项目采用 [GNU General Public License v3.0 or later（GPL-3.0-or-later）](LICENSE) 许可证发布，完整文本见 [LICENSE](LICENSE) 与 [LICENSES/GPL-3.0-or-later.txt](LICENSES/GPL-3.0-or-later.txt)。
