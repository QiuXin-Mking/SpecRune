<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/SpecRune/logo/main/SpecRune-E2/SVG/SpecRune-E2-Dark.svg">
    <img src="https://raw.githubusercontent.com/SpecRune/logo/main/SpecRune-E2/SVG/SpecRune-E2.svg" alt="SpecRune" width="128">
  </picture>
</p>

# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），支持 Pi、OpenCode、Claude Code、Codex、DSH 五种宿主接入（DSH 的集成装在机器级 `~/.dsh/`，不写进项目目录）。技能与宿主插件分 **global / project** 两种安装模式，同一宿主在同一台机器上二选一。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），勾选进度即真实进度 |
| 自动上下文注入 | 宿主钩子/插件拉起注入桥（Pi / OpenCode / DSH 共用 `hook-serve`，Claude Code / Codex 走专用事件适配），每轮注入开发者身份、git 状态、活跃任务、工作流阶段 |
| 注入可观测 | 每份注入落快照（含命中原因与裁剪原因），`snapshot list / show / diff` 可回放任意两轮 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 归档计时 | `task archive` 显示从创建到归档的自然耗时，以及有运行记录的 Agent 执行耗时。并行时段只算一次，数据不全会标注 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译，五个宿主各自接线 |
| [调研路由组](./docs/routing-profiles-proposal.md) | 通过 `dispatch.profile: group-1` 启用分场景并发调研和按需查漏，默认沿用宿主模型 |
| 技能与命令 | 11 个 `specrune-*` 技能（会话续接、需求收敛、实现、检查、收尾、规范维护、离线看板…），Pi / OpenCode / Claude Code 另有斜杠命令，DSH 另有无人值守驱动 |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索八家宿主（Claude Code / Codex / Devin / DSH / Grok / OpenCode / Pi / ZCode）的历史对话 |
| 健康检查 | `doctor` 校验技能 frontmatter、manifest 引用与安装物；`specs --check` 校验规格内引用 |
| 生命周期管理 | `update`（模板三向合并）、`upgrade`（自更新：独立二进制走 GitHub Release，npm 安装走 npm，再经 npx 把已装的宿主插件升到同一版本）、`uninstall`、`ablate` / `restore` |

[Agent 量化评估蓝图](./docs/agent-evaluation-blueprint.md) 提供七项指标、可复算示例和跨项目调研模板。

### 归档计时

- 普通创建及初始化派生任务的目录含独立的 `task-timing.json`。文件在创建时保存随机实例标识和精确的 UTC 创建时间，在成功移动目录后、提交和钩子前记录归档时刻。保留原任务文件日期和状态含义。归档失败不写终点。
- `elapsedMs` 包括等待、暂停及完成后到归档的时间。`activeMs` 取任务绑定期间可核验的运行时段并集，先扣除各会话明确的人工等待，再合并重叠。绑定切换切段，不按任务树累加子任务。有效零值写 0，未知为 null。部分数据以 `partial` 和 `reason` 说明。旧任务不推算起点。
- 本地 `.specrune/.runtime/task-timing/` 保存按实例分隔的绑定事件，仅含上下文键、时间和绑定状态。归档摘要不含会话身份和对话。当前只解析绑定的 Codex 本机会话及有父子证据的子线程。其他宿主、缺少日志或时间异常时不猜测。未结束轮只取可确认的活动。异步提问后的未知等待不计入确定值。
- 文本模式在原归档成功提示中展示双耗时，详细模式可解释缺失。归档 `--json` 原五键不变。附属计时异常不阻止任务归档。

## 安装

### 方式一：npm（推荐）

```bash
npm i -g specrune
specrune version
```

- `specrune` 启动器需要 **Node.js >= 18**；五个宿主插件包（`specrune-opencode` 等）需要 **>= 20**。
- 推荐全局安装（`-g`）。`npx specrune <命令>` 也可以：首次经 npx 运行时启动器会自动补装同版本的 `specrune`。项目内安装（`npm i specrune`）仍不支持。
- 五个宿主插件包不带 CLI，整台机器共用上面这一份。装插件时若机器上还没有 `specrune`，安装器会当场 `npm i -g <插件同版本>` 补上；在 CI、`--dry-run` 或没有终端的环境里不自动装，这时先手动 `npm i -g specrune`（或 npm 包里的 `specrune-<os>-<arch>` 平台包）再重跑安装。
- npm 下升级也用 `specrune upgrade`（`--check` 只报告）。宿主安装器自己没有 `upgrade`：只想重装一个宿主，就带上版本号重跑安装命令（`npx <npm 包>@<版本> install`；`<npm 包>` 见下文五宿主能力矩阵的「npm 包」列）。

### 方式二：独立二进制（GitHub Releases）

