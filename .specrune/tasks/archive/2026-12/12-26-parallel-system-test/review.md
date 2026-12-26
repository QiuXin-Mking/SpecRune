# 验证记录

以下为 12 月 22 日功能版本的预检记录。

```bash
(cd core && go test ./internal/specrune -count=1)
node --test plugins/dsh/test/goal-host-contract.test.mjs
task pr
```

本地 `task pr` 通过。已复测工作流模板、技能引用、提示长度和内联模式。构建 CLI 后 DSH 测试 18 项通过，1 项因缺少宿主 app.asar 跳过。

本次仅整理记录，未重新运行完整功能测试。
