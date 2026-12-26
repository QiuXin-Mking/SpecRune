const vscode = require('vscode');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const path = require('node:path');
const run = promisify(execFile);
const fs = require('node:fs');

exports.activate = function (context) {
  if (!vscode.workspace.isTrusted) return;
  const root = vscode.workspace.workspaceFolders?.map(folder => folder.uri.fsPath)
    .find(dir => fs.statSync(path.join(dir, '.specrune', 'tasks'), { throwIfNoEntry: false })?.isDirectory()
      && !fs.existsSync(path.join(dir, '.specrune-disabled')));
  if (!root) return;
  const bar = vscode.window.createStatusBarItem('specrune.task', vscode.StatusBarAlignment.Left, 80);
  bar.name = 'SpecRune 任务与 Codex 周用量';
  bar.command = 'specruneStatus.select';
  let pending = false;
  let disposed = false;
  let task = context.workspaceState.get('task', '');
  async function read(id) {
    const {stdout} = await run('python3', ['-I', '-B', context.asAbsolutePath('status.py'), id],
      { cwd: root, timeout: 10000 });
    return JSON.parse(stdout);
  }
  async function refresh() {
    if (pending || disposed) return;
    pending = true;
    const id = task;
    try {
      const data = await read(id);
      if (disposed || id !== task) return;
      bar.text = '$(git-branch) ' + data.text;
      bar.tooltip = data.detail + '\n点击切换任务 · 每 30 秒刷新';
    } catch {
      bar.text = '$(warning) SpecRune';
      bar.tooltip = '读取失败，请检查Python 3、扩展安装和工作区路径';
    } finally {
      pending = false;
      if (!disposed && id !== task) void refresh();
    }
  }
  const command = vscode.commands.registerCommand(bar.command, async () => {
    try {
      const choice = await vscode.window.showQuickPick(await read('--list'),
        {placeHolder:'选择固定显示的 SpecRune 任务，不改变 Codex 会话绑定'});
      if (!choice) return;
      task = choice.id;
      await context.workspaceState.update('task', task);
      await refresh();
    } catch { vscode.window.showWarningMessage('无法读取 SpecRune 任务列表'); }
  });
  bar.text = '$(sync~spin) SpecRune';
  bar.show();
  void refresh();
  const timer = setInterval(() => { if (vscode.window.state.focused) void refresh(); }, 30000);
  context.subscriptions.push(bar, command, vscode.window.onDidChangeWindowState(
    e => { if (e.focused) void refresh(); }), {dispose(){ disposed = true; clearInterval(timer); }});
};
