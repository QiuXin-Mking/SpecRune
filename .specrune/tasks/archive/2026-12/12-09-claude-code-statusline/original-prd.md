# Claude Code 状态栏脚本与安装器

## Goal

在 `specrune-claude` 安装器里集成 Claude Code 状态栏脚本，并让 `settings.json`
的 `statusLine` 随安装/卸载自动维护：

- 脚本沿用 Trellis 时代 `.claude/hooks/statusline.py` 的输出形态，数据源换成 SpecRune
- 安装器把脚本落到 `<宿主根>/hooks/specrune-statusline.py`，键级合并 `statusLine`
- 已有其它 `statusLine` 时保留用户配置并告警，不覆盖
- 同步测试、README 与任务/会话记录

## Confirmed Facts

- 2026-12-09 用户确认：本次只做 Claude Code；OpenCode 的 config schema
  （`https://opencode.ai/config.json`）没有 `statusLine` 键，自定义状态栏只能写
  TUI 插件（`prompt.footer.status` 槽位），另行提交
- 2026-12-09 用户确认：任务绑定实测写在 `.specrune/.runtime/sessions/claude_<session_id>.json`
  的 `current_task`，`.specrune/.current-task` 只是机器本地指针
- `specrune task current` 单次约 126ms，状态栏刷新路径上不调用
- `deepseek-harness` 最新 master（28849 个文件）没有可复用的 statusline；本仓历史
  也没有，Trellis 版脚本是唯一可沿用的形态
- 2026-12-15 用户确认：原 `52mzd/dsh-specrune#1` 误提到 dsh-specrune，应迁到
  `52mzd/SpecRune` 的 `plugins/claude`；PR 基于 `main`；旧 PR 关闭并删远端分支；
  已有其它 `statusLine` 时跳过并告警

## Requirements

- R1：信息行显示 模型 · ctx 占用 · 分支 · 时长 · 开发者 · 任务数；宿主提供
  `rate_limits` 时追加 5h/7d
- R2：有任务绑定时首行显示 `[优先级] 标题 (状态)`
- R3：数据只读 `.specrune` 小文件，不在状态栏路径起 `specrune` 子进程
- R4：`specrune-claude` 安装器把 `hooks/specrune-statusline.py` 作为模板文件落盘，
  并在 `settings.json` 键级合并 `statusLine.command`
- R5：卸载只移除本工具写入的 `statusLine` 与脚本；已有用户 `statusLine` 保留并告警，
  `--force` 也不覆盖
- R6：安装器测试覆盖合并、幂等、冲突保留、卸载擦除与端到端安装；README 记录用法与
  限制

## Acceptance Criteria

- [x] `node --test plugins/claude/test/package.test.mjs plugins/claude/test/install.test.mjs` 全部通过（50 项）
- [x] `node --test npm/stage.test.mjs` 全部通过（17 项，`files` 包含 `hooks`）
- [x] 脚本样例 stdin 冒烟输出含 `ctx`、`task(s)`，退出码 0
- [x] 已有用户 `statusLine` 时安装告警保留，卸载后仍保留
- [x] project / global 安装均落 `<宿主根>/hooks/specrune-statusline.py` 并写 `statusLine`
- [x] 旧 `52mzd/dsh-specrune#1` 已关闭并删除远端分支，code 仓子模块指针已恢复 master
- [ ] PR `52mzd/SpecRune#13` 合并后更新工作区 `SpecRune` checkout

## Out of Scope

- OpenCode 状态栏（需 TUI 插件）
- Windows 原生 `python` 实机验证、macOS 验证
- 接 DSH 打包链自动执行安装

## Lessons（踩坑记录）

1. 任务绑定不在 `.specrune/.current-task`：`task create/start` 写的是
   `.runtime/sessions/claude_<session_id>.json` 的 `current_task`
2. `specrune task current` 有约 126ms 启动开销，高频路径只读文件
3. Claude Code 状态栏高度只按 `\n` 计算，超宽要按 `COLUMNS` 显式换行
4. Windows 默认 GBK 输出会毁掉 `·`，text-mode 的 `\r\n` 会让状态栏空白——
   需要 `reconfigure(encoding="utf-8", newline="\n")`
5. `context_window.used_percentage` 可能缺失，老版本按 token 数兜底推算
6. OpenCode 二进制里的 Claude Code 字段是内嵌 Agent SDK 带进来的，不代表它支持
   `statusLine`
