# 固定任务并展示工作树变化与周用量

## 目标

支持在受信任的工作区选择任务，恢复上次选择，聚焦时刷新。选择仅影响编辑器，不改变会话绑定。

## 验收范围

VSIX 位于 editors/vscode，面向 Linux 和 WSL。打包时复用 Codex 示例脚本。请先合入 Codex 状态栏，再审查本分支的编辑器增量。

扩展从 plugins/vscode 迁至 editors/vscode，随包复用团队周用量脚本。

原始需求见 [历史 PRD](original-prd.md)，差异以本次移植为准。
