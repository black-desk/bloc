# bloc

`bloc`（blame + scc）用于统计 Git 仓库中的**自研代码行数**，按语言或按文件输出总计与自研的 **空白行（Blank）/ 注释行（Comment）/ 代码行（Code）**。

## 自研口径

- 文件类型识别与逐行空白行 / 注释行 / 代码行判定直接内置 `scc`（`github.com/boyter/scc/v3/processor`）的确定性有限状态机，无启发式对齐、无需物化临时目录。
- 对每一行执行 `git blame --porcelain`，取 author email（遵循仓库 `.mailmap`）；匹配任一目标邮箱模式即计为自研（支持精确邮箱、`*`/`?` 通配符，以及 `@corp.com` 简写）。

## 两种排除/忽略机制（可同时使用）

1. **忽略格式化等 commit（`--ignore-rev` / `--ignore-revs-file`）**
   - 传给 `git blame --ignore-revs-file`，将修改行回溯归属到上一个修改者。
   - 默认自动加载仓库根目录 `.git-blame-ignore-revs` 及 `git config blame.ignoreRevsFile`（可用 `--no-auto-ignore-revs` 关闭）。
   - **初始提交 / 新增行限制**：`git blame` 无法将 root commit 或被忽略 commit 新增的行回溯到更早提交，这些行仍归属该 commit。`bloc` 会在报告中提示 `ignored_revision_lines` 数量；若需排除初始导入提交，请使用 `--exclude-commit`。
2. **排除指定 commit（`--exclude-commit` / `--exclude-commits-file`）**
   - 适用于以公司员工身份提交、但实际为开源组件引入或上游同步的 commit。
   - 凡 blame 归属到这些 commit 的行，无论 author email 是否匹配目标域名，均不计为自研。

## 环境要求与部署

- 运行时依赖：**仅 `git`**（无需安装 `cloc` 或 Perl）。
- 编译为单文件静态二进制：

```bash
make build
```

## 用法示例

```bash
# 精确匹配个人邮箱或通配符匹配域名
./bloc --author me@black-desk.cn --author '*@corp.com'

# 忽略格式化 commit + 排除员工提交的上游/开源引入 commit
./bloc --author '@corp.com' \
  --ignore-revs-file .git-blame-ignore-revs \
  --exclude-commits-file vendor-commits.txt

# 关闭 git log 预筛（全量 blame 对照）
./bloc --author '@corp.com' --no-prefilter

# 文件黑白名单、按文件/按作者输出 JSON
./bloc --author '@corp.com' \
  --include 'src/**/*.{c,h,go}' \
  --exclude '**/vendor/**' \
  --by-file --by-author --json
```

支持配置文件，按以下优先级查找并仅加载第一个存在的文件（可用 `--no-config` 禁用）：
1. `--config <path>`
2. `<repo>/.bloc.yaml` / `<repo>/.bloc.yml`
3. `$XDG_CONFIG_HOME/bloc/config.yaml` / `config.yml`（默认 `~/.config`）
4. `$XDG_CONFIG_DIRS/bloc/config.yaml` / `config.yml`（默认 `/etc/xdg`，按列表从左到右优先）
