import json
import os
import runpy
import subprocess
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import patch


class StatuslineTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        env = patch.dict(os.environ, CODEX_HOME=temp.name)
        env.start()
        self.addCleanup(env.stop)
        self.respond = runpy.run_path(str(Path(__file__).with_name("specrune-statusline.py")))["respond"]
        self.respond.__globals__["ROOT"] = self.root

    def footer(self, **thread):
        result = self.respond("resources/read", {
            "uri": "ui://specrune-worktrees/footer",
            "_meta": {"com.openai/codex-statusline-state": {"thread": thread}},
        })
        spans = json.loads(result["contents"][0]["text"])["children"]
        return [(s["children"][0], s["props"]["color"]) for s in spans if isinstance(s, dict)]

    def write_weeks(self, thread_id, samples):
        log = self.root / f"sessions/2025/01/01/rollout-2025-01-01T00-00-00-{thread_id}.jsonl"
        log.parent.mkdir(parents=True, exist_ok=True)
        with log.open("w") as out:
            for stamp, plan, used, delta in samples:
                limits = {"limit_id": "codex", "plan_type": plan, "secondary": {
                    "window_minutes": 10080, "used_percent": used,
                    "resets_at": int(time.time()) + delta}}
                print(json.dumps({"type": "event_msg", "timestamp": str(stamp), "payload": {
                    "type": "token_count", "rate_limits": limits}}), file=out)
        self.respond.__globals__["_week_cache"].clear()

    def test_ignores_personal_week(self):
        self.assertEqual(self.footer()[0], ("团队周待更新", "yellow"))
        self.write_weeks("personal", [(1, "prolite", 98, 3600)])
        spans = self.footer(id="personal")
        self.assertEqual(spans[0], ("团队周待更新", "yellow"))
        self.assertFalse(any("个人周" in text or "◀" in text for text, _ in spans))

    @patch("time.time", return_value=1700000000)
    def test_week_countdown(self, clock):
        self.write_weeks("team", [(1, "self_serve_business_prolite", 44, 316800)])
        for remaining, label in [(316800, "3d 16h"), (86400, "1d 0h"), (86399, "23h 59m"),
                                 (3600, "1h 0m"), (3599, "59m"), (60, "1m"), (59, "<1m")]:
            clock.return_value = 1700316800 - remaining
            self.assertEqual(self.footer()[0], (f"团队周 44% ({label})", "cyan"))
        clock.return_value = 1700316800
        self.assertEqual(self.footer()[0], ("团队周待更新", "yellow"))

    @patch("time.time", return_value=1700000000)
    def test_latest_team_week_across_threads(self, clock):
        team = "self_serve_business_prolite"
        self.write_weeks("old", [(1, team, 15, 3600), (4, team, 99, -1)])
        for percent in (0, 22, 90):
            self.write_weeks("new", [(2, team, percent, 3600), (3, "prolite", 98, 3600)])
            for thread in ("old", "new", "unknown"):
                spans = self.footer(id=thread)
                self.assertEqual(spans[0], (f"团队周 {percent}% (1h 0m)", "cyan" if percent < 90 else "red"))
                self.assertFalse(any("个人周" in text or "◀" in text for text, _ in spans))

    def test_worktrees(self):
        repos = {}
        for name in ("api", "web"):
            repo = self.root / name
            repo.mkdir()

            def git(*args):
                subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True)

            git("init", "-b", "topic")
            (repo / "a").write_text("old\n")
            git("add", "a")
            git("-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-m", "base")
            (repo / "a").write_text("new\nmore\n")
            (repo / "b").touch()
            repos[name] = {"branch": "topic", "worktree_path": str(repo)}
        self.assertIn(("当前目录", "cyan"), self.footer(workspace={"cwd": str(repo)}))
        binding = self.root / ".specrune/.runtime/sessions/codex_t.json"
        binding.parent.mkdir(parents=True)
        binding.write_text(json.dumps({"current_task": ".specrune/tasks/demo"}))
        task = self.root / ".specrune/tasks/demo/task.json"
        task.parent.mkdir(parents=True)
        task.write_text(json.dumps({"branch": "topic", "meta": {"repository_worktrees": repos}}))
        spans = self.footer(id="t")
        self.assertEqual(spans.count(("topic", "magenta")), 1)
        for span in [("+2", "green"), ("-1", "red"), (" 新文件1", "yellow")]:
            self.assertEqual(spans.count(span), 2)
        git("switch", "-c", "other")
        self.assertIn(("other ⚠", "yellow"), self.footer(id="t"))