从 [Releases](https://github.com/SpecRune/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。

```bash
# Linux amd64 示例（版本号换成要下的那个）
VERSION=v0.10.0
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/checksums.txt
sha256sum -c --ignore-missing checksums.txt   # 可选：核对产物完整性
chmod +x specrune_${VERSION}_linux_amd64 && mv specrune_${VERSION}_linux_amd64 /usr/local/bin/specrune
```

这条路不分发 Node 启动器；这类安装可用 `specrune upgrade` 自更新（`--check` 只查不装）。

### 方式三：从源码构建

```bash
task build   # 产物在 bin/specrune；工具链与构建任务见 CONTRIBUTING.md
```

## 安装模式：global 与 project

技能与宿主插件支持两种安装范围：两处同时启用会让宿主每轮注入两次，技能也会在两处同名出现。

| 模式 | 适用场景 | 技能落点 | 项目里有什么 |
|---|---|---|---|
| **global**（`-g`，Codex 默认，DSH 仅此范围） | 一台机器多个项目共用 | `~/.agents/skills/`；Claude 另链 `~/.claude/skills/`，DSH 另链 `<DSH_HOME>/skills/` | 只有 `.specrune/` |
| **project**（OpenCode、Pi、Claude Code 默认） | 项目锁版本 / 全局目录不可写 | `<项目>/.agents/skills/`；Claude 另链 `<项目>/.claude/skills/` | `.specrune/`、`.agents/skills/`、宿主目录（如 `.opencode/`） |

五宿主能力矩阵（`<adapter>` 是**宿主适配器**标识，不是操作系统，也不是机器名）：

| 适配器 | npm 包 | 插件安装 | 技能 `--scope` | 说明 |
|---|---|---|---|---|
| `opencode` | `specrune-opencode` | global / project | global / project | |
| `pi` | `specrune-pi` | global / project | global / project | |
| `claude` | `specrune-claude` | global / project | global / project | 通过 `.claude/skills` 链接/副本发现技能 |
| `codex` | `specrune-codex` | global / project | global / project | [原生插件](plugins/codex/README.md) 默认管理三个 Hooks，技能和子代理全局安装。安装后在 Codex 的 `/hooks` 审阅并信任 |
| `dsh` | `specrune-dsh-host` | 仅 global | 仅 global | 插件与技能传 project 都会纠正为 global 并提示 |

首选的安装命令是 `npx <npm 包> install`（可带 `@<版本>`），安装器不进 npm 全局；事后的状态与卸载同样经 npx 取用（`npx <npm 包> status`、`npx <npm 包> uninstall`）。想把安装器常驻时，`npm i -g <npm 包> && <安装器> install` 是等价做法。DSH 是例外：它是标准组合包，在 DSH 的 Plugins 页安装/更新/卸载（或 `dsh plugin --profile <profile> add specrune-dsh-host`），不走 npx 安装器。

`specrune-windows` / `specrune-windows-amd64` 之类是 npm 按平台装的**二进制包**，不是安装器；安装器永远是 `specrune-<adapter>`。

`specrune-dsh-host` 还带一个 DSH 工作区面板（`./panel` 子路径 + `./client`）：任务看板、任务详情（产物/上下文/调研）、项目接入（初始化/导入/克隆/新建/登记）与 worktree 管理。面板与宿主桥同一个包（不是独立 npm 包），随标准组合包经由 DSH 插件管理器一起安装，不需要单独安装。

### project 模式

```bash
cd <项目>
npx specrune-opencode install --developer 你的名字
```

OpenCode 安装器默认按 project 安装并自动完成初始化。安装后项目里会有 `.specrune/`、`.agents/skills/` 与宿主目录。

升级时安装器只覆盖「上次由本工具写入且没被改过」的文件；内容对不上的文件默认
保留，并在结果里列出来。确认不需要这些内容后加 `--force`，覆盖前会把原文件
备份为 `<文件名>.bak`。

### global 模式（`-g`）

```bash
npm i -g specrune
specrune init --developer 你的名字   # global 安装不创建项目核心，按项目手动 init
npx specrune-opencode install -g   # -g 等价 --scope global
```

第一行的 `specrune` 是**整机唯一一份**，五个宿主共用它；`specrune-opencode`
之类的插件包只放宿主 glue 与安装器。

`-g` 只装全局插件与全局技能，不创建 `.specrune/`。其他宿主同理：
`npx specrune-pi install -g`、`npx specrune-claude install -g`、`npx specrune-codex install -g`。DSH 是标准组合包，在 DSH 的 Plugins 页安装（或 `dsh plugin --profile <profile> add specrune-dsh-host`，只有 global）。

首次运行 `npx specrune-codex install` 时，Codex 默认使用原生插件管理 Hooks，需要支持本地插件市场的 Codex CLI。
已有安装沿用原方式。需要直接写入 `hooks.json` 时，全局安装用 `install -g --hooks file`，项目安装用 `install --scope project`。
切换前先[卸载原有安装](plugins/codex/README.md#切换安装方式)，避免重复注入。

## 快速开始

```bash
# 建任务并绑定到当前会话
specrune task create "做某件事" --slug do-something --description "背景与目标"
specrune task start do-something
```

只想建核心、不装宿主插件（CI / core-only）时，单独运行
`specrune init --developer 你的名字`。自动注入还需要安装并启用相应宿主的 Hooks 或插件。

## 并行系统测试

Native 和 TDD 在规划时判断是否有可从运行中的系统验证的行为。在 `prd.md` 单独一行写
`System test: required`，并说明目标和授权范围。纯文档等无需系统测试的任务写
`System test: skipped`，下一行说明理由。

开发开始时，主会话并行派发独立测试子代理。它先按需求写 `system-test-cases.md`，
检查边界、异常、权限和历史数据，再为浏览器场景编写 Playwright 脚本。接口和命令行任务使用项目已有工具。
宿主无法隔离派发时，说明限制并按项目规则串行处理。目标版本就绪后，在授权范围内运行，
将结果和证据写入 `system-test-report.md`。最后由人一次审核用例、脚本和结果。
收尾技能会要求人工验收结论。直接执行 CLI 命令不会强制检查这项工作流约定。

已有项目先用原安装方式更新 CLI 和技能。自定义工作流可运行
`specrune workflow --template native --create-new`（TDD 换成 `tdd`），
对照生成的 `.specrune/workflow.md.new`，把规划、派发、收尾和对应的状态提示合入原文件。
`workflow sync` 只补缺失的状态块。详见[系统测试角色指令](./core/internal/specrune/assets/skills/specrune-before-dev/references/system-test.md)。

## 宿主内入口

11 个 `specrune-*` 技能由 `specrune skills install` 或宿主安装器安装；DSH 另有一个 `specrune-goal`（仅 DSH 可用，无人值守跑任务）。常用的几个：

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 prd / 任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-setup` / `specrune-spec-health` / `specrune-update-spec` | 项目初始化与规范建立 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、Claude Code 的斜杠命令由各插件包安装：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 的落位是 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`）。Codex 与 DSH 没有斜杠命令。命令只是用户手势，路由判据在技能里；模型也会按 description 自动加载技能，但 `specrune-setup` 只能由用户显式调用。

## 技能、禁用与模式切换

技能由 CLI 统一分发，宿主安装器只调用 `specrune skills`：

```bash
specrune skills install --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <项目>] [--json]
specrune skills migrate --scope global|project [--dir <项目>] [--dry-run] [--force] [--json]
```

- 项目与全局两处同时存在时，`init` / `update` 只提示迁移，不自动搬。

global ↔ project 切换流程（以 OpenCode 为例）：

```bash
specrune-opencode uninstall --scope global
specrune skills remove --adapter opencode --scope global
cd <项目>
specrune-opencode install --scope project   # 缺 .specrune/ 会自动 init
```

### 按项目禁用

项目根放一个空文件 `.specrune-disabled` 即可关闭该项目的自动注入与宿主插件，删除即恢复。

### 旧技能副本清理

旧版 init 可能在项目里留下 `.claude/skills/specrune-spec-bootstrap` 与 `.pi/skills/specrune-spec-bootstrap`（现名 `specrune-setup`）。被改过的副本会保留，确认不再需要后手工删除。

## 常用命令

`specrune help` 是完整入口（含「我想做 X → 用哪条命令」速查表）。常用的几条：

| 命令 | 作用 |
| --- | --- |
| `specrune init` | 只建立 `.specrune/`（宿主插件与技能由 `skills` / 插件安装器管理） |
| `specrune skills <install\|remove\|status\|migrate>` | 安装 / 移除 / 检查 / 切换技能 scope |
| `specrune task <create\|start\|current\|finish\|archive>` | 任务全生命周期（另有 `list` / `show` / `next`） |
| `specrune context [--mode]` | 输出会话上下文（default / stable / volatile / phase …） |
| `specrune context compile --role <implement\|check\|research>` | 编译子代理上下文 |
| `specrune specs --check` | 校验规格内引用（可接 CI） |
| `specrune workflow [--template <native\|tdd>]` / `workflow sync` | 查看 / 切换工作流模板；补齐旧 workflow.md 的缺失状态块 |
| `specrune snapshot <list\|show\|diff>` | 注入快照回放 |
| `specrune session record` / `session log` / `mem search` | 记录、回看与检索会话 |
| `specrune import [--restore]` | 迁移存量项目（先备份，可回退） |
| `specrune doctor` | 研究与技能健康检查 |
| `specrune update` / `upgrade` / `uninstall` | 模板更新 / 自更新 / 卸载 |

## 参与开发

开发环境、仓库布局、PR 门禁与发版流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

[MIT + No Capture License (MITNC-1.1)](LICENSE)，SPDX：`LicenseRef-MITNC-1.1`。这是 source-available 许可，不是 OSI 开源许可（`NC` 指 No Capture）；许可正文与适用条件见 [LICENSE](LICENSE)，上游模板见 <https://github.com/the-shop/mitnc>。
