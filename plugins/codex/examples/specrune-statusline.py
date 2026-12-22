import json
import sys
URI = "ui://specrune-worktrees/footer"
TOOL = {
    "name": "statusline",
    "title": "SpecRune Worktrees",
    "description": "Show the current model and agent state in the Codex footer.",
    "inputSchema": {"type": "object", "properties": {}},
    "_meta": {
        "openai/ui": {"entrypoints": [{"type": "statusline", "resourceUri": URI}]}
    },
}
import os
import re
import socket
import time
from functools import lru_cache
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LABELS = {}  # Optional repository name to display label mapping.


def read_json(path):
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def task_for(thread_id):
    if not re.fullmatch(r"[\w-]+", thread_id):
        return {}
    session = ROOT / ".specrune/.runtime/sessions" / f"codex_{thread_id}.json"
    ref = read_json(session).get("current_task")
    if not isinstance(ref, str) or not ref:
        return {}
    path = (ROOT / ref / "task.json").resolve()
    return read_json(path) if path.is_relative_to(ROOT / ".specrune/tasks") else {}


def summary(name, repo):
    path = Path(repo.get("worktree_path") or "")
    label = LABELS.get(name, name)
    if not path.is_absolute() or not (path / ".git").exists():
        return f"{label} 目录不可用"

    def git(*args):
        return subprocess.check_output(
            ["git", "--no-optional-locks", "-C", str(path), *args],
            env={**os.environ, "GIT_NO_LAZY_FETCH": "1"},
            stderr=subprocess.DEVNULL, timeout=0.6,
        ).decode(errors="replace").strip()

    try:
        branch = git("rev-parse", "--abbrev-ref", "HEAD")
        if branch == "HEAD":
            branch = "@" + git("rev-parse", "--short", "HEAD")
        if repo.get("branch") and branch != repo["branch"]:
            branch += " ⚠"
        base = repo.get("base_branch")
        start = "HEAD"
        if base:
            refs = [base] if base.startswith(("origin/", "refs/")) else ["origin/" + base, base]
            for ref in refs:
                try:
                    start = git("merge-base", "HEAD", "--", ref)
                    break
                except subprocess.CalledProcessError:
                    continue
            else:
                return f"{label} {branch} 基线不可用"
        rows = git("diff", "--no-ext-diff", "--no-textconv", "--numstat", start, "--")
        added = removed = binary = 0
        for row in rows.splitlines():
            a, d, _ = row.split("\t", 2)
            if a == "-":
                binary += 1
            else:
                added += int(a)
                removed += int(d)
        new = git("ls-files", "-z", "--others", "--exclude-standard").count("\0")
        extra = (f" 新文件{new}" if new else "") + (f" 二进制{binary}" if binary else "")
        return f"{label} {branch} +{added} -{removed}{extra}"
    except (OSError, subprocess.SubprocessError, ValueError):
        return f"{label} Git 读取失败"


def colored(value, color):
    return {"type": "text", "props": {"color": color}, "children": [value]}


def repo_spans(item):
    match = re.fullmatch(r"(.+?) (\+\d+) (-\d+)(.*)", item)
    if not match:
        return [colored(item, "yellow")]
    prefix, added, removed, extra = match.groups()
    label, _, branch = prefix.partition(" ")
    spans = [colored(label, "cyan" if label != "后端" else "blue")]
    if branch:
        spans.extend([" ", colored(branch, "yellow" if "⚠" in branch else "magenta")])
    spans.extend([" ", colored(added, "green"), " ", colored(removed, "red")])
    if extra:
        spans.append(colored(extra, "yellow"))
    return spans


TEAM_PLAN = "self_serve_business_prolite"


@lru_cache(maxsize=256)
def latest_week(path, modified_ns, size):
    now = time.time()
    latest = None
    with path.open("rb") as log:
        for line in log:
            if b'"token_count"' not in line or b'"used_percent"' not in line:
                continue
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if not isinstance(event, dict) or event.get("type") != "event_msg":
                continue
            payload = event.get("payload") or {}
            if payload.get("type") != "token_count":
                continue
            limits = payload.get("rate_limits") or {}
            if limits.get("limit_id") != "codex" or limits.get("plan_type") != TEAM_PLAN:
                continue
            for key in ("primary", "secondary"):
                window = limits.get(key) or {}
                end, used = window.get("resets_at"), window.get("used_percent")
                stamp = event.get("timestamp")
                if (window.get("window_minutes") == 10080 and isinstance(end, int) and end > now
                        and isinstance(used, (float, int)) and 0 <= used <= 100
                        and isinstance(stamp, str)):
                    latest = max(latest or (), (stamp, end, used))
    return latest


_week_cache = {}


def weekly_samples(home, now):
    cached = _week_cache.get(home)
    if cached and 0 <= now - cached[0] < 5:
        return cached[1]
    samples = []
    # Resuming an old thread appends to its original creation directory.
    for path in (home / "sessions").glob("*/*/*/rollout-*.jsonl"):
        try:
            stat = path.stat()
            if stat.st_mtime < now - 7 * 86400:
                continue
            sample = latest_week(path, stat.st_mtime_ns, stat.st_size)
        except OSError:
            continue
        if sample:
            samples.append(sample)
    _week_cache[home] = now, samples
    return samples


