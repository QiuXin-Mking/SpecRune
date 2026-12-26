import json
import runpy
import sys
from pathlib import Path

root = Path.cwd()
provider = runpy.run_path(str(Path(__file__).with_name("specrune-statusline.py")))
tasks = root / ".specrune/tasks"
items = {}
for path in sorted(tasks.glob("*/task.json"), reverse=True):
    info = provider["read_json"](path)
    if info and info.get("status") not in ("completed", "canceled"):
        items[path.parent.name] = info
key = sys.argv[1]
if key == "--list":
    print(json.dumps([dict(id=k, label=v.get("title") or k, description=k)
                      for k, v in items.items()]))
    sys.exit()
task = items.get(key, {})
week = provider["team_week_label"](*provider["team_weekly_usage"]())
repos = (task.get("meta") or {}).get("repository_worktrees") or {}
if not repos and task.get("worktree_path"):
    repos = {"工作树": task}
branch = task.get("branch") or ""
rows = []
for name, repo in repos.items():
    if not isinstance(repo, dict):
        continue
    worktree = Path(repo.get("worktree_path") or "").resolve()
    if not worktree.is_relative_to(root):
        continue
    rows.append(provider["summary"](name, repo))
label = branch.removeprefix("feature/") or task.get("name") or task.get("title") or "点击选择任务"
short = [r.replace(f" {branch} ", " ", 1) if branch and "⚠" not in r else r for r in rows]
print(json.dumps(dict(text=" · ".join([label, *short, week]),
                      detail="\n".join(["固定任务 " + (task.get("title") or label), *rows, week]))))
