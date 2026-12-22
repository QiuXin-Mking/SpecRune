# SpecRune Status Bar

在 VS Code 底栏查看固定任务、工作树变更和 Codex 团队周用量。扩展独立安装，适用于 Linux 和 WSL。运行环境需要 VS Code 1.85 以上、Python 3.9 以上和 Git。

在 SpecRune 源码仓库根目录运行以下命令。构建脚本使用 Python 标准库，自动打包 Codex 示例中的状态读取脚本。

```bash
python3 editors/vscode/build.py specrune-statusbar.vsix
code --install-extension ./specrune-statusbar.vsix
```

使用 WSL 时，请在对应的远程窗口安装扩展。打开受信任的项目根目录，多根工作区采用第一个包含 `.specrune/tasks` 且未标记 `.specrune-disabled` 的目录。

点击底栏选择未完成的任务。选择保存在 VS Code 工作区，不改变 Codex 会话绑定。窗口重新聚焦时立即刷新，聚焦期间每 30 秒刷新一次。

扩展只统计项目目录内登记的工作树。周用量来自本机 `CODEX_HOME`（默认 `~/.codex`）下的会话日志。底栏和悬浮提示显示用量和重置倒计时，例如「团队周 32% (3d 16h)」。没有有效样本时显示「团队周待更新」。任务归档后可点击底栏重新选择。

在仓库根目录运行 `bash editors/vscode/test.sh` 可构建并解包 VSIX，使用 Node.js 模拟 VS Code 接口，在临时 Git 仓库中验证任务选择、状态恢复和刷新。