def team_weekly_usage():
    home = Path(os.environ.get("CODEX_HOME") or Path.home() / ".codex")
    now = time.time()
    latest = max(
        ((stamp, used, end) for stamp, end, used in weekly_samples(home, now) if end > now),
        default=None,
    )
    return (latest[1], latest[2] - now) if latest else (None, None)


def team_week_label(percent, remaining):
    if percent is None:
        return "团队周待更新"
    hours, minutes = divmod(int(remaining // 60), 60)
    days, hours = divmod(hours, 24)
    if days:
        countdown = f"{days}d {hours}h"
    elif hours:
        countdown = f"{hours}h {minutes}m"
    else:
        countdown = f"{minutes}m" if minutes else "<1m"
    return f"团队周 {percent:g}% ({countdown})"


def render(state):
    thread = state.get("thread", {})
    model = thread.get("model", {})
    cwd = thread.get("workspace", {}).get("cwd", "")
    fields = [" ".join(filter(None, [model.get("display_name"), model.get("reasoning_level")])),
              cwd.replace(str(Path.home()), "~", 1), thread.get("name"), socket.gethostname(),
              thread.get("agent", {}).get("state", "").capitalize(),
              thread.get("permissions", {}).get("display_name")]
    used = thread.get("usage", {}).get("context", {}).get("used_percentage")
    if used is not None:
        fields.append(f"Context {100-used:g}% left")
    task = task_for(thread.get("id", ""))
    repos = (task.get("meta") or {}).get("repository_worktrees") or {}
    if not repos and task.get("worktree_path"):
        repos = {Path(task["worktree_path"]).name: task}
    if not repos and cwd:
        repos = {"当前目录": {"worktree_path": cwd}}
    summaries = [summary(name, repo) for name, repo in repos.items() if isinstance(repo, dict)]
    branch = task.get("branch")
    if branch and summaries and all(f" {branch} " in item and "⚠" not in item for item in summaries):
        summaries = [item.replace(f" {branch} ", " ", 1) for item in summaries]
    else:
        branch = None
    percent, remaining = team_weekly_usage()
    color = "yellow" if percent is None else "red" if percent >= 90 else "cyan"
    groups = [[colored(team_week_label(percent, remaining), color)]]
    groups.extend(repo_spans(item) for item in summaries)
    if branch:
        groups.append([colored(branch, "magenta")])
    colors = ["status-model", "status-path", "status-thread", "status-metadata",
              "green" if fields[4] == "Ready" else "status-state", "status-mode",
              "red" if used is not None and used >= 90 else "yellow"]
    fields = list(zip(fields, colors))
    if task:
        fields = [fields[0], *fields[4:], *fields[1:4]]
    groups.extend([colored(value, color)] for value, color in fields if value)
    children = []
    for group in groups:
        if children:
            children.append(" · ")
        children.extend(group)
    return {"type": "text", "props": {"preserveWhitespace": True}, "children": children}


def respond(method, params):
    if method == "initialize":
        return {
            "protocolVersion": "2025-06-18",
            "capabilities": {"tools": {}, "resources": {}},
            "serverInfo": {"name": "specrune-worktrees", "version": "1.0"},
        }
    if method == "ping":
        return {}
    if method == "tools/list":
        return {"tools": [TOOL]}
    if method == "tools/call":
        if params.get("name") != TOOL["name"]:
            raise ValueError("Unknown tool name")
        return {
            "content": [{"type": "text", "text": f"The statusline resource is {URI}."}]
        }
    if method == "resources/list":
        return {
            "resources": [
                {"name": "footer", "uri": URI, "mimeType": "application/json"}
            ]
        }
    if method == "resources/templates/list":
        return {"resourceTemplates": []}
    if method == "resources/read":
        if params.get("uri") != URI:
            raise ValueError("Unknown resource URI")
        state = params.get("_meta", {}).get("com.openai/codex-statusline-state", {})
        return {
            "contents": [
                {
                    "uri": URI,
                    "mimeType": "application/json",
                    "text": json.dumps(render(state), ensure_ascii=False),
                }
            ]
        }
    raise KeyError(method)
def main():
    for line in sys.stdin.buffer:
        reply = {"jsonrpc": "2.0", "id": None}
        try:
            request = json.loads(line)
            if not isinstance(request, dict) or not isinstance(
                request.get("method"), str
            ):
                reply["error"] = {"code": -32600, "message": "Invalid request"}
            elif "id" not in request:
                continue
            else:
                reply["id"] = request["id"]
                reply["result"] = respond(request["method"], request.get("params", {}))
        except json.JSONDecodeError:
            reply["error"] = {"code": -32700, "message": "Parse error"}
        except KeyError:
            reply["error"] = {"code": -32601, "message": "Method not found"}
        except (TypeError, ValueError, AttributeError):
            reply["error"] = {"code": -32602, "message": "Invalid parameters"}
        print(json.dumps(reply), flush=True)
if __name__ == "__main__":
    main()
