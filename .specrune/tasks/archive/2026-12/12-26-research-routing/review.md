# 验证记录

以下为 12 月 22 日功能版本的预检记录。

```bash
(cd core && go test ./internal/cli ./internal/specrune -run "Research|Dispatch|DoctorJSONReportsProtocol|PromptSurface" -count=1)
task pr
```

本地 `task pr` 通过。在临时项目中验证了默认关闭、显式启用和 inline 模式下不注入并发提示。

本次仅整理记录，未重新运行完整功能测试。
