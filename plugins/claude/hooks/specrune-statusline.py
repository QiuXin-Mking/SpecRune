#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
SpecRune StatusLine — Claude Code 状态栏脚本。

沿用 Trellis 时代 statusline.py 的输出形态，数据源换成 SpecRune：

  - 开发者     : <repo>/.specrune/.developer（name=<名字>）
  - 当前任务   : <repo>/.specrune/.runtime/sessions/claude_<session_id>.json
                 的 current_task（回落 <repo>/.specrune/.current-task 指针）
  - 任务计数   : <repo>/.specrune/tasks/*/task.json（排除 archive）

从 Claude Code 的 statusLine stdin JSON 读会话数据，输出 1~2 行：

  有任务绑定:  [P2] 任务标题 (状态)
              模型 · ctx 42% · 分支 · 时长 · 开发者 · 7 task(s) · 5h 12%
  无任务:      只有信息行

COLUMNS（Claude Code v2.1.153+ 注入）不足以放下信息行时，额度段用显式
"\\n" 换到第二行——Claude Code 只按 "\\n" 计算状态栏高度，视觉折行会错位。

调试：设置 SPECRUNE_STATUSLINE_DEBUG=1 后，每次调用追加一行到
~/.claude/statusline-debug.log，并把最近一次 stdin 原文写到
~/.claude/statusline-last-input.json。默认不落盘。
"""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path

# Hook hosts send UTF-8 JSON regardless of the process locale.
_stdin_reconfigure = getattr(sys.stdin, "reconfigure", None)
if callable(_stdin_reconfigure):
    try:
        _stdin_reconfigure(encoding="utf-8-sig", errors="replace")
    except (OSError, ValueError):
        pass

# Windows Python defaults to GBK encoding, which corrupts UTF-8 characters
# like the middle dot (·). Wrap stdout/stderr with UTF-8.
if sys.platform == "win32":
    for stream in (sys.stdout, sys.stderr):
        reconfigure = getattr(stream, "reconfigure", None)
        if callable(reconfigure):
            # newline="\n": text-mode stdout on Windows turns "\n" into
            # "\r\n"; the stray "\r" makes Claude Code's status bar blank.
            reconfigure(encoding="utf-8", errors="replace", newline="\n")


def _read_text(path: Path) -> str:
    try:
        return path.read_text(encoding="utf-8").strip()
    except (FileNotFoundError, PermissionError, OSError):
        return ""


def _read_json(path: Path) -> dict:
    text = _read_text(path)
    if not text:
        return {}
    try:
        return json.loads(text)
    except (json.JSONDecodeError, ValueError):
        return {}


def _find_specrune_dir() -> Path | None:
    """从 CLAUDE_PROJECT_DIR / 当前目录向上找 .specrune/。"""
    start = os.environ.get("CLAUDE_PROJECT_DIR") or os.getcwd()
    current = Path(start).resolve()
    for parent in [current, *current.parents]:
        candidate = parent / ".specrune"
        if candidate.is_dir():
            return candidate
    return None


def _resolve_task_dir(specrune_dir: Path, task_ref: str) -> Path:
    """把 SpecRune 状态里的任务引用解析成任务目录。"""
    normalized = task_ref.strip().replace("\\", "/")
    while normalized.startswith("./"):
        normalized = normalized[2:]
    path_obj = Path(normalized)
    if path_obj.is_absolute():
        return path_obj
    root = specrune_dir.parent
    if normalized.startswith(".specrune/"):
        return root / path_obj
    if normalized.startswith("tasks/"):
        return specrune_dir / path_obj
    return specrune_dir / "tasks" / path_obj


def _task_ref_from_pointer(specrune_dir: Path) -> str:
    """读 .specrune/.current-task 指针（纯文本或 JSON）。"""
    pointer = specrune_dir / ".current-task"
    text = _read_text(pointer).lstrip("﻿")
    if not text:
        return ""
    if text.startswith("{"):
        data = _read_json(pointer)
        for key in ("current_task", "task", "taskRef", "taskPath", "path"):
            value = data.get(key)
            if isinstance(value, str) and value.strip():
                return value.strip()
        return ""
    return text.splitlines()[0].strip()


def _task_ref_for_session(specrune_dir: Path, cc_data: dict) -> str:
    """从 SpecRune 的会话绑定文件解析当前任务。"""
    session_id = cc_data.get("session_id") or ""
    if session_id:
        state = _read_json(
            specrune_dir / ".runtime" / "sessions" / f"claude_{session_id}.json"
        )
        value = state.get("current_task")
        if isinstance(value, str) and value.strip():
            return value.strip()
    # 回落：机器本地指针（会话状态缺失时使用）。
    return _task_ref_from_pointer(specrune_dir)


def _get_current_task(specrune_dir: Path, cc_data: dict) -> dict | None:
    """读任务标题/状态/优先级，供状态栏首行显示。"""
    task_ref = _task_ref_for_session(specrune_dir, cc_data)
    if not task_ref:
        return None
    task_path = _resolve_task_dir(specrune_dir, task_ref)
    task_data = _read_json(task_path / "task.json")
    if not task_data:
        return None
    return {
        "title": task_data.get("title") or task_data.get("name") or task_path.name,
        "status": task_data.get("status", "unknown"),
        "priority": task_data.get("priority") or "P?",
    }


def _count_active_tasks(specrune_dir: Path) -> int:
    """统计未归档、且带合法 task.json 的任务目录。"""
    tasks_dir = specrune_dir / "tasks"
    if not tasks_dir.is_dir():
        return 0
    count = 0
    for d in tasks_dir.iterdir():
        if d.is_dir() and d.name != "archive" and (d / "task.json").is_file():
            count += 1
    return count


def _get_developer(specrune_dir: Path) -> str:
    content = _read_text(specrune_dir / ".developer")
    if not content:
        return ""
    for line in content.splitlines():
        if line.startswith("name="):
            return line[5:].strip()
    return content.splitlines()[0].strip()


def _get_git_branch() -> str:
    try:
        result = subprocess.run(
            ["git", "branch", "--show-current"],
            capture_output=True, text=True, timeout=3,
        )
        return result.stdout.strip() if result.returncode == 0 else ""
    except (FileNotFoundError, subprocess.TimeoutExpired):
        return ""


def _format_ctx_size(size: int) -> str:
    if size >= 1_000_000:
        return f"{size // 1_000_000}M"
    if size >= 1_000:
        return f"{size // 1_000}K"
    return str(size)


def _format_duration(ms: int) -> str:
    secs = ms // 1000
    hours, remainder = divmod(secs, 3600)
    mins = remainder // 60
    if hours > 0:
        return f"{hours}h{mins}m"
    return f"{mins}m"


def _format_remaining(secs: int) -> str:
    if secs <= 0:
        return ""
    days, remainder = divmod(secs, 86400)
    hours, remainder = divmod(remainder, 3600)
    mins = remainder // 60
    if days > 0:
        return f"{days}d{hours}h"
    if hours > 0:
        return f"{hours}h{mins}m"
    return f"{mins}m"


def _parse_resets_at(value: object) -> int:
    """`resets_at` 可能是 epoch 秒（int/float 或字符串）或 ISO-8601。
    返回 epoch 秒；缺失/无法解析返回 0（此时不显示倒计时）。"""
    if isinstance(value, (int, float)):
        return int(value)
    if isinstance(value, str) and value:
        try:
            return int(float(value))
        except ValueError:
            pass
        try:
            parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
            return int(parsed.timestamp())
        except ValueError:
            pass
    return 0


def _rate_limit_part(label: str, window: dict, now: int) -> str:
    try:
        pct = int(float(window.get("used_percentage")))  # pyright: ignore[reportArgumentType]
    except (TypeError, ValueError):
        return ""
    part = f"{label} {pct}%"
    remaining = _format_remaining(_parse_resets_at(window.get("resets_at")) - now)
    if remaining:
        part += f" \033[90m(reset {remaining})\033[0m"
    return part


_ANSI_RE = re.compile(r"\x1b\[[0-9;]*m")


def _visible_len(s: str) -> int:
    """去掉 ANSI 转义序列后的显示宽度（字符数）。"""
    return len(_ANSI_RE.sub("", s))


def _terminal_width() -> int | None:
    """从 COLUMNS 环境变量读终端宽度；缺失或非法返回 None。"""
    try:
        width = int(os.environ.get("COLUMNS", ""))
    except ValueError:
        return None
    return width if width > 0 else None


def _context_percentage(cc_data: dict) -> int | None:
    """上下文占用百分比：优先 used_percentage，其次按 token 数推算。"""
    window = cc_data.get("context_window") or {}
    try:
        return int(float(window.get("used_percentage")))
    except (TypeError, ValueError):
        pass
    try:
        size = int(window.get("context_window_size") or 0)
        used = int(window.get("total_input_tokens") or 0) + int(
            window.get("total_output_tokens") or 0
        )
        if size > 0 and used > 0:
            return min(100, round(used * 100 / size))
    except (TypeError, ValueError):
        pass
    return None


_DEBUG_DIR = Path.home() / ".claude"
_DEBUG_LOG = _DEBUG_DIR / "statusline-debug.log"
_DEBUG_INPUT = _DEBUG_DIR / "statusline-last-input.json"
_DEBUG_LOG_MAX = 1_000_000


def _debug_log(raw: str, cc_data: dict) -> None:
    """本地调试：SPECRUNE_STATUSLINE_DEBUG=1 时每次调用记一行。永不抛错。"""
    if os.environ.get("SPECRUNE_STATUSLINE_DEBUG") not in ("1", "true", "yes"):
        return
    try:
        if _DEBUG_LOG.exists() and _DEBUG_LOG.stat().st_size > _DEBUG_LOG_MAX:
            _DEBUG_LOG.replace(_DEBUG_LOG.with_suffix(".log.1"))
        rl = cc_data.get("rate_limits") or {}
        fh = (rl.get("five_hour") or {}).get("used_percentage")
        sd = (rl.get("seven_day") or {}).get("used_percentage")
        line = (
            f"{datetime.now().isoformat(timespec='seconds')}"
            f" session={cc_data.get('session_id', '?')}"
            f" cwd={os.getcwd()} cols={os.environ.get('COLUMNS')}"
            f" rate_limits={'yes' if rl else 'no'} 5h={fh} 7d={sd}"
        )
        _DEBUG_LOG.parent.mkdir(parents=True, exist_ok=True)
        with open(_DEBUG_LOG, "a", encoding="utf-8") as f:
            f.write(line + "\n")
        _DEBUG_INPUT.write_text(raw, encoding="utf-8")
    except Exception:
        pass


def main() -> None:
    raw = sys.stdin.read()
    try:
        cc_data = json.loads(raw)
    except (json.JSONDecodeError, ValueError):
        cc_data = {}
    _debug_log(raw, cc_data)

    specrune_dir = _find_specrune_dir()
    SEP = " \033[90m·\033[0m "

    # --- SpecRune data ---
    task = _get_current_task(specrune_dir, cc_data) if specrune_dir else None
    dev = _get_developer(specrune_dir) if specrune_dir else ""
    task_count = _count_active_tasks(specrune_dir) if specrune_dir else 0

    # --- CC session data ---
    model = cc_data.get("model", {}).get("display_name", "?")
    ctx_pct = _context_percentage(cc_data)
    ctx_size = _format_ctx_size(
        cc_data.get("context_window", {}).get("context_window_size") or 0
    )
    duration = _format_duration(cc_data.get("cost", {}).get("total_duration_ms") or 0)
    branch = _get_git_branch()

    # Avoid "Opus 4.6 (1M context) (1M)"
    if re.search(r"\d+[KMG]\b", model, re.IGNORECASE):
        model_label = model
    else:
        model_label = f"{model} ({ctx_size})"

    parts = [model_label]
    if ctx_pct is not None:
        if ctx_pct >= 90:
            ctx_color = "\033[31m"
        elif ctx_pct >= 70:
            ctx_color = "\033[33m"
        else:
            ctx_color = "\033[32m"
        parts.append(f"ctx {ctx_color}{ctx_pct}%\033[0m")
    if branch:
        parts.append(f"\033[35m{branch}\033[0m")
    parts.append(duration)
    if dev:
        parts.append(f"\033[32m{dev}\033[0m")
    if task_count:
        parts.append(f"{task_count} task(s)")

    now = int(time.time())
    rate_limits = cc_data.get("rate_limits", {})
    rate_parts: list[str] = []
    for label, key in (("5h", "five_hour"), ("7d", "seven_day")):
        part = _rate_limit_part(label, rate_limits.get(key) or {}, now)
        if part:
            rate_parts.append(part)

    info_line = SEP.join(parts + rate_parts)

    # 首行：有任务绑定才显示
    if task:
        print(
            f"\033[36m[{task['priority']}]\033[0m {task['title']}"
            f" \033[33m({task['status']})\033[0m"
        )

    # Claude Code 的状态栏高度只按 "\n" 计；视觉折行会错位。宿主给了宽度
    # 且放不下时，把额度段用显式 "\n" 换到下一行。
    width = _terminal_width()
    if width is not None and rate_parts and _visible_len(info_line) > width:
        print(SEP.join(parts))
        print(SEP.join(rate_parts))
    else:
        print(info_line)


if __name__ == "__main__":
    main()
