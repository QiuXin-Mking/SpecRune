# 验证记录

以下为 12 月 22 日功能版本的预检记录。

```bash
python3 -B -m unittest discover -s plugins/codex/examples -v
task pr
```

本地 `task pr` 通过。Python 示例测试 4 项通过。另在隔离目录用真实 Codex CLI 补跑 3 项安装与兼容测试，全部通过。未在真实终端目视验收。

本次仅整理记录，未重新运行完整功能测试。
